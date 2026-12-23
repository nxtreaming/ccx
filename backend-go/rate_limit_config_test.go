package main

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/BenedictKing/ccx/internal/config"
	"github.com/BenedictKing/ccx/internal/keypool"
	"github.com/BenedictKing/ccx/internal/ratelimit"
)

func TestRequestRateLimitsRejectStaleSnapshot(t *testing.T) {
	const uid = "same:uid"
	id := config.KeyRateLimitID("test-key")
	cfg := config.Config{
		ChatUpstream: []config.UpstreamConfig{{
			ChannelUID: uid, RateLimitMaxConcurrent: 1, RateLimitRPM: 5, APIKeys: []string{"test-key"},
		}},
		KeyRateLimits: map[string]config.KeyRateLimit{id: {MaxConcurrent: 2}},
	}
	manager := ratelimit.NewManagerWithConfigLookup(func(apiType, uid, scope string) (ratelimit.Config, bool) {
		return currentRateLimitConfig(cfg, apiType, uid, scope)
	})
	defer manager.Stop()
	scope := keypool.LimiterScope("test-key", "")
	credentialScope := keypool.CredentialScope("test-key")
	stale := ratelimit.Config{RPM: 50, MaxConcurrent: 10}
	// 配置已发布，请求可先于异步回调到达。
	channel := manager.ForRequest("Chat", uid, "", stale)
	key := manager.ForRequest("Chat", uid, scope, stale)
	credential := manager.ForCredential(credentialScope, stale)
	check := func(stage string, channelConcurrent, channelRPM, keyRPM, keyConcurrent int) {
		t.Helper()
		now := time.Now()
		if got := channel.Status(now).MaxConcurrent; got != channelConcurrent {
			t.Fatalf("%s: channel MaxConcurrent = %d, want %d", stage, got, channelConcurrent)
		}
		if got := key.Status(now).MaxRequests; got != channelRPM {
			t.Fatalf("%s: channel default RPM = %d, want %d", stage, got, channelRPM)
		}
		if s := credential.Status(now); s.MaxRequests != keyRPM || s.MaxConcurrent != keyConcurrent {
			t.Fatalf("%s: key global limiter = %+v, want RPM=%d MaxConcurrent=%d", stage, s, keyRPM, keyConcurrent)
		}
	}
	check("cold request", 1, 5, 0, 2)

	cfg.ChatUpstream[0].RateLimitMaxConcurrent = 3
	cfg.ChatUpstream[0].RateLimitRPM = 6
	cfg.KeyRateLimits = map[string]config.KeyRateLimit{id: {MaxConcurrent: 4}}
	applyChannelRateLimits(manager, cfg)
	if manager.ForRequest("Chat", uid, "", stale) != channel || manager.ForRequest("Chat", uid, scope, stale) != key ||
		manager.ForCredential(credentialScope, stale) != credential {
		t.Fatal("reload replaced an existing permit pool")
	}
	check("reload", 3, 6, 0, 4)

	// Key 全局 RPM 取代渠道默认 RPM；删除全局设置后回到不限，渠道默认 RPM 重新生效。
	cfg.KeyRateLimits = map[string]config.KeyRateLimit{id: {RPM: 7}}
	applyChannelRateLimits(manager, cfg)
	check("key rpm overrides channel default", 3, 0, 7, 0)
	cfg.KeyRateLimits = nil
	applyChannelRateLimits(manager, cfg)
	check("key limit removed", 3, 6, 0, 0)
}

func TestKeyGlobalLimiterSharedAcrossProtocols(t *testing.T) {
	id := config.KeyRateLimitID("shared")
	cfg := config.Config{
		Upstream:          []config.UpstreamConfig{{ChannelUID: "m", APIKeys: []string{"shared"}}},
		ResponsesUpstream: []config.UpstreamConfig{{ChannelUID: "r", APIKeys: []string{"other", "shared"}}},
		KeyRateLimits:     map[string]config.KeyRateLimit{id: {MaxConcurrent: 1}},
	}
	manager := ratelimit.NewManagerWithConfigLookup(func(apiType, uid, scope string) (ratelimit.Config, bool) {
		return currentRateLimitConfig(cfg, apiType, uid, scope)
	})
	defer manager.Stop()
	applyChannelRateLimits(manager, cfg)

	shared := manager.GetCredential(keypool.CredentialScope("shared"))
	if shared == nil || shared.Status(time.Now()).MaxConcurrent != 1 {
		t.Fatalf("shared key limiter = %+v", shared)
	}
	if other := manager.GetCredential(keypool.CredentialScope("other")); other == nil || other.Status(time.Now()).MaxConcurrent != 0 {
		t.Fatal("key without global limit should be unlimited")
	}
	// Messages 渠道占用的许可，Responses 渠道同一把 Key 立即可见。
	release, err := manager.ForCredential(keypool.CredentialScope("shared"), ratelimit.Config{}).Acquire(t.Context(), 0, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if _, err := manager.ForCredential(keypool.CredentialScope("shared"), ratelimit.Config{}).Acquire(t.Context(), 0, time.Now()); err == nil {
		t.Fatal("second protocol acquired beyond the shared key concurrency")
	}
}

func TestRateLimitConfigReloadUsesChannelUID(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		manager := ratelimit.NewManager()
		defer manager.Stop()
		const protocol = "Messages"
		id := config.KeyRateLimitID("shared")
		a := config.UpstreamConfig{ChannelUID: "a", APIKeys: []string{"shared"}}
		b := config.UpstreamConfig{ChannelUID: "b", APIKeys: []string{"shared"}, RateLimitMaxConcurrent: 1, RateLimitRPM: 10}
		keyLimits := map[string]config.KeyRateLimit{id: {MaxConcurrent: 1}}
		scope := keypool.LimiterScope("shared", "")
		applyChannelRateLimits(manager, config.Config{Upstream: []config.UpstreamConfig{a, b}, KeyRateLimits: keyLimits})
		acquire := func(l *ratelimit.ChannelLimiter) func() {
			t.Helper()
			release, err := l.Acquire(t.Context(), 0, time.Now())
			if err != nil {
				t.Fatal(err)
			}
			return release
		}
		old := manager.Get(protocol, a.ChannelUID)
		releaseA := acquire(old)
		keyA := manager.GetOrCreateScoped(protocol, a.ChannelUID, scope, ratelimit.Config{})
		releaseKeyA := acquire(keyA)
		// 移除持有不限并发许可的 A。B 的首个渠道许可和同名 Key 的渠道内许可均可立即取得。
		applyChannelRateLimits(manager, config.Config{Upstream: []config.UpstreamConfig{b}, KeyRateLimits: keyLimits})
		channelB := manager.ForRequest(protocol, b.ChannelUID, "", ratelimit.Config{})
		keyB := manager.ForRequest(protocol, b.ChannelUID, scope, ratelimit.Config{})
		credential := manager.GetCredential(keypool.CredentialScope("shared"))
		releaseB, releaseKeyB, releaseCredential := acquire(channelB), acquire(keyB), acquire(credential)
		// A 的迟到释放、冷却，以及旧配置快照的查询，不得影响 B。
		releaseA()
		releaseKeyA()
		old.SetCooldown(time.Now().Add(time.Minute))
		keyA.SetCooldown(time.Now().Add(time.Minute))
		if s := channelB.Status(time.Now()); s.InCooldown || s.ActiveRequests != 1 || s.MaxConcurrent != 1 {
			t.Fatalf("B channel inherited A state or lost its own permit: %+v", s)
		}
		if s := keyB.Status(time.Now()); s.InCooldown || s.ActiveRequests != 1 || s.MaxRequests != 10 {
			t.Fatalf("B key scope inherited A state or lost its own limit: %+v", s)
		}

		granted := make(chan func(), 2)
		for _, l := range []*ratelimit.ChannelLimiter{channelB, credential} {
			go func() {
				release, err := l.Acquire(t.Context(), time.Minute, time.Now())
				if err != nil {
					t.Errorf("waiter after B moved: %v", err)
				}
				granted <- release
			}()
		}
		synctest.Wait()
		b.RateLimitMaxConcurrent = 2
		keyLimits = map[string]config.KeyRateLimit{id: {MaxConcurrent: 2}}
		applyChannelRateLimits(manager, config.Config{Upstream: []config.UpstreamConfig{a, b}, KeyRateLimits: keyLimits})
		for range 2 {
			(<-granted)()
		}
		releaseB()
		releaseKeyB()
		releaseCredential()
		for _, l := range []*ratelimit.ChannelLimiter{channelB, credential} {
			if s := l.Status(time.Now()); s.ActiveRequests != 0 || s.MaxConcurrent != 2 {
				t.Fatalf("B lost limit or leaked permit after moving: %+v", s)
			}
		}
		if s := keyB.Status(time.Now()); s.ActiveRequests != 0 {
			t.Fatalf("B key scope leaked permit: %+v", s)
		}
	})
}
