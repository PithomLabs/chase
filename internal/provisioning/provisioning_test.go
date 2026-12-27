package provisioning

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

type fakeCall struct {
	name, args, stdin string
}
type fakeRunner struct {
	mu    sync.Mutex
	calls []fakeCall
	err   error
}

func (f *fakeRunner) Run(_ context.Context, name string, args []string, stdin string, _ []string) (string, string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, fakeCall{name: name, args: strings.Join(args, " "), stdin: stdin})
	return "", "", f.err
}

func TestFlyProvisioningKeepsSecretsOutOfArgsAndUsesStdin(t *testing.T) {
	r := &fakeRunner{}
	f := NewFlyClient(r, nil)
	stream := "BOX_ACCESS_TOKEN=super-secret-box-token\nCHASE_CORE_PUBLIC_KEYS=core-v1:abc\n"
	if err := f.ImportSecrets(context.Background(), "chase-provider-worker", stream); err != nil {
		t.Fatal(err)
	}
	if err := f.PushSpriteEnv(context.Background(), "chase-provider-worker", stream); err != nil {
		t.Fatal(err)
	}
	if err := f.CreateSprite(context.Background(), "chase-agent", "chase-org", "registry.example/chase@sha256:abc", true); err != nil {
		t.Fatal(err)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.calls) != 3 {
		t.Fatalf("calls = %d", len(r.calls))
	}
	for _, c := range r.calls {
		if strings.Contains(c.args, "super-secret-box-token") || strings.Contains(c.args, "chase-v1:abc") {
			t.Fatalf("secret leaked into argv: %s", c.args)
		}
	}
	if !strings.Contains(r.calls[0].stdin, "super-secret-box-token") ||
		!strings.Contains(r.calls[0].args, "secrets import --app chase-provider-worker --stage") {
		t.Fatalf("secrets import call = %+v", r.calls[0])
	}
	if !strings.Contains(r.calls[1].args, "sprites exec -s chase-provider-worker --stdin") ||
		!strings.Contains(r.calls[1].stdin, "super-secret-box-token") {
		t.Fatalf("sprite env call = %+v", r.calls[1])
	}
	if !strings.Contains(r.calls[2].args, "--no-auto-idle") {
		t.Fatalf("agent sprite not always-on: %s", r.calls[2].args)
	}
}

func TestNeonProvisioningCreatesMissingRolesAndReturnsURIs(t *testing.T) {
	var calls []string
	var mu sync.Mutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer neon-secret-key" {
			t.Errorf("missing/bad Neon API auth")
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		mu.Lock()
		calls = append(calls, r.Method+" "+r.URL.Path+"?"+r.URL.RawQuery)
		mu.Unlock()
		switch {
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/roles"):
			// Only migration role exists initially.
			_ = json.NewEncoder(w).Encode(map[string]any{"roles": []map[string]string{{"name": "chase_migration_owner"}}})
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/roles"):
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"role":{"name":"created"}}`))
		case strings.Contains(r.URL.Path, "/connection_uri"):
			role := r.URL.Query().Get("role_name")
			_ = json.NewEncoder(w).Encode(map[string]any{"uri": "postgres://" + role + ":pw@db.example.test/chase"})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	n := NewNeonClient(srv.URL, "neon-secret-key", srv.Client())
	runtimeDSN, migrationDSN, err := n.EnsureRoles(context.Background(), "proj-1", "br-1", "chase", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(runtimeDSN, "chase_runtime_app") || !strings.Contains(migrationDSN, "chase_migration_owner") {
		t.Fatalf("unexpected DSN roles returned")
	}
	if !strings.Contains(runtimeDSN, "sslmode=verify-full") || !strings.Contains(migrationDSN, "sslmode=verify-full") {
		t.Fatalf("DSNs missing verify-full")
	}
	mu.Lock()
	defer mu.Unlock()
	postCount := 0
	for _, c := range calls {
		if strings.HasPrefix(c, "POST ") {
			postCount++
		}
	}
	if postCount != 1 {
		t.Fatalf("expected exactly one missing role create, calls=%v", calls)
	}
}
