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
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type Runner interface {
	Run(ctx context.Context, name string, args []string, stdin string, env []string) (string, string, error)
}

type ExecRunner struct{}

func (ExecRunner) Run(ctx context.Context, name string, args []string, stdin string, env []string) (string, string, error) {
	return ExecRunner{}.RunInDir(ctx, name, args, stdin, env, "")
}

// RunInDir runs the command with an explicit working directory
// (empty = process working directory). Deployments that must build
// from an immutable source snapshot set the directory to the
// extracted archive instead of the operator's checkout.
func (ExecRunner) RunInDir(ctx context.Context, name string, args []string, stdin string, env []string, dir string) (string, string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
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

// DirRunner is implemented by runners that honor a working directory.
type DirRunner interface {
	RunInDir(ctx context.Context, name string, args []string, stdin string, env []string, dir string) (string, string, error)
}

type FlyClient struct {
	Bin   string
	Run   Runner
	Org   string
	Extra []string // env entries like FLY_API_TOKEN=... never logged
	// Dir, when set, is the working directory for DeployApp
	// (immutable archive extraction); other commands ignore it.
	Dir string
}

func (f *FlyClient) runInDir(ctx context.Context, name string, args []string, stdin string) (string, string, error) {
	if f.Dir == "" {
		return f.Run.Run(ctx, name, args, stdin, f.Extra)
	}
	dr, ok := f.Run.(DirRunner)
	if !ok {
		return "", "", fmt.Errorf("command runner does not support a working directory")
	}
	return dr.RunInDir(ctx, name, args, stdin, f.Extra, f.Dir)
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
	_, _, err := f.runInDir(ctx, f.Bin, args, "")
	if err != nil {
		return fmt.Errorf("Fly deploy failed for %s", app)
	}
	return nil
}

// ActivateSecrets applies previously staged secrets explicitly. It must only
// be called after every service stream has staged successfully.
func (f *FlyClient) ActivateSecrets(ctx context.Context, app string) error {
	if app == "" {
		return fmt.Errorf("Fly app required")
	}
	_, _, err := f.Run.Run(ctx, f.Bin, []string{"secrets", "deploy", "--app", app}, "", f.Extra)
	if err != nil {
		return fmt.Errorf("Fly staged secret activation failed for %s", app)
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
	if err != nil && !strings.Contains(strings.ToLower(stderr), "already exists") &&
		!strings.Contains(strings.ToLower(stderr), "already been taken") {
		return fmt.Errorf("create Sprite %s failed", name)
	}
	return nil
}

// PushSpriteEnv writes the service env file through stdin into the sprite
// (never via command args) and restricts its permissions.
func (f *FlyClient) execPrefix(sprite string) []string {
	args := []string{"sprites", "exec"}
	if f.Org != "" {
		args = append(args, "--org", f.Org)
	}
	args = append(args, "-s", sprite)
	return args
}

func (f *FlyClient) PushSpriteEnv(ctx context.Context, sprite, stream string) error {
	if sprite == "" || stream == "" {
		return fmt.Errorf("Sprite and env stream required")
	}
	script := "umask 077; mkdir -p /home/sprite/.chase; cat > /home/sprite/.chase/service.env"
	args := append(f.execPrefix(sprite), "--stdin", "--no-port-forward", "--", "sh", "-c", script)
	_, _, err := f.Run.Run(ctx, f.Bin, args, stream, f.Extra)
	if err != nil {
		return fmt.Errorf("Sprite env delivery failed for %s", sprite)
	}
	return nil
}

// spriteUploadChunkBytes stays well under the 16 MiB per-write limit
// flyctl enforces on --file uploads to a Sprite.
const spriteUploadChunkBytes = 8 << 20

func spriteUploadErr(sprite, stderr string, err error) error {
	if msg := strings.TrimSpace(stderr); msg != "" {
		return fmt.Errorf("Sprite binary upload failed for %s: %s", sprite, msg)
	}
	return fmt.Errorf("Sprite binary upload failed for %s", sprite)
}

// UploadFile uploads a local binary/file into a Sprite using flyctl's
// documented --file source:dest mechanism and marks it executable.
// Files larger than one chunk are uploaded in parts and reassembled on
// the Sprite, since a single --file write accepts at most 16 MiB.
func (f *FlyClient) UploadFile(ctx context.Context, sprite, localPath, destPath string) error {
	if sprite == "" || localPath == "" || destPath == "" {
		return fmt.Errorf("Sprite, local file and destination required")
	}
	if info, err := os.Stat(localPath); err == nil && info.Size() > spriteUploadChunkBytes {
		return f.uploadFileInParts(ctx, sprite, localPath, destPath, info.Size())
	}
	// Uploaded files are root-owned in the Sprite while exec runs as the
	// unprivileged sprite user, so chmod needs the passwordless sudo the
	// sprite image grants; a plain chmod fails with EPERM.
	args := append(f.execPrefix(sprite), "--no-port-forward", "--file", localPath+":"+destPath, "--", "sudo", "chmod", "0755", destPath)
	_, stderr, err := f.Run.Run(ctx, f.Bin, args, "", f.Extra)
	if err != nil {
		return spriteUploadErr(sprite, stderr, err)
	}
	return nil
}

func (f *FlyClient) uploadFileInParts(ctx context.Context, sprite, localPath, destPath string, size int64) error {
	if strings.ContainsAny(destPath, " \t'\"`$;|&<>\\") {
		return fmt.Errorf("Sprite upload destination %q is not a plain path", destPath)
	}
	src, err := os.Open(localPath)
	if err != nil {
		return fmt.Errorf("Sprite binary upload failed for %s: %w", sprite, err)
	}
	defer src.Close()
	dir, err := os.MkdirTemp("", "chase-sprite-upload-*")
	if err != nil {
		return fmt.Errorf("Sprite binary upload failed for %s: %w", sprite, err)
	}
	defer os.RemoveAll(dir)
	var remoteParts []string
	for offset := int64(0); offset < size; offset += spriteUploadChunkBytes {
		chunk := int64(spriteUploadChunkBytes)
		if rem := size - offset; rem < chunk {
			chunk = rem
		}
		partPath := filepath.Join(dir, fmt.Sprintf("part%d", len(remoteParts)))
		pf, err := os.Create(partPath)
		if err != nil {
			return fmt.Errorf("Sprite binary upload failed for %s: %w", sprite, err)
		}
		_, copyErr := io.CopyN(pf, src, chunk)
		closeErr := pf.Close()
		if copyErr != nil {
			return fmt.Errorf("Sprite binary upload failed for %s: %w", sprite, copyErr)
		}
		if closeErr != nil {
			return fmt.Errorf("Sprite binary upload failed for %s: %w", sprite, closeErr)
		}
		remotePart := fmt.Sprintf("%s.part%d", destPath, len(remoteParts))
		args := append(f.execPrefix(sprite), "--no-port-forward", "--file", partPath+":"+remotePart, "--", "true")
		if _, stderr, err := f.Run.Run(ctx, f.Bin, args, "", f.Extra); err != nil {
			return spriteUploadErr(sprite, stderr, err)
		}
		remoteParts = append(remoteParts, remotePart)
	}
	// Assemble into a sibling temp file and rename over the destination:
	// truncating the destination in place fails with ETXTBSY while the
	// previously deployed binary is still running, but rename replaces
	// it atomically.
	tmpDest := destPath + ".new"
	script := "cat " + strings.Join(remoteParts, " ") + " > " + tmpDest +
		" && chmod 0755 " + tmpDest + " && mv " + tmpDest + " " + destPath +
		" && rm -f " + strings.Join(remoteParts, " ")
	args := append(f.execPrefix(sprite), "--no-port-forward", "--", "sudo", "sh", "-c", script)
	if _, stderr, err := f.Run.Run(ctx, f.Bin, args, "", f.Extra); err != nil {
		return spriteUploadErr(sprite, stderr, err)
	}
	return nil
}

func (f *FlyClient) RegisterSpriteService(ctx context.Context, sprite, serviceName, command string, port int, alwaysOn bool) error {
	// flyctl v0.5.x: fly sprites services register [flags] [sprite-name] <service>
	args := []string{"sprites", "services", "register"}
	if f.Org != "" {
		args = append(args, "--org", f.Org)
	}
	if port > 0 {
		args = append(args, "--port", fmt.Sprintf("%d", port))
	}
	args = append(args, "--cmd", command)
	if alwaysOn {
		args = append(args, "--restart", "always")
	}
	args = append(args, sprite, serviceName)
	_, _, err := f.Run.Run(ctx, f.Bin, args, "", f.Extra)
	if err != nil {
		return fmt.Errorf("Sprite service registration failed for %s/%s", sprite, serviceName)
	}
	// Registration alone does not restart a running service; without this
	// the sprite keeps executing the previously deployed binary.
	rargs := []string{"sprites", "services", "restart"}
	if f.Org != "" {
		rargs = append(rargs, "--org", f.Org)
	}
	rargs = append(rargs, sprite, serviceName)
	if _, _, err := f.Run.Run(ctx, f.Bin, rargs, "", f.Extra); err != nil {
		return fmt.Errorf("Sprite service restart failed for %s/%s", sprite, serviceName)
	}
	return nil
}

func (f *FlyClient) SpriteURL(ctx context.Context, sprite string) (string, error) {
	if sprite == "" {
		return "", fmt.Errorf("Sprite required")
	}
	args := []string{"sprites", "url"}
	if f.Org != "" {
		args = append(args, "--org", f.Org)
	}
	args = append(args, sprite, "--json")
	out, _, err := f.Run.Run(ctx, f.Bin, args, "", f.Extra)
	if err != nil {
		return "", fmt.Errorf("Sprite URL lookup failed for %s", sprite)
	}
	var doc struct {
		URL string `json:"url"`
	}
	if json.Unmarshal([]byte(out), &doc) != nil || strings.TrimSpace(doc.URL) == "" {
		return "", fmt.Errorf("Sprite URL lookup returned malformed data for %s", sprite)
	}
	return strings.TrimRight(strings.TrimSpace(doc.URL), "/"), nil
}

func (f *FlyClient) SetSpritePublicURL(ctx context.Context, sprite string) error {
	if sprite == "" {
		return fmt.Errorf("Sprite required")
	}
	args := []string{"sprites", "config", "update"}
	if f.Org != "" {
		args = append(args, "--org", f.Org)
	}
	args = append(args, "--url-auth", "public", sprite)
	_, _, err := f.Run.Run(ctx, f.Bin, args, "", f.Extra)
	if err != nil {
		return fmt.Errorf("Sprite public URL configuration failed for %s", sprite)
	}
	return nil
}

// SpriteCurl performs an HTTP request from inside a Sprite (where Fly
// connector gateways are reachable) without exposing credentials. The body and
// response are JSON/text; callers must never place secrets in the body.
func (f *FlyClient) SpriteExec(ctx context.Context, sprite, script, stdin string) (string, error) {
	if sprite == "" || script == "" {
		return "", fmt.Errorf("Sprite and script required")
	}
	args := append(f.execPrefix(sprite), "--no-port-forward")
	if stdin != "" {
		args = append(args, "--stdin")
	}
	args = append(args, "--", "sh", "-c", script)
	stdout, _, err := f.Run.Run(ctx, f.Bin, args, stdin, f.Extra)
	if err != nil {
		return "", fmt.Errorf("Sprite command failed for %s", sprite)
	}
	return stdout, nil
}

// MachineExec runs one command inside a Fly Machine (app) via
// `fly ssh console -C` and returns its stdout even when the command
// exits non-zero, so callers can surface the precise failure line.
// Used only for read-only diagnostics (the deployment canary).
// MachineRef is one Fly Machine's identity prior to deployment:
// the rollback journal records these so prior images are known
// before any mutation replaces them.
type MachineRef struct {
	ID    string `json:"id"`
	Image string `json:"image"`
}

// MachineInventory lists an app's machines with their current
// image refs (read-only; fly machine list --json).
func (f *FlyClient) MachineInventory(ctx context.Context, app string) ([]MachineRef, error) {
	if app == "" {
		return nil, fmt.Errorf("Fly app required")
	}
	out, _, err := f.Run.Run(ctx, f.Bin, []string{"machine", "list", "--app", app, "--json"}, "", f.Extra)
	if err != nil {
		return nil, fmt.Errorf("machine inventory failed for %s", app)
	}
	var raw []struct {
		ID     string `json:"id"`
		Config struct {
			Image string `json:"image"`
		} `json:"config"`
	}
	if err := json.Unmarshal([]byte(out), &raw); err != nil {
		return nil, fmt.Errorf("machine inventory malformed for %s", app)
	}
	refs := make([]MachineRef, 0, len(raw))
	for _, m := range raw {
		refs = append(refs, MachineRef{ID: m.ID, Image: m.Config.Image})
	}
	return refs, nil
}

func (f *FlyClient) MachineExec(ctx context.Context, app, command string) (string, error) {
	if app == "" || command == "" {
		return "", fmt.Errorf("app and command required")
	}
	args := []string{"ssh", "console", "-a", app, "-C", command}
	stdout, _, err := f.Run.Run(ctx, f.Bin, args, "", f.Extra)
	if err != nil {
		return stdout, fmt.Errorf("machine command failed for %s", app)
	}
	return stdout, nil
}

// SpriteCurlRaw performs an HTTP request from inside a Sprite with explicit
// headers/body. No provider credential is included by callers; gateways attach
// credentials inside the Sprite.
func (f *FlyClient) SpriteCurlRaw(ctx context.Context, sprite, method, endpoint string, headers map[string]string, body string) (string, error) {
	if sprite == "" || endpoint == "" {
		return "", fmt.Errorf("Sprite and endpoint required")
	}
	args := append(f.execPrefix(sprite), "--no-port-forward")
	if body != "" {
		args = append(args, "--stdin")
	}
	args = append(args, "--", "curl", "-sS", "--fail-with-body", "--max-time", "45", "-X", method)
	keys := make([]string, 0, len(headers))
	for k := range headers {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		args = append(args, "-H", k+": "+headers[k])
	}
	if body != "" {
		args = append(args, "--data-binary", "@-")
	}
	args = append(args, endpoint)
	stdout, stderr, err := f.Run.Run(ctx, f.Bin, args, body, f.Extra)
	if err != nil {
		detail := strings.TrimSpace(stdout)
		if detail == "" {
			detail = strings.TrimSpace(stderr)
		}
		if runes := []rune(detail); len(runes) > 300 {
			detail = string(runes[:300])
		}
		if detail != "" {
			return "", fmt.Errorf("Sprite HTTP request failed for %s: %s", sprite, detail)
		}
		return "", fmt.Errorf("Sprite HTTP request failed for %s", sprite)
	}
	return stdout, nil
}

func (f *FlyClient) SpriteCurl(ctx context.Context, sprite, method, endpoint string, headers map[string]string, body string) (string, error) {
	if body != "" && (headers == nil || headers["Content-Type"] == "") {
		h := map[string]string{}
		for k, v := range headers {
			h[k] = v
		}
		h["Content-Type"] = "application/json"
		headers = h
	}
	return f.SpriteCurlRaw(ctx, sprite, method, endpoint, headers, body)
}

// SpriteMultipartUpload uploads a local file into a Sprite and posts it as a
// multipart file upload through a connector gateway. Attributes are metadata
// only (folder/file names), never credentials.
func (f *FlyClient) SpriteMultipartUpload(ctx context.Context, sprite, endpoint, localPath, remotePath, attributes string) (string, error) {
	if sprite == "" || endpoint == "" || localPath == "" || remotePath == "" || attributes == "" {
		return "", fmt.Errorf("Sprite multipart upload requires sprite, endpoint, files and attributes")
	}
	args := append(f.execPrefix(sprite), "--no-port-forward", "--file", localPath+":"+remotePath, "--",
		"curl", "-sS", "--fail-with-body", "--max-time", "60", "-X", "POST",
		"-F", "attributes="+attributes, "-F", "file=@"+remotePath+";type=application/pdf", endpoint)
	stdout, stderr, err := f.Run.Run(ctx, f.Bin, args, "", f.Extra)
	if err != nil {
		if msg := strings.TrimSpace(stderr); msg != "" {
			return "", fmt.Errorf("Sprite multipart upload failed for %s: %s", sprite, msg)
		}
		if msg := strings.TrimSpace(stdout); msg != "" {
			return "", fmt.Errorf("Sprite multipart upload failed for %s: %s", sprite, msg)
		}
		return "", fmt.Errorf("Sprite multipart upload failed for %s", sprite)
	}
	return stdout, nil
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

// BranchInfo fetches one branch record (read-only) into the
// shared NeonBranchInfo identity type.
func (n *NeonClient) BranchInfo(ctx context.Context, projectID, branchID string) (NeonBranchInfo, error) {
	var doc struct {
		Branch struct {
			ID        string `json:"id"`
			Name      string `json:"name"`
			ParentID  string `json:"parent_id"`
			Protected bool   `json:"protected"`
		} `json:"branch"`
	}
	path := fmt.Sprintf("/api/v2/projects/%s/branches/%s", url.PathEscape(projectID), url.PathEscape(branchID))
	if err := n.request(ctx, http.MethodGet, path, nil, &doc); err != nil {
		return NeonBranchInfo{}, err
	}
	if strings.TrimSpace(doc.Branch.ID) == "" {
		return NeonBranchInfo{}, fmt.Errorf("Neon API returned no branch identity")
	}
	return NeonBranchInfo{
		ID: doc.Branch.ID, Name: doc.Branch.Name,
		ParentID: doc.Branch.ParentID, Protected: doc.Branch.Protected,
	}, nil
}

// ProjectRetentionSeconds reads the project's point-in-time
// recovery retention window (history_retention_seconds lives in
// project settings, not on the branch record). Read-only.
func (n *NeonClient) ProjectRetentionSeconds(ctx context.Context, projectID string) (int64, error) {
	var doc struct {
		Project struct {
			HistoryRetentionSeconds *int64 `json:"history_retention_seconds"`
			Settings                *struct {
				HistoryRetentionSeconds *int64 `json:"history_retention_seconds"`
			} `json:"settings"`
		} `json:"project"`
	}
	path := fmt.Sprintf("/api/v2/projects/%s", url.PathEscape(projectID))
	if err := n.request(ctx, http.MethodGet, path, nil, &doc); err != nil {
		return 0, err
	}
	if v := doc.Project.HistoryRetentionSeconds; v != nil {
		return *v, nil
	}
	if s := doc.Project.Settings; s != nil && s.HistoryRetentionSeconds != nil {
		return *s.HistoryRetentionSeconds, nil
	}
	return 0, fmt.Errorf("Neon project settings carry no history_retention_seconds")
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
