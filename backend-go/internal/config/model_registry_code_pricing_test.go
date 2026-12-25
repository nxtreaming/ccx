package config

import (
	"slices"
	"testing"
)

func TestKimiCodeAliasesKeepContextWindow(t *testing.T) {
	for _, model := range []string{"k3", "k3[1m]", "k3-256k", "k3.1-pro", "k3.1-pro-highspeed", "k3.2-flash", "kimi-for-coding", "kimi-for-coding-highspeed"} {
		capability := ResolveUpstreamCapability(model, nil, nil).Capability
		if capability.ContextWindowTokens == 0 {
			t.Errorf("%s: window=%d", model, capability.ContextWindowTokens)
		}
	}
}

func TestKimiK32FlashAgentProfiles(t *testing.T) {
	for _, tt := range []struct {
		model     string
		maxOutput int
		efforts   []string
	}{
		{"k3.2-flash", 0, []string{"low", "high", "max"}},
		{"kimi-k3.2-flash", 1048576, []string{"low", "medium", "high", "xhigh", "max"}},
	} {
		t.Run(tt.model, func(t *testing.T) {
			resolved := ResolveAgentModelProfile(tt.model, nil)
			profile := resolved.Profile
			if !resolved.Known || profile.DisplayName != "Kimi K3.2 Flash" {
				t.Fatalf("resolved = %+v", resolved)
			}
			if profile.ContextWindowTokens != 1048576 || profile.MaxContextWindowTokens != 1048576 || profile.MaxOutputTokens != tt.maxOutput {
				t.Errorf("unexpected token limits: %+v", profile)
			}
			if !slices.Equal(profile.ReasoningEfforts, tt.efforts) {
				t.Errorf("reasoning efforts = %v, want %v", profile.ReasoningEfforts, tt.efforts)
			}

			capability := ResolveUpstreamCapability(tt.model, nil, nil).Capability
			if capability.MaxOutputTokens != tt.maxOutput {
				t.Errorf("capability max output = %d, want %d", capability.MaxOutputTokens, tt.maxOutput)
			}
			if !slices.Equal(capability.ReasoningEfforts, tt.efforts) {
				t.Errorf("capability reasoning efforts = %v, want %v", capability.ReasoningEfforts, tt.efforts)
			}
		})
	}
}
