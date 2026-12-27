package host

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestGoogleEndpointValidationAndNoRedirect(t *testing.T) {
	for _, ok := range []string{
		"https://oauth2.googleapis.com/token",
		"https://accounts.google.com/o/oauth2/token",
		"http://127.0.0.1:1234/token",
	} {
		if err := validateGoogleEndpointURL(ok, "token"); err != nil {
			t.Errorf("trusted endpoint %q rejected: %v", ok, err)
		}
	}
	for _, bad := range []string{
		"http://oauth2.googleapis.com/token",
		"https://evil.example/token",
		"https://oauth2.googleapis.com.evil.example/token",
		"https://oauth2.googleapis.com/../token",
	} {
		if err := validateGoogleEndpointURL(bad, "token"); err == nil {
			t.Errorf("untrusted endpoint %q accepted", bad)
		}
	}
	redirected := false
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		redirected = true
		w.WriteHeader(http.StatusOK)
	}))
	defer target.Close()
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusFound)
	}))
	defer source.Close()
	req, _ := http.NewRequestWithContext(context.Background(), http.MethodPost, source.URL, strings.NewReader("x"))
	resp, err := boundedNoRedirectClient(2 * time.Second).Do(req)
	if err == nil {
		_ = resp.Body.Close()
		t.Fatal("Google token client followed redirect")
	}
	if redirected {
		t.Fatal("redirect target received request")
	}
}

func TestHostBuildRejectsUntrustedGoogleEndpoints(t *testing.T) {
	cfg := Config{DatabaseURL: "postgres://u:p@127.0.0.1:1/x", LocalDB: true, GoogleTokenURL: "https://evil.example/token"}
	if _, err := Build(context.Background(), cfg); err == nil || !strings.Contains(err.Error(), "endpoint") {
		t.Fatalf("untrusted Google endpoint accepted: %v", err)
	}
}
