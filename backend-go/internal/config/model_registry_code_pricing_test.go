package config

import "testing"

func TestKimiCodeAliasesKeepContextWindow(t *testing.T) {
	for _, model := range []string{"k3", "k3[1m]", "k3-256k", "k3.1-pro", "k3.1-pro-highspeed", "k3.2-flash", "kimi-for-coding", "kimi-for-coding-highspeed"} {
		capability := ResolveUpstreamCapability(model, nil, nil).Capability
		if capability.ContextWindowTokens == 0 {
			t.Errorf("%s: window=%d", model, capability.ContextWindowTokens)
		}
	}
}

func TestKimiK32FlashAgentProfiles(t *testing.T) {
	for _, model := range []string{"k3.2-flash", "kimi-k3.2-flash"} {
		t.Run(model, func(t *testing.T) {
			resolved := ResolveAgentModelProfile(model, nil)
			profile := resolved.Profile
			if !resolved.Known || profile.DisplayName != "Kimi K3.2 Flash" {
				t.Fatalf("resolved = %+v", resolved)
			}
			if profile.ContextWindowTokens != 1048576 || profile.MaxContextWindowTokens != 1048576 || profile.MaxOutputTokens != 0 {
				t.Errorf("unexpected token limits: %+v", profile)
			}
			efforts := profile.ReasoningEfforts
			if len(efforts) != 3 || efforts[0] != "low" || efforts[1] != "high" || efforts[2] != "max" {
				t.Errorf("reasoning efforts = %v", efforts)
			}
		})
	}
}
