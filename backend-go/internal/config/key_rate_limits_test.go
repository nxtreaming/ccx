package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/BenedictKing/ccx/internal/utils"
)

func TestNormalizeKeyRateLimits(t *testing.T) {
	sharedID, soloID := KeyRateLimitID("sk-shared"), KeyRateLimitID("sk-solo")
	cfg := Config{
		Upstream: []UpstreamConfig{{
			APIKeys: []string{"sk-shared"},
			APIKeyConfigs: []APIKeyConfig{
				{Key: "sk-shared", Name: "main", RateLimitRPM: 20, RateLimitWindowMinutes: 30, RateLimitAutoFromHeaders: boolPtr(false)},
			},
		}},
		ChatUpstream: []UpstreamConfig{{
			APIKeys: []string{"sk-shared"},
			APIKeyConfigs: []APIKeyConfig{
				{Key: "sk-shared", RateLimitRPM: 4, RateLimitMaxConcurrent: 3, RateLimitWindowMinutes: 120},
			},
			DisabledAPIKeys: []DisabledKeyInfo{{
				Key:    "sk-solo",
				Config: &APIKeyConfig{Key: "sk-solo", Weight: 2, RateLimitMaxConcurrent: 5, RateLimitAutoFromHeaders: boolPtr(true)},
			}},
		}},
		KeyRateLimits: map[string]KeyRateLimit{
			sharedID:                   {RPM: 10, MaxConcurrent: 4},
			KeyRateLimitID("sk-gone"):  {RPM: 1},
			KeyRateLimitID("sk-empty"): {},
		},
	}
	old := cfg
	oldLimits := map[string]KeyRateLimit{}
	for id, limit := range cfg.KeyRateLimits {
		oldLimits[id] = limit
	}

	if !normalizeKeyRateLimits(&cfg) {
		t.Fatal("normalizeKeyRateLimits() = false, want changed")
	}
	want := map[string]KeyRateLimit{
		// RPM 与并发取最小正值，窗口取最大，响应头调速任一开启即开启。
		sharedID: {KeyMask: utils.MaskAPIKey("sk-shared"), RPM: 4, WindowSeconds: 120, MaxConcurrent: 3, AutoFromHeaders: boolPtr(false)},
		soloID:   {KeyMask: utils.MaskAPIKey("sk-solo"), MaxConcurrent: 5, AutoFromHeaders: boolPtr(true)},
	}
	if !reflect.DeepEqual(cfg.KeyRateLimits, want) {
		t.Fatalf("KeyRateLimits = %+v, want %+v", cfg.KeyRateLimits, want)
	}
	if got := cfg.Upstream[0].APIKeyConfigs[0]; !reflect.DeepEqual(got, APIKeyConfig{Key: "sk-shared", Name: "main"}) {
		t.Fatalf("messages apiKeyConfigs 未清除限速字段: %+v", got)
	}
	if got := cfg.ChatUpstream[0].APIKeyConfigs[0]; hasLegacyKeyRateLimit(got) {
		t.Fatalf("chat apiKeyConfigs 未清除限速字段: %+v", got)
	}
	if got := *cfg.ChatUpstream[0].DisabledAPIKeys[0].Config; hasLegacyKeyRateLimit(got) || got.Weight != 2 {
		t.Fatalf("禁用快照 = %+v, want 仅保留非限速字段", got)
	}

	// 写时复制：旧快照不受影响。
	if old.Upstream[0].APIKeyConfigs[0].RateLimitRPM != 20 ||
		old.ChatUpstream[0].DisabledAPIKeys[0].Config.RateLimitMaxConcurrent != 5 ||
		!reflect.DeepEqual(old.KeyRateLimits, oldLimits) {
		t.Fatal("normalizeKeyRateLimits 改动了旧快照")
	}

	if normalizeKeyRateLimits(&cfg) {
		t.Fatal("二次整理仍报告变化")
	}
}

func TestNormalizeKeyRateLimitsKeepsReferencedEntries(t *testing.T) {
	cfg := Config{
		ResponsesUpstream: []UpstreamConfig{{
			APIKeyConfigs:   []APIKeyConfig{{Key: "sk-history", Name: "retired"}},
			DisabledAPIKeys: []DisabledKeyInfo{{Key: "sk-disabled"}},
		}},
		KeyRateLimits: map[string]KeyRateLimit{
			KeyRateLimitID("sk-history"):  {KeyMask: utils.MaskAPIKey("sk-history"), RPM: 3},
			KeyRateLimitID("sk-disabled"): {KeyMask: "stale", MaxConcurrent: 1},
		},
	}
	if !normalizeKeyRateLimits(&cfg) {
		t.Fatal("掩码过期时应报告变化")
	}
	if len(cfg.KeyRateLimits) != 2 {
		t.Fatalf("被 apiKeyConfigs 或禁用列表引用的条目不应删除: %+v", cfg.KeyRateLimits)
	}
	if got := cfg.KeyRateLimits[KeyRateLimitID("sk-disabled")].KeyMask; got != utils.MaskAPIKey("sk-disabled") {
		t.Fatalf("KeyMask = %q, want refreshed", got)
	}

	cfg.ResponsesUpstream = nil
	normalizeKeyRateLimits(&cfg)
	if cfg.KeyRateLimits != nil {
		t.Fatalf("无引用后应清空, got %+v", cfg.KeyRateLimits)
	}
}

func TestApplyKeyRateLimitUpdates(t *testing.T) {
	intPtr := func(v int) *int { return &v }
	id := KeyRateLimitID("sk-a")
	base := func() Config {
		return Config{KeyRateLimits: map[string]KeyRateLimit{id: {RPM: 10, WindowSeconds: 120, MaxConcurrent: 2}}}
	}
	upstream := &UpstreamConfig{
		APIKeys:         []string{"sk-a", "sk-new"},
		DisabledAPIKeys: []DisabledKeyInfo{{Key: "sk-off"}},
	}
	for _, tc := range []struct {
		name    string
		updates []KeyRateLimitUpdate
		want    map[string]KeyRateLimit
		wantErr string
	}{
		{"nil 字段不变", []KeyRateLimitUpdate{{Key: "sk-a", MaxConcurrent: intPtr(4)}},
			map[string]KeyRateLimit{id: {KeyMask: utils.MaskAPIKey("sk-a"), RPM: 10, WindowSeconds: 120, MaxConcurrent: 4}}, ""},
		{"0 清除单项", []KeyRateLimitUpdate{{Key: " sk-a ", RPM: intPtr(0)}},
			map[string]KeyRateLimit{id: {KeyMask: utils.MaskAPIKey("sk-a"), WindowSeconds: 120, MaxConcurrent: 2}}, ""},
		{"全部清除后删除条目", []KeyRateLimitUpdate{{Key: "sk-a", RPM: intPtr(0), WindowSeconds: intPtr(0), MaxConcurrent: intPtr(0)}},
			nil, ""},
		{"同次更新新增的 Key 与禁用 Key", []KeyRateLimitUpdate{{Key: "sk-new", RPM: intPtr(5)}, {Key: "sk-off", MaxConcurrent: intPtr(1)}},
			map[string]KeyRateLimit{
				id:                       {RPM: 10, WindowSeconds: 120, MaxConcurrent: 2},
				KeyRateLimitID("sk-new"): {KeyMask: utils.MaskAPIKey("sk-new"), RPM: 5},
				KeyRateLimitID("sk-off"): {KeyMask: utils.MaskAPIKey("sk-off"), MaxConcurrent: 1},
			}, ""},
		{"负数报错", []KeyRateLimitUpdate{{Key: "sk-a", WindowSeconds: intPtr(-1)}}, nil, "keyRateLimits.windowSeconds 不能为负数"},
		{"非本渠道 Key 报错", []KeyRateLimitUpdate{{Key: "sk-a", RPM: intPtr(1)}, {Key: "sk-other", RPM: intPtr(1)}}, nil, "不属于该渠道"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := base()
			before := base()
			err := applyKeyRateLimitUpdates(&cfg, upstream, tc.updates)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("err = %v, want %q", err, tc.wantErr)
				}
				if !reflect.DeepEqual(cfg, before) {
					t.Fatalf("失败的更新改动了配置: %+v", cfg.KeyRateLimits)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(cfg.KeyRateLimits, tc.want) {
				t.Fatalf("KeyRateLimits = %+v, want %+v", cfg.KeyRateLimits, tc.want)
			}
		})
	}
}

func TestKeyRateLimitViewsSharedWith(t *testing.T) {
	cfg := Config{
		Upstream: []UpstreamConfig{
			{ChannelUID: "m1", Name: "self", APIKeys: []string{"sk-limited", "sk-shared", "sk-plain", "sk-limited"}},
			{ChannelUID: "m2", Name: "peer", APIKeys: []string{"sk-shared", "sk-shared"}, DisabledAPIKeys: []DisabledKeyInfo{{Key: "sk-plain"}}},
		},
		ResponsesUpstream: []UpstreamConfig{{ChannelUID: "r1", Name: "codex", APIKeys: []string{"sk-shared"}}},
		KeyRateLimits:     map[string]KeyRateLimit{KeyRateLimitID("sk-limited"): {RPM: 4, MaxConcurrent: 2}},
	}
	got := KeyRateLimitViews(cfg, cfg.Upstream[0])
	want := []KeyRateLimitView{
		{Key: "sk-limited", RPM: 4, MaxConcurrent: 2},
		{Key: "sk-shared", SharedWith: []KeyChannelRef{
			{Protocol: "messages", ChannelUID: "m2", ChannelName: "peer"},
			{Protocol: "responses", ChannelUID: "r1", ChannelName: "codex"},
		}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("views = %+v, want %+v", got, want)
	}
}

// 任一协议的渠道写入 Key 限速，其他协议的渠道读到同一份取值。
func TestKeyRateLimitUpdateSharedAcrossProtocols(t *testing.T) {
	intPtr := func(v int) *int { return &v }
	for _, entry := range allChannelUpdateEntries() {
		t.Run(entry.protocol, func(t *testing.T) {
			cm := newChannelUpdateManager(t, entry.protocol, UpstreamConfig{Name: "writer", ChannelUID: "w", APIKeys: []string{"sk-shared"}})
			peerProtocol := "messages"
			if entry.protocol == "messages" {
				peerProtocol = "chat"
			}
			peer := UpstreamConfig{Name: "reader", ChannelUID: "r", APIKeys: []string{"sk-shared"}}
			for _, list := range protocolChannelLists(&cm.config) {
				if list.protocol == peerProtocol {
					*list.list = append(*list.list, peer)
				}
			}

			if _, err := entry.update(cm, 0, UpstreamUpdate{KeyRateLimits: []KeyRateLimitUpdate{{Key: "sk-shared", RPM: intPtr(4), MaxConcurrent: intPtr(3)}}}); err != nil {
				t.Fatal(err)
			}
			cfg := cm.GetConfig()
			reader := UpstreamsForProtocol(cfg, peerProtocol)[0]
			views := KeyRateLimitViews(cfg, reader)
			if len(views) != 1 || views[0].RPM != 4 || views[0].MaxConcurrent != 3 ||
				len(views[0].SharedWith) != 1 || views[0].SharedWith[0].Protocol != entry.protocol {
				t.Fatalf("peer channel view = %+v", views)
			}
			if limit, _ := cm.GetKeyRateLimit("sk-shared"); limit.RPM != 4 || limit.MaxConcurrent != 3 {
				t.Fatalf("GetKeyRateLimit = %+v", limit)
			}

			data, err := os.ReadFile(cm.configFile)
			if err != nil {
				t.Fatal(err)
			}
			var stored Config
			if err := json.Unmarshal(data, &stored); err != nil {
				t.Fatal(err)
			}
			if limit, ok := stored.KeyRateLimitFor("sk-shared"); !ok || limit.RPM != 4 || len(stored.KeyRateLimits) != 1 {
				t.Fatalf("保存结果 = %+v ok=%v", stored.KeyRateLimits, ok)
			}
			if _, plain := stored.KeyRateLimits["sk-shared"]; plain {
				t.Fatal("keyRateLimits 不应以明文 Key 作为键")
			}

			// 非本渠道 Key 整次更新失败，不影响已有取值。
			if _, err := entry.update(cm, 0, UpstreamUpdate{
				Name:          strPtr("renamed"),
				KeyRateLimits: []KeyRateLimitUpdate{{Key: "sk-foreign", RPM: intPtr(1)}},
			}); err == nil {
				t.Fatal("非本渠道 Key 应报错")
			}
			if got := UpstreamsForProtocol(cm.GetConfig(), entry.protocol)[0].Name; got != "writer" {
				t.Fatalf("失败的更新仍生效: name=%q", got)
			}
		})
	}
}

func TestLoadConfigMigratesLegacyKeyRateLimits(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "config.json")
	legacy := `{
		"upstream": [{
			"name": "glm-messages", "baseUrl": "https://example.com", "serviceType": "claude",
			"apiKeys": ["sk-glm"],
			"apiKeyConfigs": [{"key": "sk-glm", "name": "plan", "rateLimitRpm": 6, "rateLimitMaxConcurrent": 4}]
		}],
		"responsesUpstream": [{
			"name": "glm-responses", "baseUrl": "https://example.com", "serviceType": "responses",
			"apiKeys": ["sk-glm"],
			"apiKeyConfigs": [{"key": "sk-glm", "rateLimitMaxConcurrent": 3}]
		}]
	}`
	if err := os.WriteFile(configPath, []byte(legacy), 0644); err != nil {
		t.Fatal(err)
	}
	cm, err := NewConfigManager(configPath, "")
	if err != nil {
		t.Fatal(err)
	}
	cm.CloseWatcher()
	defer cm.Close()

	cfg := cm.GetConfig()
	if limit, ok := cfg.KeyRateLimitFor("sk-glm"); !ok || limit.RPM != 6 || limit.MaxConcurrent != 3 {
		t.Fatalf("迁移后全局限速 = %+v ok=%v, want RPM=6 MaxConcurrent=3", limit, ok)
	}
	for _, ch := range []UpstreamConfig{cfg.Upstream[0], cfg.ResponsesUpstream[0]} {
		if hasLegacyKeyRateLimit(ch.APIKeyConfigs[0]) {
			t.Fatalf("%s 仍保留旧限速字段: %+v", ch.Name, ch.APIKeyConfigs[0])
		}
	}
	data, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"keyRateLimits"`) || strings.Contains(string(data), "rateLimitMaxConcurrent\": 4") {
		t.Fatalf("配置文件未写回迁移结果:\n%s", data)
	}
}
