package config

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/BenedictKing/ccx/internal/utils"
)

// KeyRateLimit 是单把 Key 的全局限速设置。
// 全局只存一份（Config.KeyRateLimits，以 Key 指纹为键），所有协议、所有渠道读取同一份并共用计数。
type KeyRateLimit struct {
	KeyMask         string `json:"keyMask,omitempty"`         // 仅供人工识别，不参与匹配
	RPM             int    `json:"rpm,omitempty"`             // 窗口内请求数上限（0=不限）
	WindowSeconds   int    `json:"windowSeconds,omitempty"`   // 滑动窗口秒数（0=60 秒）
	MaxConcurrent   int    `json:"maxConcurrent,omitempty"`   // 在途请求上限（0=不限）
	AutoFromHeaders *bool  `json:"autoFromHeaders,omitempty"` // 按上游响应头冷却（缺省沿用发起请求的渠道开关）
}

func (l KeyRateLimit) isEmpty() bool {
	return l.RPM <= 0 && l.WindowSeconds <= 0 && l.MaxConcurrent <= 0 && l.AutoFromHeaders == nil
}

// KeyRateLimitUpdate 是渠道更新请求对单把 Key 全局限速的修改：字段为 nil 表示不变，0 表示清除。
type KeyRateLimitUpdate struct {
	Key           string `json:"key"`
	RPM           *int   `json:"rpm"`
	WindowSeconds *int   `json:"windowSeconds"`
	MaxConcurrent *int   `json:"maxConcurrent"`
}

// KeyChannelRef 标识共用同一把 Key 的渠道。
type KeyChannelRef struct {
	Protocol    string `json:"protocol"`
	ChannelUID  string `json:"channelUid"`
	ChannelName string `json:"channelName"`
}

// KeyRateLimitView 是渠道视图中单把 Key 的全局限速取值与共用情况。
type KeyRateLimitView struct {
	Key             string          `json:"key"`
	RPM             int             `json:"rpm,omitempty"`
	WindowSeconds   int             `json:"windowSeconds,omitempty"`
	MaxConcurrent   int             `json:"maxConcurrent,omitempty"`
	AutoFromHeaders *bool           `json:"autoFromHeaders,omitempty"`
	SharedWith      []KeyChannelRef `json:"sharedWith,omitempty"`
}

type protocolChannels struct {
	protocol string
	list     *[]UpstreamConfig
}

func protocolChannelLists(cfg *Config) [6]protocolChannels {
	return [...]protocolChannels{
		{"messages", &cfg.Upstream},
		{"responses", &cfg.ResponsesUpstream},
		{"chat", &cfg.ChatUpstream},
		{"gemini", &cfg.GeminiUpstream},
		{"images", &cfg.ImagesUpstream},
		{"vectors", &cfg.VectorsUpstream},
	}
}

// KeyRateLimitID 返回 Key 全局限速的存储键（SHA-256 指纹），不保存明文。
func KeyRateLimitID(key string) string {
	return utils.APIKeyID(strings.TrimSpace(key))
}

// KeyRateLimitFor 返回 Key 的全局限速设置。
func (cfg Config) KeyRateLimitFor(key string) (KeyRateLimit, bool) {
	return cfg.KeyRateLimitByID(KeyRateLimitID(key))
}

// KeyRateLimitByID 按指纹返回 Key 的全局限速设置。
func (cfg Config) KeyRateLimitByID(id string) (KeyRateLimit, bool) {
	if id == "" {
		return KeyRateLimit{}, false
	}
	limit, ok := cfg.KeyRateLimits[id]
	return limit, ok
}

// GetKeyRateLimit 返回 Key 的全局限速设置；未设置时返回零值。
func (cm *ConfigManager) GetKeyRateLimit(key string) (KeyRateLimit, bool) {
	if cm == nil {
		return KeyRateLimit{}, false
	}
	cm.mu.RLock()
	defer cm.mu.RUnlock()
	return cm.config.KeyRateLimitFor(key)
}

func legacyKeyRateLimit(c APIKeyConfig) KeyRateLimit {
	limit := KeyRateLimit{
		RPM:           max(0, c.RateLimitRPM),
		WindowSeconds: max(0, c.RateLimitWindowMinutes),
		MaxConcurrent: max(0, c.RateLimitMaxConcurrent),
	}
	if c.RateLimitAutoFromHeaders != nil {
		v := *c.RateLimitAutoFromHeaders
		limit.AutoFromHeaders = &v
	}
	return limit
}

func hasLegacyKeyRateLimit(c APIKeyConfig) bool {
	return c.RateLimitRPM != 0 || c.RateLimitWindowMinutes != 0 || c.RateLimitMaxConcurrent != 0 || c.RateLimitAutoFromHeaders != nil
}

func withoutLegacyKeyRateLimit(c APIKeyConfig) APIKeyConfig {
	c.RateLimitRPM = 0
	c.RateLimitWindowMinutes = 0
	c.RateLimitMaxConcurrent = 0
	c.RateLimitAutoFromHeaders = nil
	return c
}

func minPositive(a, b int) int {
	switch {
	case a <= 0:
		return max(0, b)
	case b <= 0:
		return a
	default:
		return min(a, b)
	}
}

// strictestKeyRateLimit 合并同一把 Key 的多处取值：RPM 与并发取最小正值，窗口取最大，响应头调速任一开启即开启。
func strictestKeyRateLimit(a, b KeyRateLimit) KeyRateLimit {
	out := KeyRateLimit{
		KeyMask:       a.KeyMask,
		RPM:           minPositive(a.RPM, b.RPM),
		WindowSeconds: max(a.WindowSeconds, b.WindowSeconds, 0),
		MaxConcurrent: minPositive(a.MaxConcurrent, b.MaxConcurrent),
	}
	switch {
	case (a.AutoFromHeaders != nil && *a.AutoFromHeaders) || (b.AutoFromHeaders != nil && *b.AutoFromHeaders):
		v := true
		out.AutoFromHeaders = &v
	case a.AutoFromHeaders != nil || b.AutoFromHeaders != nil:
		v := false
		out.AutoFromHeaders = &v
	}
	return out
}

// normalizeKeyRateLimits 维护"Key 限速全局只存一份"：
// 把渠道 apiKeyConfigs（含禁用 Key 的配置快照）中残留的限速字段并入全局后清除，
// 删除不再被任何渠道现用列表、禁用列表或 apiKeyConfigs 引用的条目，并刷新掩码。
// 所有修改写时复制，不改动调用方可能共享的旧快照。返回是否有变化。
func normalizeKeyRateLimits(cfg *Config) bool {
	limits := cfg.KeyRateLimits
	limitsCloned := false
	writable := func() map[string]KeyRateLimit {
		if !limitsCloned {
			limits = maps.Clone(limits)
			if limits == nil {
				limits = make(map[string]KeyRateLimit)
			}
			limitsCloned = true
		}
		return limits
	}
	absorb := func(c APIKeyConfig) {
		legacy := legacyKeyRateLimit(c)
		id := KeyRateLimitID(c.Key)
		if legacy.isEmpty() || id == "" {
			return
		}
		m := writable()
		m[id] = strictestKeyRateLimit(m[id], legacy)
	}

	referenced := make(map[string]string)
	reference := func(key string) {
		key = strings.TrimSpace(key)
		if id := KeyRateLimitID(key); id != "" {
			referenced[id] = utils.MaskAPIKey(key)
		}
	}

	channelsChanged := false
	for _, entry := range protocolChannelLists(cfg) {
		list := *entry.list
		listCloned := false
		for i := range list {
			ch := list[i]
			for _, key := range ch.APIKeys {
				reference(key)
			}
			for _, disabled := range ch.DisabledAPIKeys {
				reference(disabled.Key)
			}
			for _, keyConfig := range ch.APIKeyConfigs {
				reference(keyConfig.Key)
			}

			modified := false
			if slices.ContainsFunc(ch.APIKeyConfigs, hasLegacyKeyRateLimit) {
				configs := slices.Clone(ch.APIKeyConfigs)
				for j := range configs {
					absorb(configs[j])
					configs[j] = withoutLegacyKeyRateLimit(configs[j])
				}
				ch.APIKeyConfigs = configs
				modified = true
			}
			if slices.ContainsFunc(ch.DisabledAPIKeys, func(d DisabledKeyInfo) bool {
				return d.Config != nil && hasLegacyKeyRateLimit(*d.Config)
			}) {
				disabled := slices.Clone(ch.DisabledAPIKeys)
				for j := range disabled {
					if disabled[j].Config == nil || !hasLegacyKeyRateLimit(*disabled[j].Config) {
						continue
					}
					absorb(*disabled[j].Config)
					snapshot := withoutLegacyKeyRateLimit(*disabled[j].Config)
					disabled[j].Config = &snapshot
				}
				ch.DisabledAPIKeys = disabled
				modified = true
			}
			if modified {
				if !listCloned {
					list = slices.Clone(list)
					listCloned = true
				}
				list[i] = ch
			}
		}
		if listCloned {
			*entry.list = list
			channelsChanged = true
		}
	}

	for id, limit := range limits {
		mask, ok := referenced[id]
		if !ok || limit.isEmpty() {
			delete(writable(), id)
			continue
		}
		if limit.KeyMask != mask {
			limit.KeyMask = mask
			writable()[id] = limit
		}
	}
	if limitsCloned {
		if len(limits) == 0 {
			limits = nil
		}
		cfg.KeyRateLimits = limits
	}
	return limitsCloned || channelsChanged
}

// applyKeyRateLimitUpdates 把渠道更新请求中的 Key 限速修改写入全局设置。
// Key 必须在本次更新后属于该渠道（现用或禁用列表）；任一项不合法则整次更新失败。
func applyKeyRateLimitUpdates(cfg *Config, upstream *UpstreamConfig, updates []KeyRateLimitUpdate) error {
	if len(updates) == 0 {
		return nil
	}
	owned := make(map[string]bool, len(upstream.APIKeys)+len(upstream.DisabledAPIKeys))
	for _, key := range upstream.APIKeys {
		owned[strings.TrimSpace(key)] = true
	}
	for _, disabled := range upstream.DisabledAPIKeys {
		owned[strings.TrimSpace(disabled.Key)] = true
	}

	limits := maps.Clone(cfg.KeyRateLimits)
	if limits == nil {
		limits = make(map[string]KeyRateLimit)
	}
	for _, update := range updates {
		key := strings.TrimSpace(update.Key)
		if key == "" || !owned[key] {
			return fmt.Errorf("keyRateLimits 中的 Key 不属于该渠道: %s", utils.MaskAPIKey(key))
		}
		for name, value := range map[string]*int{"rpm": update.RPM, "windowSeconds": update.WindowSeconds, "maxConcurrent": update.MaxConcurrent} {
			if value != nil && *value < 0 {
				return fmt.Errorf("keyRateLimits.%s 不能为负数", name)
			}
		}
		id := KeyRateLimitID(key)
		limit := limits[id]
		if update.RPM != nil {
			limit.RPM = *update.RPM
		}
		if update.WindowSeconds != nil {
			limit.WindowSeconds = *update.WindowSeconds
		}
		if update.MaxConcurrent != nil {
			limit.MaxConcurrent = *update.MaxConcurrent
		}
		limit.KeyMask = utils.MaskAPIKey(key)
		if limit.isEmpty() {
			delete(limits, id)
		} else {
			limits[id] = limit
		}
	}
	if len(limits) == 0 {
		limits = nil
	}
	cfg.KeyRateLimits = limits
	return nil
}

// KeyRateLimitViews 按 apiKeys 顺序返回本渠道中已有全局限速、或与其他渠道共用的现用 Key。
func KeyRateLimitViews(cfg Config, upstream UpstreamConfig) []KeyRateLimitView {
	sharedWith := make(map[string][]KeyChannelRef)
	for _, entry := range protocolChannelLists(&cfg) {
		for _, ch := range *entry.list {
			if ch.ChannelUID == upstream.ChannelUID {
				continue
			}
			ref := KeyChannelRef{Protocol: entry.protocol, ChannelUID: ch.ChannelUID, ChannelName: ch.Name}
			seen := make(map[string]bool, len(ch.APIKeys))
			for _, key := range ch.APIKeys {
				id := KeyRateLimitID(key)
				if id == "" || seen[id] {
					continue
				}
				seen[id] = true
				sharedWith[id] = append(sharedWith[id], ref)
			}
		}
	}

	var views []KeyRateLimitView
	seen := make(map[string]bool, len(upstream.APIKeys))
	for _, key := range upstream.APIKeys {
		key = strings.TrimSpace(key)
		id := KeyRateLimitID(key)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		limit, hasLimit := cfg.KeyRateLimits[id]
		if !hasLimit && len(sharedWith[id]) == 0 {
			continue
		}
		views = append(views, KeyRateLimitView{
			Key:             key,
			RPM:             limit.RPM,
			WindowSeconds:   limit.WindowSeconds,
			MaxConcurrent:   limit.MaxConcurrent,
			AutoFromHeaders: limit.AutoFromHeaders,
			SharedWith:      sharedWith[id],
		})
	}
	return views
}
