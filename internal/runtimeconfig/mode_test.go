package runtimeconfig

import "testing"

func TestRequireModeFailsClosedOnEmptyOrUnknown(t *testing.T) {
	for _, raw := range []string{"", "  ", "fixture", "production"} {
		if _, err := RequireMode("CHASE_PROVIDER_MODE", raw); err == nil {
			t.Errorf("RequireMode accepted %q", raw)
		}
	}
	for _, want := range []string{"local", "live", " LIVE "} {
		got, err := RequireMode("CHASE_PROVIDER_MODE", want)
		if err != nil {
			t.Fatalf("RequireMode(%q): %v", want, err)
		}
		if got != "live" && got != "local" {
			t.Fatalf("RequireMode(%q) = %q", want, got)
		}
	}
}
