package main

import "testing"

func TestResolveApprovalRedirectPrecedenceAndDefault(t *testing.T) {
	cases := []struct {
		name      string
		flagValue string
		envValue  string
		listen    string
		want      string
	}{
		{name: "flag wins over env", flagValue: "http://localhost:8099/auth/callback", envValue: "http://127.0.0.1:8099/auth/callback", listen: "127.0.0.1:8099", want: "http://localhost:8099/auth/callback"},
		{name: "env wins over default", flagValue: "", envValue: "http://127.0.0.1:8099/auth/callback", listen: "127.0.0.1:8099", want: "http://127.0.0.1:8099/auth/callback"},
		{name: "default canonical localhost", flagValue: "", envValue: "", listen: "127.0.0.1:8099", want: "http://localhost:8099/auth/callback"},
		{name: "default follows listen port", flagValue: "", envValue: "", listen: "127.0.0.1:18099", want: "http://localhost:18099/auth/callback"},
		{name: "whitespace trimmed", flagValue: "  http://localhost:8099/auth/callback  ", envValue: "", listen: "127.0.0.1:8099", want: "http://localhost:8099/auth/callback"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := resolveApprovalRedirect(tc.flagValue, tc.envValue, tc.listen)
			if err != nil {
				t.Fatalf("resolveApprovalRedirect(%q, %q, %q): %v", tc.flagValue, tc.envValue, tc.listen, err)
			}
			if got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestResolveApprovalRedirectRejects(t *testing.T) {
	cases := []struct {
		name      string
		flagValue string
		envValue  string
		listen    string
	}{
		{name: "wrong path", flagValue: "http://localhost:8099/auth/other", listen: "127.0.0.1:8099"},
		{name: "wrong port", flagValue: "http://localhost:9999/auth/callback", listen: "127.0.0.1:8099"},
		{name: "non-loopback host", flagValue: "https://example.com:8099/auth/callback", listen: "127.0.0.1:8099"},
		{name: "https loopback scheme", flagValue: "https://localhost:8099/auth/callback", listen: "127.0.0.1:8099"},
		{name: "query present", flagValue: "http://localhost:8099/auth/callback?x=1", listen: "127.0.0.1:8099"},
		{name: "listen without port and no explicit redirect", listen: "127.0.0.1"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got, err := resolveApprovalRedirect(tc.flagValue, tc.envValue, tc.listen); err == nil {
				t.Fatalf("got %q, want error", got)
			}
		})
	}
}

func TestApprovalBrowserURL(t *testing.T) {
	got, err := approvalBrowserURL("http://localhost:8099/auth/callback")
	if err != nil {
		t.Fatal(err)
	}
	if got != "http://localhost:8099/" {
		t.Fatalf("got %q, want http://localhost:8099/", got)
	}
	if _, err := approvalBrowserURL("://bad"); err == nil {
		t.Fatal("invalid redirect URL accepted, want error")
	}
}
