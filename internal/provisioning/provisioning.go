// Package provisioning implements coding-agent-driven Fly/Neon provisioning
// helpers. Secrets are passed only via stdin/environment, never command args
// or logs.
package provisioning

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"time"
)

type Runner interface {
	Run(ctx context.Context, name string, args []string, stdin string, env []string) (string, string, error)
}

type ExecRunner struct{}

func (ExecRunner) Run(ctx context.Context, name string, args []string, stdin string, env []string) (string, string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdin = strings.NewReader(stdin)
	if len(env) > 0 {
		cmd.Env = append(os.Environ(), env...)
	}
	var out, errb bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errb
	err := cmd.Run()
	return out.String(), errb.String(), err
}

type FlyClient struct {
	Bin   string
	Run   Runner
	Extra []string // env entries like FLY_API_TOKEN=... never logged
}

func NewFlyClient(runner Runner, env []string) *FlyClient {
	if runner == nil {
		runner = ExecRunner{}
	}
	return &FlyClient{Bin: "fly", Run: runner, Extra: env}
}

func (f *FlyClient) AuthCheck(ctx context.Context) error {
	if f == nil || f.Run == nil {
		return fmt.Errorf("fly runner unavailable")
	}
	_, _, err := f.Run.Run(ctx, f.Bin, []string{"auth", "whoami"}, "", f.Extra)
	if err != nil {
		return fmt.Errorf("Fly authentication unavailable; authorize browser fly login or provide FLY_API_TOKEN through approved agent secret source")
	}
	return nil
}

func (f *FlyClient) CreateApp(ctx context.Context, app, org string) error {
	if app == "" || org == "" {
		return fmt.Errorf("Fly app and org required")
	}
	_, stderr, err := f.Run.Run(ctx, f.Bin, []string{"apps", "create", app, "--org", org}, "", f.Extra)
	if err != nil && !strings.Contains(strings.ToLower(stderr), "already exists") && !strings.Contains(strings.ToLower(stderr), "already been taken") {
		return fmt.Errorf("create Fly app %s failed", app)
	}
	return nil
}

func (f *FlyClient) ImportSecrets(ctx context.Context, app, stream string) error {
	if app == "" {
		return fmt.Errorf("Fly app required")
	}
	if len(stream) == 0 {
		return fmt.Errorf("no secrets to import for %s", app)
	}
	_, _, err := f.Run.Run(ctx, f.Bin, []string{"secrets", "import", "--app", app, "--stage"}, stream, f.Extra)
	if err != nil {
		return fmt.Errorf("Fly secret import failed for %s", app)
	}
	return nil
}

func (f *FlyClient) DeployApp(ctx context.Context, app, configPath string) error {
	if app == "" {
		return fmt.Errorf("Fly app required")
	}
	args := []string{"deploy", "--app", app, "--remote-only", "--yes"}
	if configPath != "" {
		args = append(args, "--config", configPath)
	}
	_, _, err := f.Run.Run(ctx, f.Bin, args, "", f.Extra)
	if err != nil {
		return fmt.Errorf("Fly deploy failed for %s", app)
	}
	return nil
}

func (f *FlyClient) CreateSprite(ctx context.Context, name, org, image string, alwaysOn bool) error {
	if name == "" || org == "" {
		return fmt.Errorf("Sprite name and org required")
	}
	args := []string{"sprites", "create", name, "--org", org, "--skip-console"}
	if image != "" {
		args = append(args, "--image", image)
	}
	if alwaysOn {
		args = append(args, "--no-auto-idle")
	}
	_, stderr, err := f.Run.Run(ctx, f.Bin, args, "", f.Extra)
	if err != nil && !strings.Contains(strings.ToLower(stderr), "already exists") {
		return fmt.Errorf("create Sprite %s failed", name)
	}
	return nil
}

// PushSpriteEnv writes the service env file through stdin into the sprite
// (never via command args) and restricts its permissions.
func (f *FlyClient) PushSpriteEnv(ctx context.Context, sprite, stream string) error {
	if sprite == "" || stream == "" {
		return fmt.Errorf("Sprite and env stream required")
	}
	script := "umask 077; mkdir -p /home/sprite/.chase; cat > /home/sprite/.chase/service.env"
	args := []string{"sprites", "exec", "-s", sprite, "--stdin", "--no-port-forward", "--", "sh", "-c", script}
	_, _, err := f.Run.Run(ctx, f.Bin, args, stream, f.Extra)
	if err != nil {
		return fmt.Errorf("Sprite env delivery failed for %s", sprite)
	}
	return nil
}

func (f *FlyClient) RegisterSpriteService(ctx context.Context, sprite, serviceName, command string, port int, alwaysOn bool) error {
	args := []string{"sprites", "services", "register", "-s", sprite, serviceName}
	if port > 0 {
		args = append(args, "--port", fmt.Sprintf("%d", port))
	}
	args = append(args, "--cmd", command)
	if alwaysOn {
		args = append(args, "--restart", "always")
	}
	_, _, err := f.Run.Run(ctx, f.Bin, args, "", f.Extra)
	if err != nil {
		return fmt.Errorf("Sprite service registration failed for %s/%s", sprite, serviceName)
	}
	return nil
}

type NeonClient struct {
	BaseURL string
	APIKey  string
	Client  *http.Client
}

func NewNeonClient(baseURL, apiKey string, client *http.Client) *NeonClient {
	if baseURL == "" {
		baseURL = "https://console.neon.tech"
	}
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}
	return &NeonClient{BaseURL: strings.TrimRight(baseURL, "/"), APIKey: apiKey, Client: client}
}

type NeonRole struct {
	Name string `json:"name"`
}

func (n *NeonClient) request(ctx context.Context, method, path string, body any, out any) error {
	if strings.TrimSpace(n.APIKey) == "" {
		return fmt.Errorf("NEON_API_KEY unavailable")
	}
	var rdr io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rdr = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, n.BaseURL+path, rdr)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+n.APIKey)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := n.Client.Do(req)
	if err != nil {
		return fmt.Errorf("Neon API request failed")
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("Neon API returned HTTP %d", resp.StatusCode)
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			return fmt.Errorf("Neon API malformed response")
		}
	}
	return nil
}

func (n *NeonClient) listRoles(ctx context.Context, projectID, branchID string) ([]string, error) {
	var doc struct {
		Roles []NeonRole `json:"roles"`
	}
	if err := n.request(ctx, http.MethodGet,
		fmt.Sprintf("/api/v2/projects/%s/branches/%s/roles", url.PathEscape(projectID), url.PathEscape(branchID)),
		nil, &doc); err != nil {
		return nil, err
	}
	out := make([]string, 0, len(doc.Roles))
	for _, r := range doc.Roles {
		out = append(out, r.Name)
	}
	return out, nil
}

func (n *NeonClient) ensureRole(ctx context.Context, projectID, branchID, name string) error {
	roles, err := n.listRoles(ctx, projectID, branchID)
	if err != nil {
		return err
	}
	for _, r := range roles {
		if r == name {
			return nil
		}
	}
	body := map[string]any{"role": map[string]any{"name": name}}
	if err := n.request(ctx, http.MethodPost,
		fmt.Sprintf("/api/v2/projects/%s/branches/%s/roles", url.PathEscape(projectID), url.PathEscape(branchID)),
		body, nil); err != nil {
		return err
	}
	return nil
}

func (n *NeonClient) connectionURI(ctx context.Context, projectID, branchID, role, database string) (string, error) {
	q := url.Values{"branch_id": {branchID}, "role_name": {role}, "database_name": {database}, "pooled": {"false"}}
	var doc struct {
		URI string `json:"uri"`
	}
	if err := n.request(ctx, http.MethodGet,
		fmt.Sprintf("/api/v2/projects/%s/connection_uri?%s", url.PathEscape(projectID), q.Encode()), nil, &doc); err != nil {
		return "", err
	}
	if strings.TrimSpace(doc.URI) == "" {
		return "", fmt.Errorf("Neon API returned no connection URI")
	}
	return doc.URI, nil
}

// EnsureRoles creates/reuses migration-owner and runtime NOBYPASSRLS roles and
// returns their DSNs in memory only.
func (n *NeonClient) EnsureRoles(ctx context.Context, projectID, branchID, database, migrationRole, runtimeRole string) (runtimeDSN, migrationDSN string, err error) {
	if projectID == "" || branchID == "" || database == "" {
		return "", "", fmt.Errorf("NEON_PROJECT_ID, NEON_BRANCH_ID and database name required")
	}
	if migrationRole == "" {
		migrationRole = "chase_migration_owner"
	}
	if runtimeRole == "" {
		runtimeRole = "chase_runtime_app"
	}
	if err := n.ensureRole(ctx, projectID, branchID, migrationRole); err != nil {
		return "", "", err
	}
	if err := n.ensureRole(ctx, projectID, branchID, runtimeRole); err != nil {
		return "", "", err
	}
	migrationDSN, err = n.connectionURI(ctx, projectID, branchID, migrationRole, database)
	if err != nil {
		return "", "", err
	}
	runtimeDSN, err = n.connectionURI(ctx, projectID, branchID, runtimeRole, database)
	if err != nil {
		return "", "", err
	}
	// Force TLS verification for live DSNs without printing values.
	runtimeDSN = ensureVerifyFull(runtimeDSN)
	migrationDSN = ensureVerifyFull(migrationDSN)
	return runtimeDSN, migrationDSN, nil
}

func ensureVerifyFull(dsn string) string {
	if strings.Contains(dsn, "sslmode=") {
		return dsn
	}
	sep := "?"
	if strings.Contains(dsn, "?") {
		sep = "&"
	}
	return dsn + sep + "sslmode=verify-full"
}
