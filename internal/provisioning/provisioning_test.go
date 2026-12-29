package provisioning

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

type fakeCall struct {
	name, args, stdin string
}
type fakeRunner struct {
	mu     sync.Mutex
	calls  []fakeCall
	out    string
	errOut string
	err    error
}

func (f *fakeRunner) Run(_ context.Context, name string, args []string, stdin string, _ []string) (string, string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, fakeCall{name: name, args: strings.Join(args, " "), stdin: stdin})
	return f.out, f.errOut, f.err
}

func TestFlyProvisioningKeepsSecretsOutOfArgsAndUsesStdin(t *testing.T) {
	r := &fakeRunner{out: `{"sprite":"chase-provider-worker","url":"https://chase-provider.sprites.app","auth":"public"}`}
	f := NewFlyClient(r, nil)
	f.Org = "chase-org"
	ctx := context.Background()
	stream := "BOX_ACCESS_TOKEN=super-secret-box-token\nCHASE_CORE_PUBLIC_KEYS=core-v1:abc\n"
	if err := f.ImportSecrets(ctx, "chase-provider-worker", stream); err != nil {
		t.Fatal(err)
	}
	if err := f.PushSpriteEnv(ctx, "chase-provider-worker", stream); err != nil {
		t.Fatal(err)
	}
	if err := f.CreateSprite(ctx, "chase-agent", "chase-org", "registry.example/chase@sha256:abc", true); err != nil {
		t.Fatal(err)
	}
	if err := f.ActivateSecrets(ctx, "chase-core"); err != nil {
		t.Fatal(err)
	}
	if err := f.RegisterSpriteService(ctx, "chase-provider-worker", "http", "exec /usr/local/bin/chase", 8091, false); err != nil {
		t.Fatal(err)
	}
	if err := f.UploadFile(ctx, "chase-agent", "/tmp/chase-agent", "/home/sprite/chase"); err != nil {
		t.Fatal(err)
	}
	u, err := f.SpriteURL(ctx, "chase-provider-worker")
	if err != nil || u != "https://chase-provider.sprites.app" {
		t.Fatalf("SpriteURL = %q, %v", u, err)
	}
	if err := f.SetSpritePublicURL(ctx, "chase-provider-worker"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.SpriteCurl(ctx, "chase-provider-worker", http.MethodPost, "http://sprite.internal/v1/gateway/pinecone/x/indexes/chase",
		map[string]string{"X-Pinecone-Api-Version": "2026-10"}, `{"documents":[]}`); err != nil {
		t.Fatal(err)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.calls) != 10 {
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
	if r.calls[1].args != "sprites exec --org chase-org -s chase-provider-worker --stdin --no-port-forward -- sh -c umask 077; mkdir -p /home/sprite/.chase; cat > /home/sprite/.chase/service.env" ||
		!strings.Contains(r.calls[1].stdin, "super-secret-box-token") {
		t.Fatalf("sprite env call = %+v", r.calls[1])
	}
	if !strings.Contains(r.calls[2].args, "--no-auto-idle") {
		t.Fatalf("agent sprite not always-on: %s", r.calls[2].args)
	}
	if r.calls[3].args != "secrets deploy --app chase-core" {
		t.Fatalf("activation args = %q", r.calls[3].args)
	}
	if r.calls[4].args != "sprites services register --org chase-org --port 8091 --cmd exec /usr/local/bin/chase chase-provider-worker http" {
		t.Fatalf("sprite service register args = %q", r.calls[4].args)
	}
	if r.calls[5].args != "sprites services restart --org chase-org chase-provider-worker http" {
		t.Fatalf("sprite service restart args = %q", r.calls[5].args)
	}
	if r.calls[6].args != "sprites exec --org chase-org -s chase-agent --no-port-forward --file /tmp/chase-agent:/home/sprite/chase -- sudo chmod 0755 /home/sprite/chase" {
		t.Fatalf("upload args = %q", r.calls[6].args)
	}
	if r.calls[7].args != "sprites url --org chase-org chase-provider-worker --json" {
		t.Fatalf("url args = %q", r.calls[7].args)
	}
	if r.calls[8].args != "sprites config update --org chase-org --url-auth public chase-provider-worker" {
		t.Fatalf("config update args = %q", r.calls[8].args)
	}
	if !strings.HasPrefix(r.calls[9].args, "sprites exec --org chase-org -s chase-provider-worker --no-port-forward --stdin -- curl ") ||
		!strings.Contains(r.calls[9].args, "--data-binary @-") || r.calls[9].stdin != `{"documents":[]}` {
		t.Fatalf("sprite curl call = %+v", r.calls[9])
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

type neonScriptedRunner struct {
	mu    sync.Mutex
	calls []string
}

func (r *neonScriptedRunner) Run(_ context.Context, _ string, args []string, _ string, _ []string) (string, string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	joined := strings.Join(args, " ")
	r.calls = append(r.calls, joined)
	switch {
	case strings.HasPrefix(joined, "branches list"):
		count := 0
		for _, c := range r.calls {
			if strings.HasPrefix(c, "branches create") {
				count++
			}
		}
		if count == 0 {
			return `[{"id":"br-parent","name":"production","primary":true,"pg_version":18}]`, "", nil
		}
		return `[{"id":"br-parent","name":"production","primary":true,"pg_version":18},{"id":"br-new","name":"chase","primary":false,"parent_id":"br-parent","pg_version":18}]`, "", nil
	case strings.HasPrefix(joined, "branches create"):
		return "", "", nil
	case strings.HasPrefix(joined, "roles list"):
		return `[]`, "", nil
	case strings.HasPrefix(joined, "roles create"):
		return "", "", nil
	case strings.HasPrefix(joined, "databases list"):
		return `[]`, "", nil
	case strings.HasPrefix(joined, "databases create"):
		return "", "", nil
	case strings.Contains(joined, "--role-name chase_runtime_app"):
		return "postgresql://runtime:pw@ep-chase.example.test/chase?sslmode=verify-full\n", "", nil
	case strings.HasPrefix(joined, "connection-string br-new "):
		return "postgresql://owner:pw@ep-chase.example.test/chase?sslmode=verify-full\n", "", nil
	default:
		return "", "", os.ErrNotExist
	}
}

func TestNeonCLIProvisioningScopedRolesAndBranchContract(t *testing.T) {
	r := &neonScriptedRunner{}
	n := NewNeonCLIClient(r, nil)
	res, err := n.ProvisionCLI(context.Background(), "proj", "chase", "chase", "chase_migration_owner", "chase_runtime_app")
	if err != nil {
		t.Fatal(err)
	}
	if res.Branch.ID != "br-new" || res.Branch.Name != "chase" || res.Branch.Endpoint != "ep-chase.example.test" {
		t.Fatalf("branch result = %+v", res.Branch)
	}
	if !strings.Contains(res.RuntimeDSN, "runtime:pw@ep-chase.example.test") || !strings.Contains(res.RuntimeDSN, "sslmode=verify-full") ||
		!strings.Contains(res.MigrationDSN, "owner:pw@ep-chase.example.test") || !strings.Contains(res.MigrationDSN, "sslmode=verify-full") {
		t.Fatal("connection strings missing expected role/host/TLS")
	}
	joined := strings.Join(r.calls, "\n")
	for _, want := range []string{
		"branches create --project-id proj --parent br-parent --name chase --no-secrets",
		"roles create --project-id proj --branch br-new --name chase_migration_owner --access admin",
		"databases create --project-id proj --branch br-new --name chase --owner-name chase_migration_owner",
		"roles create --project-id proj --branch br-new --name chase_runtime_app --access read_write --database chase",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("missing Neon CLI call %q in:\n%s", want, joined)
		}
	}
}

type neonExistingBranchRunner struct {
	mu    sync.Mutex
	calls []string
}

func (r *neonExistingBranchRunner) Run(_ context.Context, _ string, args []string, _ string, _ []string) (string, string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	joined := strings.Join(args, " ")
	r.calls = append(r.calls, joined)
	switch {
	case strings.HasPrefix(joined, "branches list"):
		return `[{"id":"br-parent","name":"production","primary":true,"pg_version":18},{"id":"br-new","name":"chase","primary":false,"parent_id":"br-parent","pg_version":18}]`, "", nil
	case strings.HasPrefix(joined, "roles list"):
		return `[{"name":"chase_migration_owner"},{"name":"chase_runtime_app"}]`, "", nil
	case strings.HasPrefix(joined, "databases list"):
		return `[{"name":"chase","owner_name":"chase_migration_owner"},{"name":"neondb","owner_name":"neondb_owner"}]`, "", nil
	case strings.HasPrefix(joined, "connection-string"):
		if !strings.Contains(joined, "--database-name chase") {
			return "", "ERROR: Multiple databases found for the branch, please provide one with the --database-name option: chase, neondb", fmt.Errorf("exit status 1")
		}
		if strings.Contains(joined, "--role-name chase_runtime_app") {
			return "postgresql://runtime:pw@ep-chase.example.test/chase?sslmode=verify-full\n", "", nil
		}
		return "postgresql://owner:pw@ep-chase.example.test/chase?sslmode=verify-full\n", "", nil
	default:
		return "", "", fmt.Errorf("unexpected neon call %q", joined)
	}
}

// Regression: re-provisioning an existing branch with more than one
// database must discover the endpoint with an explicit --database-name;
// the bare connection-string call fails on multi-database branches.
func TestNeonCLIExistingBranchEndpointDiscovery(t *testing.T) {
	r := &neonExistingBranchRunner{}
	n := NewNeonCLIClient(r, nil)
	res, err := n.ProvisionCLI(context.Background(), "proj", "chase", "chase", "chase_migration_owner", "chase_runtime_app")
	if err != nil {
		t.Fatal(err)
	}
	if res.Branch.Endpoint != "ep-chase.example.test" {
		t.Fatalf("endpoint = %q, want ep-chase.example.test", res.Branch.Endpoint)
	}
	joined := strings.Join(r.calls, "\n")
	if !strings.Contains(joined, "--database-name chase") {
		t.Fatalf("endpoint discovery did not pass --database-name chase:\n%s", joined)
	}
	if strings.Contains(joined, "branches create") || strings.Contains(joined, "roles create") || strings.Contains(joined, "databases create") {
		t.Fatalf("existing branch/roles/database were recreated:\n%s", joined)
	}
}

// Regression: Sprite --file writes accept at most 16 MiB, and real
// service binaries exceed that. Oversized uploads must be split into
// parts below the limit and reassembled on the Sprite.
func TestUploadFileSplitsOversizedBinary(t *testing.T) {
	path := filepath.Join(t.TempDir(), "big-chase")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(17 << 20); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	r := &fakeRunner{}
	fc := NewFlyClient(r, nil)
	fc.Org = "chase-org"
	if err := fc.UploadFile(context.Background(), "chase-provider-worker", path, "/home/sprite/chase"); err != nil {
		t.Fatal(err)
	}
	var args []string
	for _, c := range r.calls {
		args = append(args, c.args)
	}
	joined := strings.Join(args, "\n")
	if strings.Contains(joined, path+":/home/sprite/chase ") || strings.HasSuffix(joined, path+":/home/sprite/chase") {
		t.Fatalf("oversized file uploaded directly to dest:\n%s", joined)
	}
	parts := 0
	for _, a := range args {
		if strings.Contains(a, "/home/sprite/chase.part") {
			parts++
		}
	}
	if parts < 2 {
		t.Fatalf("expected multiple .part uploads, calls:\n%s", joined)
	}
	last := args[len(args)-1]
	if !strings.Contains(last, "sudo") || !strings.Contains(last, "cat ") ||
		!strings.Contains(last, ".part0") || !strings.Contains(last, "chmod 0755") ||
		!strings.Contains(last, ".new") || !strings.Contains(last, "mv ") {
		t.Fatalf("assembly call = %q\nall calls:\n%s", last, joined)
	}
	if strings.Contains(last, "> /home/sprite/chase &&") {
		t.Fatalf("assembly truncates the running destination in place: %q", last)
	}
}

// Regression: multipart upload failures must surface curl's stderr (e.g.
// expectable local read errors) instead of the bare generic message, or
// the root cause is invisible from the provisioning output.
func TestSpriteMultipartUploadSurfacesCurlError(t *testing.T) {
	r := &fakeRunner{errOut: "curl: (26) read error getting mime data", err: fmt.Errorf("exit status 26")}
	f := NewFlyClient(r, nil)
	f.Org = "chase-org"
	_, err := f.SpriteMultipartUpload(context.Background(), "chase-provider-worker",
		"http://sprite.internal/v1/gateway/box/upload/files/content",
		"/tmp/doc.pdf", "/tmp/doc.pdf", `{"name":"doc.pdf"}`)
	if err == nil || !strings.Contains(err.Error(), "curl: (26)") {
		t.Fatalf("multipart error = %v, want curl stderr surfaced", err)
	}
}

// Regression: SpriteCurlRaw failures must surface the response body
// (gateway/provider JSON errors) so the failing stage is identifiable
// from provisioning output alone.
func TestSpriteCurlRawSurfacesResponseBodyOnError(t *testing.T) {
	r := &fakeRunner{out: `{"error":{"code":"UNAVAILABLE","message":"index not ready"}}`, err: fmt.Errorf("exit status 22")}
	f := NewFlyClient(r, nil)
	f.Org = "chase-org"
	_, err := f.SpriteCurlRaw(context.Background(), "chase-provider-worker", "POST", "http://sprite.internal/v1/gateway/pinecone/x/indexes/chase/namespaces/t/documents/upsert", nil, `{"documents":[]}`)
	if err == nil || !strings.Contains(err.Error(), "index not ready") {
		t.Fatalf("curlraw error = %v, want response body surfaced", err)
	}
}

type dirFakeRunner struct{ calls []string }

func (f *dirFakeRunner) Run(_ context.Context, name string, args []string, stdin string, _ []string) (string, string, error) {
	return "", "", fmt.Errorf("Run should not be used when Dir is set")
}

func (f *dirFakeRunner) RunInDir(_ context.Context, name string, args []string, stdin string, _ []string, dir string) (string, string, error) {
	f.calls = append(f.calls, dir+"|"+name+" "+strings.Join(args, " "))
	return "", "", nil
}

func TestDeployAppHonorsWorkingDirectory(t *testing.T) {
	ctx := context.Background()
	r := &dirFakeRunner{}
	f := NewFlyClient(r, nil)
	f.Dir = "/tmp/archive-xyz"
	if err := f.DeployApp(ctx, "chase-core", "deploy/fly/chase-core.toml"); err != nil {
		t.Fatal(err)
	}
	if len(r.calls) != 1 || !strings.HasPrefix(r.calls[0], "/tmp/archive-xyz|") {
		t.Fatalf("DeployApp calls = %v, want archive dir", r.calls)
	}
	// Dir set on a runner without RunInDir support fails closed.
	plain := NewFlyClient(&fakeRunner{}, nil)
	plain.Dir = "/tmp/archive-xyz"
	if err := plain.DeployApp(ctx, "chase-core", ""); err == nil {
		t.Fatal("DeployApp with Dir on plain runner accepted, want error")
	}
	// No Dir: legacy Run path unchanged.
	legacy := NewFlyClient(&fakeRunner{}, nil)
	if err := legacy.DeployApp(ctx, "chase-core", ""); err != nil {
		t.Fatalf("DeployApp without Dir: %v", err)
	}
}

func TestMachineInventoryParsesImages(t *testing.T) {
	r := &fakeRunner{out: `[{"id":"m1","state":"started","config":{"image":"registry/app:v1"}},{"id":"m2","config":{"image":"registry/app:v1"}}]`}
	f := NewFlyClient(r, nil)
	refs, err := f.MachineInventory(context.Background(), "chase-core")
	if err != nil {
		t.Fatal(err)
	}
	if len(refs) != 2 || refs[0].ID != "m1" || refs[0].Image != "registry/app:v1" {
		t.Fatalf("refs = %+v", refs)
	}
	// Args carry no secrets and request JSON inventory.
	found := false
	for _, c := range r.calls {
		if strings.Contains(c.args, "machine list") && strings.Contains(c.args, "--json") {
			found = true
		}
	}
	if !found {
		t.Fatalf("machine list call missing: %+v", r.calls)
	}
}

func TestNeonRetentionFromProjectSettings(t *testing.T) {
	cases := []struct {
		name string
		body string
		want int64
	}{
		{"nested settings", `{"project":{"id":"p1","settings":{"history_retention_seconds":172800}}}`, 172800},
		{"top level", `{"project":{"id":"p1","history_retention_seconds":86400}}`, 86400},
	}
	for _, tc := range cases {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !strings.HasSuffix(r.URL.Path, "/projects/p1") {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(tc.body))
		}))
		n := NewNeonClient(srv.URL, "test-key", srv.Client())
		got, err := n.ProjectRetentionSeconds(context.Background(), "p1")
		srv.Close()
		if err != nil || got != tc.want {
			t.Fatalf("%s: retention = %d, %v; want %d", tc.name, got, err, tc.want)
		}
	}
	// Missing field fails closed.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"project":{"id":"p1"}}`))
	}))
	defer srv.Close()
	n := NewNeonClient(srv.URL, "test-key", srv.Client())
	if _, err := n.ProjectRetentionSeconds(context.Background(), "p1"); err == nil {
		t.Fatal("missing retention accepted")
	}
	// Branch identity read.
	srv2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"branch":{"id":"br-1","name":"chase","parent_id":"br-0"}}`))
	}))
	defer srv2.Close()
	n2 := NewNeonClient(srv2.URL, "test-key", srv2.Client())
	br, err := n2.BranchInfo(context.Background(), "p1", "br-1")
	if err != nil || br.ID != "br-1" || br.Name != "chase" {
		t.Fatalf("branch = %+v, %v", br, err)
	}
}
