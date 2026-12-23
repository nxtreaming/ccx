package keypool

import (
	"testing"
	"time"

	"github.com/BenedictKing/ccx/internal/config"
	"github.com/BenedictKing/ccx/internal/ratelimit"
)

func ptrBool(v bool) *bool { return &v }

func TestCandidatesForModel_FiltersByModels(t *testing.T) {
	up := &config.UpstreamConfig{
		APIKeys: []string{"k1", "k2", "k3"},
		APIKeyConfigs: []config.APIKeyConfig{
			{Key: "k1", Models: []string{"claude-sonnet-4-5"}},
			{Key: "k2", Models: []string{"gpt-4*"}},
			{Key: "k3"}, // 无 Models，应匹配所有
		},
	}

	cands := CandidatesForModel(up, nil, "claude-sonnet-4-5")
	if len(cands) != 2 {
		t.Fatalf("want 2 candidates for claude-sonnet-4-5, got %d", len(cands))
	}
	keys := map[string]bool{}
	for _, c := range cands {
		keys[c.APIKey] = true
	}
	if !keys["k1"] || !keys["k3"] {
		t.Fatalf("expected k1 and k3, got %v", keys)
	}
}

func TestCandidatesForModel_WildcardPattern(t *testing.T) {
	up := &config.UpstreamConfig{
		APIKeys: []string{"k1", "k2"},
		APIKeyConfigs: []config.APIKeyConfig{
			{Key: "k1", Models: []string{"gpt-4*"}},
			{Key: "k2", Models: []string{"!gpt-*"}},
		},
	}

	cands := CandidatesForModel(up, nil, "gpt-4o")
	if len(cands) != 1 || cands[0].APIKey != "k1" {
		t.Fatalf("want k1 for gpt-4o, got %v", cands)
	}
}

func TestCandidatesForModel_WeightOrdering(t *testing.T) {
	up := &config.UpstreamConfig{
		APIKeys: []string{"k1", "k2", "k3"},
		APIKeyConfigs: []config.APIKeyConfig{
			{Key: "k1", Weight: 1},
			{Key: "k2", Weight: 5},
			{Key: "k3"}, // 默认 weight=0 => 1
		},
	}

	cands := CandidatesForModel(up, nil, "")
	if len(cands) != 3 {
		t.Fatalf("want 3, got %d", len(cands))
	}
	if cands[0].APIKey != "k2" {
		t.Fatalf("first candidate should be k2 (weight=5), got %s", cands[0].APIKey)
	}
}

func TestCandidatesForModel_EnabledFalseFiltered(t *testing.T) {
	up := &config.UpstreamConfig{
		APIKeys: []string{"k1", "k2"},
		APIKeyConfigs: []config.APIKeyConfig{
			{Key: "k1", Enabled: ptrBool(false)},
			{Key: "k2", Enabled: ptrBool(true)},
		},
	}

	cands := CandidatesForModel(up, nil, "")
	if len(cands) != 1 || cands[0].APIKey != "k2" {
		t.Fatalf("want only k2, got %v", cands)
	}
}

func TestCandidatesForModel_GroupModelDisabledFiltered(t *testing.T) {
	up := &config.UpstreamConfig{
		APIKeys: []string{"k1", "k2", "k3"},
		APIKeyConfigs: []config.APIKeyConfig{
			{Key: "k1", QuotaGroup: "vip"},
			{Key: "k2", QuotaGroup: "vip"},
			{Key: "k3", QuotaGroup: "basic"},
		},
		DisabledGroupModels: []config.DisabledGroupModelInfo{{QuotaGroup: "vip", Model: "model-a"}},
	}

	cands := CandidatesForModel(up, nil, "model-a")
	if len(cands) != 1 || cands[0].APIKey != "k3" {
		t.Fatalf("模型限制应过滤整个分组，got %v", cands)
	}
	cands = CandidatesForModel(up, nil, "model-b")
	if len(cands) != 3 {
		t.Fatalf("其他模型不应受影响，got %v", cands)
	}
}

func TestCandidatesForModel_FailedKeysFiltered(t *testing.T) {
	up := &config.UpstreamConfig{
		APIKeys: []string{"k1", "k2"},
		APIKeyConfigs: []config.APIKeyConfig{
			{Key: "k1", Name: "a"},
			{Key: "k2", Name: "b"},
		},
	}

	cands := CandidatesForModel(up, map[string]bool{"k1": true}, "")
	if len(cands) != 1 || cands[0].APIKey != "k2" {
		t.Fatalf("want only k2, got %v", cands)
	}
}

func TestKeyRateLimitConfigs(t *testing.T) {
	enabled, disabled := true, false
	channel := config.UpstreamConfig{
		RateLimitRPM:           50,
		RateLimitWindowMinutes: 120,
		RateLimitMaxConcurrent: 3,
	}

	tests := []struct {
		name           string
		limit          config.KeyRateLimit
		channel        config.UpstreamConfig
		wantDefault    ratelimit.Config
		wantCredential ratelimit.Config
		wantAuto       bool
	}{
		{
			name:        "无全局设置时渠道默认 RPM 与窗口生效，渠道并发不下放到 Key",
			channel:     channel,
			wantDefault: ratelimit.Config{RPM: 50, WindowSeconds: 120},
			wantAuto:    true,
		},
		{
			name:           "全局 RPM 接管渠道默认 RPM，全局窗口缺省为 0 交给限速器按 60 秒处理",
			channel:        channel,
			limit:          config.KeyRateLimit{RPM: 4, MaxConcurrent: 2},
			wantCredential: ratelimit.Config{RPM: 4, MaxConcurrent: 2},
			wantAuto:       true,
		},
		{
			name:           "只设全局并发时渠道默认 RPM 仍按渠道×Key 生效",
			channel:        channel,
			limit:          config.KeyRateLimit{MaxConcurrent: 4, WindowSeconds: 30},
			wantDefault:    ratelimit.Config{RPM: 50, WindowSeconds: 120},
			wantCredential: ratelimit.Config{WindowSeconds: 30, MaxConcurrent: 4},
			wantAuto:       true,
		},
		{
			name:     "Key 全局响应头开关优先于渠道开关",
			channel:  config.UpstreamConfig{RateLimitAutoFromHeaders: &enabled},
			limit:    config.KeyRateLimit{AutoFromHeaders: &disabled},
			wantAuto: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ChannelDefaultLimits(tt.channel, tt.limit); got != tt.wantDefault {
				t.Fatalf("ChannelDefaultLimits = %+v, want %+v", got, tt.wantDefault)
			}
			if got := CredentialLimits(tt.limit); got != tt.wantCredential {
				t.Fatalf("CredentialLimits = %+v, want %+v", got, tt.wantCredential)
			}
			if got := AutoFromHeaders(tt.channel, tt.limit); got != tt.wantAuto {
				t.Fatalf("AutoFromHeaders = %v, want %v", got, tt.wantAuto)
			}
		})
	}
}

func TestCredentialScopeIsSharedPerKey(t *testing.T) {
	scope := CredentialScope("sk-shared")
	if scope != CredentialScope("  sk-shared ") {
		t.Fatalf("同一把 Key 应得到同一作用域: %q", scope)
	}
	if scope == CredentialScope("sk-other") || scope == LimiterScope("sk-shared", "") {
		t.Fatalf("全局作用域不应与其他 Key 或渠道内作用域重合: %q", scope)
	}
	id, ok := CredentialIDFromScope(scope)
	if !ok || id != config.KeyRateLimitID("sk-shared") {
		t.Fatalf("CredentialIDFromScope = %q, %v", id, ok)
	}
	if _, ok := CredentialIDFromScope(LimiterScope("sk-shared", "")); ok {
		t.Fatal("渠道内作用域不应被识别为全局作用域")
	}
}

func TestMatchesModel(t *testing.T) {
	tests := []struct {
		name   string
		model  string
		models []string
		want   bool
	}{
		{"exact match", "claude-sonnet-4-5", []string{"claude-sonnet-4-5"}, true},
		{"prefix suffix wildcard", "gpt-4o", []string{"gpt-4*"}, true},
		{"prefix suffix wildcard long", "gpt-4o-mini", []string{"gpt-4*"}, true},
		{"prefix wildcard miss", "claude-opus-4-8", []string{"gpt-4*"}, false},
		{"leading wildcard", "hello-world", []string{"*world"}, true},
		{"trailing wildcard", "hello-world", []string{"hello-*"}, true},
		{"both ends wildcard", "hello-world", []string{"*lo-wo*"}, true},
		{"single star matches all", "anything", []string{"*"}, true},
		{"double star matches all", "anything", []string{"**"}, true},
		{"empty pattern list allows all", "anything", []string{}, true},
		{"negation excludes", "gpt-4o", []string{"!gpt-*"}, false},
		{"negation does not match keeps allowed", "claude-opus", []string{"!gpt-*", "claude-*"}, true},
		{"negation with exact match", "gpt-4o", []string{"!gpt-4o", "*"}, false},
		{"pure negation when not hit allows", "claude-opus", []string{"!gpt-*"}, true},
		{"empty bang ignored", "claude-opus", []string{"!"}, true},
		{"case insensitive", "Claude-Sonnet", []string{"claude-sonnet"}, true},
	}
	for _, tt := range tests {
		got := matchesModel(tt.model, tt.models)
		if got != tt.want {
			t.Errorf("matchesModel(%q, %v) = %v, want %v (case: %s)", tt.model, tt.models, got, tt.want, tt.name)
		}
	}
}

func TestCandidatesForModel_DisabledKeyModelFiltered(t *testing.T) {
	up := &config.UpstreamConfig{
		APIKeys: []string{"k1", "k2"},
		DisabledKeyModels: []config.DisabledKeyModelInfo{
			{Key: "k1", Model: "gpt-5.6-sol", RecoverAt: time.Now().Add(time.Hour).Format(time.RFC3339)},
		},
	}

	// k1 对受限模型应被跳过，k2 保留
	cands := CandidatesForModel(up, nil, "gpt-5.6-sol")
	if len(cands) != 1 || cands[0].APIKey != "k2" {
		t.Fatalf("want only k2 for restricted model, got %+v", cands)
	}

	// k1 对其他模型不受影响
	cands = CandidatesForModel(up, nil, "gpt-4o")
	if len(cands) != 2 {
		t.Fatalf("want 2 candidates for unrestricted model, got %d", len(cands))
	}

	// 已到期限制不再生效
	up.DisabledKeyModels[0].RecoverAt = time.Now().Add(-time.Hour).Format(time.RFC3339)
	cands = CandidatesForModel(up, nil, "gpt-5.6-sol")
	if len(cands) != 2 {
		t.Fatalf("want 2 candidates after expiry, got %d", len(cands))
	}
}
