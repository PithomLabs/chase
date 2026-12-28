package ownerconfig

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/pithomlabs/chase/internal/keygen"
	"github.com/pithomlabs/chase/internal/safeio"
)

type CommandRunner interface {
	Run(ctx context.Context, name string, args []string, stdin string) (string, error)
}

type ExecRunner struct{}

func (ExecRunner) Run(ctx context.Context, name string, args []string, stdin string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	var out, errb bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errb
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("%s command failed", name)
	}
	return out.String(), nil
}

type ProtectedStore interface {
	Get(ctx context.Context, key string) (string, bool, error)
}

type InitOptions struct {
	Runner         CommandRunner
	ProtectedStore ProtectedStore
	Now            func() time.Time
}

type ProvenanceRecord struct {
	Version   int               `json:"version"`
	Profile   string            `json:"profile"`
	UpdatedAt time.Time         `json:"updated_at"`
	Sources   map[string]string `json:"sources"`
	Blocked   map[string]string `json:"blocked,omitempty"`
}

type InitResult struct {
	Path       string
	Statuses   []Status
	Values     map[string]string
	Provenance ProvenanceRecord
}

func ProvenancePath(dir, profile string) string {
	return filepath.Join(dir, "state", "provenance-"+profile+".json")
}

func SaveProvenance(dir, profile string, p ProvenanceRecord) error {
	if err := safeio.EnsureDir(filepath.Join(dir, "state"), 0o700); err != nil {
		return err
	}
	if p.Sources == nil {
		p.Sources = map[string]string{}
	}
	raw, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	return safeio.WriteFileAtomic(ProvenancePath(dir, profile), raw, 0o600)
}

func LoadProvenance(dir, profile string) (ProvenanceRecord, error) {
	raw, err := safeio.ReadFile(ProvenancePath(dir, profile), 0o600, true)
	if err != nil {
		return ProvenanceRecord{}, fmt.Errorf("configuration provenance unavailable: %w", err)
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	var p ProvenanceRecord
	if err := dec.Decode(&p); err != nil {
		return ProvenanceRecord{}, fmt.Errorf("configuration provenance malformed")
	}
	return p, nil
}

// ValidateProvenance rejects a value whose declared acquisition source was not
// actually satisfied by an authorized adapter (ambient/manual env is never a
// valid provenance source).
func ValidateProvenance(m *Manifest, profile string, values map[string]string, prov ProvenanceRecord) error {
	var errs []string
	for _, k := range m.Keys {
		if !m.AppliesTo(k, profile) {
			continue
		}
		if strings.TrimSpace(values[k.Name]) == "" {
			continue
		}
		src := strings.TrimSpace(prov.Sources[k.Name])
		if src == "" {
			errs = append(errs, k.Name+":missing-acquisition-source")
			continue
		}
		switch k.Acquisition {
		case "generated":
			if src != "generated" && src != "protected_store" {
				errs = append(errs, k.Name+":unexpected-source")
			}
		case "platform_api":
			if src != "platform_api" && src != "generated" && src != "protected_store" {
				errs = append(errs, k.Name+":unexpected-source")
			}
		case "connector", "oauth", "browser_authorization":
			if src != "generated" && src != "protected_store" && src != "platform_api" && src != "connector" && src != "oauth" && src != "browser_authorization" {
				errs = append(errs, k.Name+":unexpected-source")
			}
		}
	}
	if len(errs) > 0 {
		sort.Strings(errs)
		return fmt.Errorf("configuration provenance invalid: %s", strings.Join(errs, ", "))
	}
	return nil
}

func liveGeneratedDefaults() map[string]string {
	return map[string]string{
		"CHASE_DB_MODE":                 "neon",
		"CHASE_TENANT_ID":               "tenant-acme-demo",
		"CHASE_OWNER_NAME":              "Acme Owner",
		"CHASE_HTTP_ADDR":               "0.0.0.0:8080",
		"CHASE_CORE_SIGNING_KID":        "core-v1",
		"CHASE_GMAIL_KEY_VERSION":       "v1",
		"CHASE_GMAIL_SEND_MODE":         "disabled",
		"CHASE_GMAIL_BASE_URL":          "https://gmail.googleapis.com",
		"GOOGLE_ISSUER":                 "https://accounts.google.com",
		"GOOGLE_AUTH_URL":               "https://accounts.google.com/o/oauth2/v2/auth",
		"GOOGLE_TOKEN_URL":              "https://oauth2.googleapis.com/token",
		"GOOGLE_TOKENINFO_URL":          "https://oauth2.googleapis.com/tokeninfo",
		"GOOGLE_REVOKE_URL":             "https://oauth2.googleapis.com/revoke",
		"CHASE_CORE_APP":                "chase-core",
		"CHASE_AGENT_APP":               "chase-agent",
		"CHASE_PROVIDER_WORKER_APP":     "chase-provider-worker",
		"CHASE_NOTIFICATION_WORKER_APP": "chase-notification-worker",
		"CHASE_INFERENCE_WORKER_APP":    "chase-inference-worker",
		"CHASE_PROVIDER_MODE":           "live",
		"CHASE_NOTIFICATION_MODE":       "live",
		"CHASE_INFERENCE_MODE":          "live",
		"NEON_DATABASE_NAME":            "chase",
		"NEON_MIGRATION_ROLE":           "chase_migration_owner",
		"NEON_RUNTIME_ROLE":             "chase_runtime_app",
		"NEON_API_BASE_URL":             "https://console.neon.tech",
		"CHASE_SKIP_STARTUP_MIGRATIONS": "true",
		"PINECONE_INDEX_NAME":           "chase",
		"INFERENCE_MODEL":               "gpt-4o-mini",
	}
}

func firstEmail(output string) string {
	for _, line := range strings.Split(output, "\n") {
		v := strings.TrimSpace(line)
		if strings.Contains(v, "@") && !strings.ContainsAny(v, " \t") {
			return v
		}
	}
	return ""
}

type flySprite struct {
	Name         string `json:"name"`
	Organization string `json:"organization"`
	URL          string `json:"url"`
}

func listFlySprites(ctx context.Context, runner CommandRunner, org string) []flySprite {
	if runner == nil {
		return nil
	}
	raw, err := runner.Run(ctx, "fly", []string{"sprites", "list", "--org", org, "--json"}, "")
	if err != nil {
		return nil
	}
	var doc struct {
		Sprites []flySprite `json:"sprites"`
	}
	if json.Unmarshal([]byte(raw), &doc) != nil {
		return nil
	}
	return doc.Sprites
}

func discoverFly(ctx context.Context, runner CommandRunner, blocked map[string]string, sources map[string]string) map[string]string {
	out := map[string]string{}
	if runner == nil {
		blocked["FLY_AUTH"] = "Fly discovery requires authenticated Fly CLI context or platform authorization"
		return out
	}
	who, err := runner.Run(ctx, "fly", []string{"auth", "whoami"}, "")
	if err != nil {
		blocked["FLY_AUTH"] = "Fly CLI/browser authentication unavailable"
		return out
	}
	if email := firstEmail(who); email != "" {
		out["CHASE_OWNER_EMAIL"] = email
		sources["CHASE_OWNER_EMAIL"] = "platform_api"
	}
	sources["FLY_AUTH"] = "fly_cli_context"
	rawOrgs, err := runner.Run(ctx, "fly", []string{"orgs", "list", "--json"}, "")
	if err != nil {
		blocked["FLY_ORG"] = "Fly org discovery unavailable through authenticated context"
		return out
	}
	orgs := map[string]string{}
	if err := json.Unmarshal([]byte(rawOrgs), &orgs); err != nil || len(orgs) == 0 {
		blocked["FLY_ORG"] = "Fly org discovery returned malformed or empty data"
		return out
	}
	chosen := ""
	if len(orgs) == 1 {
		for slug := range orgs {
			chosen = slug
		}
	} else {
		// Prefer the organization holding an existing CHASE/Sprites probe with connectors.
		slugs := make([]string, 0, len(orgs))
		for slug := range orgs {
			slugs = append(slugs, slug)
		}
		sort.Strings(slugs)
		for _, slug := range slugs {
			for _, sp := range listFlySprites(ctx, runner, slug) {
				if strings.EqualFold(sp.Name, "chase") || strings.HasPrefix(strings.ToLower(sp.Name), "chase-") {
					chosen = slug
					break
				}
			}
			if chosen != "" {
				break
			}
		}
		if chosen == "" {
			// Reuse an organization that already owns a CHASE Fly app.
			if rawApps, aerr := runner.Run(ctx, "fly", []string{"apps", "list", "--json"}, ""); aerr == nil {
				var apps []struct {
					Name         string
					Organization struct{ Name string }
				}
				if json.Unmarshal([]byte(rawApps), &apps) == nil {
					wanted := map[string]bool{"chase-core": true, "chase-agent": true, "chase-provider-worker": true, "chase-notification-worker": true, "chase-inference-worker": true}
					for _, a := range apps {
						if !wanted[a.Name] {
							continue
						}
						for slug, display := range orgs {
							if display == a.Organization.Name || slug == a.Organization.Name {
								chosen = slug
								break
							}
						}
						if chosen != "" {
							break
						}
					}
				}
			}
		}
		if chosen == "" {
			// Exactly one organization with existing sprites (connector grants are org-scoped).
			var withSprites []string
			for _, slug := range slugs {
				if len(listFlySprites(ctx, runner, slug)) > 0 {
					withSprites = append(withSprites, slug)
				}
			}
			if len(withSprites) == 1 {
				chosen = withSprites[0]
			}
		}
	}
	if chosen == "" {
		blocked["FLY_ORG"] = "multiple Fly organizations; authorize an exact org selection or existing CHASE app/sprite association"
		return out
	}
	out["FLY_ORG"] = chosen
	sources["FLY_ORG"] = "platform_api"
	return out
}

func discoverConnectors(ctx context.Context, runner CommandRunner, org string, values map[string]string, blocked, sources map[string]string) {
	if runner == nil || org == "" {
		blocked["SPRITE_CONNECTORS"] = "Fly org/sprite context unavailable for connector discovery"
		return
	}
	sprites := listFlySprites(ctx, runner, org)
	if len(sprites) == 0 {
		blocked["SPRITE_CONNECTORS"] = "no existing Sprite available to inspect organization connector grants"
		return
	}
	probe := ""
	for _, sp := range sprites {
		if strings.EqualFold(sp.Name, "chase") || strings.HasPrefix(strings.ToLower(sp.Name), "chase-") {
			probe = sp.Name
			break
		}
	}
	if probe == "" {
		probe = sprites[0].Name
	}
	raw, err := runner.Run(ctx, "fly", []string{"sprites", "connectors", "list", "-s", probe, "--org", org, "--json"}, "")
	if err != nil {
		blocked["SPRITE_CONNECTORS"] = "organization connector grants unavailable through authenticated Fly context"
		return
	}
	var doc struct {
		Connections []struct {
			Provider       string `json:"provider"`
			GatewayBaseURL string `json:"gateway_base_url"`
		} `json:"connections"`
	}
	if err := json.Unmarshal([]byte(raw), &doc); err != nil {
		blocked["SPRITE_CONNECTORS"] = "organization connector grant response malformed"
		return
	}
	gateways := map[string]string{}
	for _, c := range doc.Connections {
		g := strings.TrimRight(strings.TrimSpace(c.GatewayBaseURL), "/")
		if c.Provider == "" || !strings.HasPrefix(g, "http://sprite.internal/v1/gateway/") {
			continue
		}
		gateways[strings.ToLower(c.Provider)] = g
	}
	set := func(key, value string) {
		if strings.TrimSpace(values[key]) == "" {
			values[key] = value
		}
		if strings.TrimSpace(values[key]) == value {
			sources[key] = "connector"
			delete(blocked, key)
		}
	}
	if g, ok := gateways["box"]; ok {
		set("BOX_API_BASE_URL", g+"/2.0")
		set("BOX_UPLOAD_URL", g+"/upload/files/content")
	} else {
		blocked["BOX_CONNECTOR"] = "no connected Box Fly connector grant accessible to CHASE sprites"
	}
	if g, ok := gateways["pinecone"]; ok {
		index := strings.TrimSpace(values["PINECONE_INDEX_NAME"])
		if index == "" {
			index = "chase"
		}
		set("PINECONE_INDEX_HOST", g+"/indexes/"+index)
	} else {
		blocked["PINECONE_CONNECTOR"] = "no connected Pinecone Fly connector grant accessible to CHASE sprites"
	}
	if g, ok := gateways["stripe"]; ok {
		set("STRIPE_API_BASE_URL", g)
	} else {
		blocked["STRIPE_CONNECTOR"] = "no connected Stripe Fly connector grant accessible to CHASE sprites"
	}
	if g, ok := gateways["resend"]; ok {
		set("RESEND_API_BASE_URL", g)
		if strings.TrimSpace(values["RESEND_FROM"]) == "" {
			set("RESEND_FROM", "CHASE <onboarding@resend.dev>")
		}
	} else {
		blocked["RESEND_CONNECTOR"] = "no connected Resend Fly connector grant accessible to CHASE sprites"
	}
	if g, ok := gateways["openai"]; ok {
		set("INFERENCE_BASE_URL", g+"/v1")
	} else {
		blocked["INFERENCE_CONNECTOR"] = "no connected OpenAI-compatible Fly connector grant; authorize a model connector in the Fly dashboard"
	}
}

func discoverNeon(ctx context.Context, runner CommandRunner, blocked map[string]string, sources map[string]string) map[string]string {
	out := map[string]string{}
	if runner == nil {
		blocked["NEON_AUTH"] = "Neon discovery requires authenticated Neon CLI/management access"
		return out
	}
	if rawMe, err := runner.Run(ctx, "neon", []string{"me", "--output", "json"}, ""); err == nil {
		var me struct {
			Email string `json:"email"`
		}
		if json.Unmarshal([]byte(rawMe), &me) == nil && strings.Contains(me.Email, "@") {
			out["CHASE_OWNER_EMAIL"] = me.Email
			sources["CHASE_OWNER_EMAIL"] = "platform_api"
		}
	} else {
		blocked["NEON_AUTH"] = "Neon CLI/management authentication unavailable"
		return out
	}
	raw, err := runner.Run(ctx, "neon", []string{"projects", "list", "--output", "json"}, "")
	if err != nil {
		blocked["NEON_AUTH"] = "Neon CLI/management authentication unavailable"
		return out
	}
	var doc struct {
		Projects []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"projects"`
	}
	if err := json.Unmarshal([]byte(raw), &doc); err != nil || len(doc.Projects) == 0 {
		blocked["NEON_PROJECT_ID"] = "Neon project discovery returned no project"
		return out
	}
	chosen := ""
	chosenName := ""
	for _, p := range doc.Projects {
		if strings.EqualFold(p.Name, "chase") {
			chosen = p.ID
			chosenName = p.Name
			break
		}
	}
	if chosen == "" {
		// Reuse a project explicitly named "test" when present; never select
		// unrelated Miniapp Studio projects automatically.
		for _, p := range doc.Projects {
			if strings.EqualFold(p.Name, "test") {
				chosen = p.ID
				chosenName = p.Name
				break
			}
		}
	}
	if chosen == "" && len(doc.Projects) == 1 {
		chosen = doc.Projects[0].ID
		chosenName = doc.Projects[0].Name
	}
	if chosen == "" {
		blocked["NEON_PROJECT_ID"] = "multiple Neon projects; authorize an exact existing CHASE project target"
		return out
	}
	rawProj, err := runner.Run(ctx, "neon", []string{"projects", "get", chosen, "--output", "json"}, "")
	if err != nil {
		blocked["NEON_PROJECT_ID"] = "Neon project detail discovery unavailable"
		return out
	}
	var proj struct {
		ID         string `json:"id"`
		Name       string `json:"name"`
		PGVersion  int    `json:"pg_version"`
		ProxyHost  string `json:"proxy_host"`
		PlatformID string `json:"platform_id"`
		RegionID   string `json:"region_id"`
	}
	if err := json.Unmarshal([]byte(rawProj), &proj); err != nil || proj.ID == "" {
		blocked["NEON_PROJECT_ID"] = "Neon project detail malformed"
		return out
	}
	if proj.PGVersion != 18 {
		blocked["NEON_PROJECT_ID"] = fmt.Sprintf("Neon project %s is PostgreSQL %d; PG18 required", proj.Name, proj.PGVersion)
		return out
	}
	out["NEON_PROJECT_ID"] = chosen
	out["NEON_PROJECT_NAME"] = firstNonEmptyString(proj.Name, chosenName)
	sources["NEON_PROJECT_ID"] = "platform_api"
	sources["NEON_PROJECT_NAME"] = "platform_api"
	rawB, err := runner.Run(ctx, "neon", []string{"branches", "list", "--project-id", chosen, "--output", "json"}, "")
	if err != nil {
		blocked["NEON_BRANCH_ID"] = "Neon branch discovery unavailable"
		return out
	}
	var branches []struct {
		ID        string `json:"id"`
		Name      string `json:"name"`
		Primary   bool   `json:"primary"`
		Protected bool   `json:"protected"`
		ParentID  string `json:"parent_id"`
		PGVersion int    `json:"pg_version"`
	}
	if err := json.Unmarshal([]byte(rawB), &branches); err != nil || len(branches) == 0 {
		blocked["NEON_BRANCH_ID"] = "Neon branch discovery returned no branch"
		return out
	}
	var branch *struct {
		ID        string `json:"id"`
		Name      string `json:"name"`
		Primary   bool   `json:"primary"`
		Protected bool   `json:"protected"`
		ParentID  string `json:"parent_id"`
		PGVersion int    `json:"pg_version"`
	}
	var primary *struct {
		ID        string `json:"id"`
		Name      string `json:"name"`
		Primary   bool   `json:"primary"`
		Protected bool   `json:"protected"`
		ParentID  string `json:"parent_id"`
		PGVersion int    `json:"pg_version"`
	}
	for i := range branches {
		b := branches[i]
		if strings.EqualFold(b.Name, "chase") {
			branch = &b
		}
		if b.Primary || strings.EqualFold(b.Name, "main") {
			primary = &b
		}
	}
	if primary == nil && len(branches) > 0 {
		b := branches[0]
		primary = &b
	}
	if branch == nil {
		// A dedicated chase branch will be created from the primary branch
		// during the authorized provision operation.
		out["NEON_BRANCH_NAME"] = "chase"
		out["NEON_BRANCH_PROTECTED"] = "false"
		sources["NEON_BRANCH_NAME"] = "platform_api"
		sources["NEON_BRANCH_PROTECTED"] = "platform_api"
		if primary != nil && primary.ID != "" {
			out["NEON_PARENT_BRANCH"] = primary.ID
			sources["NEON_PARENT_BRANCH"] = "platform_api"
		}
		return out
	}
	if branch.PGVersion != 0 && branch.PGVersion != 18 {
		blocked["NEON_BRANCH_ID"] = "Neon branch is not PostgreSQL 18"
		return out
	}
	out["NEON_BRANCH_ID"] = branch.ID
	out["NEON_BRANCH_NAME"] = branch.Name
	out["NEON_BRANCH_PROTECTED"] = "false"
	if branch.Protected {
		out["NEON_BRANCH_PROTECTED"] = "true"
	}
	if branch.ParentID != "" {
		out["NEON_PARENT_BRANCH"] = branch.ParentID
	}
	sources["NEON_BRANCH_ID"] = "platform_api"
	sources["NEON_BRANCH_NAME"] = "platform_api"
	sources["NEON_BRANCH_PROTECTED"] = "platform_api"
	if branch.ParentID != "" {
		sources["NEON_PARENT_BRANCH"] = "platform_api"
	}
	// Discover the exact bound endpoint host without ever retaining/printing the DSN.
	if rawDSN, derr := runner.Run(ctx, "neon", []string{"connection-string", branch.ID, "--project-id", chosen, "--ssl", "verify-full"}, ""); derr == nil {
		for _, line := range strings.Split(rawDSN, "\n") {
			line = strings.TrimSpace(line)
			if !strings.HasPrefix(line, "postgres://") && !strings.HasPrefix(line, "postgresql://") {
				continue
			}
			parsed, perr := url.Parse(line)
			if perr == nil && parsed.Hostname() != "" {
				out["NEON_ENDPOINT_HOSTS"] = strings.ToLower(parsed.Hostname())
				sources["NEON_ENDPOINT_HOSTS"] = "platform_api"
			}
			break
		}
	} else if proj.ProxyHost != "" {
		out["NEON_ENDPOINT_HOSTS"] = strings.ToLower(proj.ProxyHost)
		sources["NEON_ENDPOINT_HOSTS"] = "platform_api"
	}
	if out["NEON_ENDPOINT_HOSTS"] == "" && proj.ProxyHost != "" {
		out["NEON_ENDPOINT_HOSTS"] = strings.ToLower(proj.ProxyHost)
		sources["NEON_ENDPOINT_HOSTS"] = "platform_api"
	}
	if out["NEON_ENDPOINT_HOSTS"] == "" {
		blocked["NEON_ENDPOINT_HOSTS"] = "Neon endpoint host discovery unavailable"
	}
	return out
}

func firstNonEmptyString(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func generatedSourceKeys(m *Manifest, profile string) []string {
	var out []string
	for _, k := range m.Keys {
		if m.AppliesTo(k, profile) && k.Acquisition == "generated" {
			out = append(out, k.Name)
		}
	}
	return out
}

// Initialize creates/updates agent-managed protected config files using only
// generated defaults, authorized platform/connector/OAuth acquisition, and
// approved protected credential stores. It never copies arbitrary ambient
// environment variables and never asks the Owner to edit or populate files.
func Initialize(ctx context.Context, m *Manifest, dir, profile string, opts InitOptions) (InitResult, error) {
	if profile != "local" && profile != "live" {
		return InitResult{}, fmt.Errorf("unknown profile %q", profile)
	}
	if opts.Now == nil {
		opts.Now = func() time.Time { return time.Now().UTC() }
	}
	if err := safeio.EnsureDir(dir, 0o700); err != nil {
		return InitResult{}, err
	}
	if err := safeio.EnsureDir(filepath.Join(dir, "keys"), 0o700); err != nil {
		return InitResult{}, err
	}
	if err := safeio.EnsureDir(filepath.Join(dir, "state"), 0o700); err != nil {
		return InitResult{}, err
	}
	path := filepath.Join(dir, profile+".env")
	values := map[string]string{}
	if _, err := os.Lstat(path); err == nil {
		existing, lerr := LoadEnvFile(path)
		if lerr != nil {
			return InitResult{}, lerr
		}
		for k, v := range existing {
			values[k] = v
		}
	}
	provenance := ProvenanceRecord{Version: 1, Profile: profile, UpdatedAt: opts.Now().UTC(), Sources: map[string]string{}, Blocked: map[string]string{}}
	if old, err := LoadProvenance(dir, profile); err == nil {
		for k, v := range old.Sources {
			provenance.Sources[k] = v
		}
		for k, v := range old.Blocked {
			provenance.Blocked[k] = v
		}
	}
	defaults := LocalDefaults(profile)
	if profile == "live" {
		for k, v := range liveGeneratedDefaults() {
			defaults[k] = v
		}
	}
	for k, v := range defaults {
		if strings.TrimSpace(values[k]) == "" {
			values[k] = v
		}
	}
	// Ensure source is recorded for existing generated values only when we
	// generated them (or key files generated later).
	for k, v := range values {
		if strings.TrimSpace(v) != "" && provenance.Sources[k] == "" && defaults[k] == v {
			provenance.Sources[k] = "generated"
		}
	}
	kid := strings.TrimSpace(values["CHASE_CORE_SIGNING_KID"])
	if kid == "" {
		kid = "core-v1"
	}
	if err := keygen.EnsureKeyFiles(filepath.Join(dir, "keys"), kid); err != nil {
		return InitResult{}, err
	}
	for _, k := range []string{"CHASE_CORE_SIGNING_KEY", "CHASE_CORE_SIGNING_KID", "CHASE_CORE_PUBLIC_KEYS", "CHASE_AGENT_PUBLIC_KEY", "CHASE_AGENT_PRIVATE_KEY"} {
		provenance.Sources[k] = "generated"
	}
	// Generated Gmail vault key.
	if strings.TrimSpace(values["CHASE_GMAIL_KEY"]) == "" {
		key, err := generateGmailKey()
		if err != nil {
			return InitResult{}, err
		}
		values["CHASE_GMAIL_KEY"] = key
		provenance.Sources["CHASE_GMAIL_KEY"] = "generated"
	} else if provenance.Sources["CHASE_GMAIL_KEY"] == "" {
		provenance.Sources["CHASE_GMAIL_KEY"] = "generated"
	}
	for k, v := range defaults {
		if values[k] == v && provenance.Sources[k] == "" {
			provenance.Sources[k] = "generated"
		}
	}
	if profile == "live" {
		flyVals := discoverFly(ctx, opts.Runner, provenance.Blocked, provenance.Sources)
		flyEmail := strings.TrimSpace(flyVals["CHASE_OWNER_EMAIL"])
		delete(flyVals, "CHASE_OWNER_EMAIL")
		neonVals := discoverNeon(ctx, opts.Runner, provenance.Blocked, provenance.Sources)
		neonEmail := strings.TrimSpace(neonVals["CHASE_OWNER_EMAIL"])
		delete(neonVals, "CHASE_OWNER_EMAIL")
		// Owner identity is accepted only when the authenticated platform
		// identities agree; never from ambient environment variables.
		ownerEmail := ""
		if flyEmail != "" && neonEmail != "" && strings.EqualFold(flyEmail, neonEmail) {
			ownerEmail = flyEmail
		} else if flyEmail != "" && neonEmail == "" {
			ownerEmail = flyEmail
		} else if neonEmail != "" && flyEmail == "" {
			ownerEmail = neonEmail
		} else if flyEmail != "" && neonEmail != "" && !strings.EqualFold(flyEmail, neonEmail) {
			provenance.Blocked["CHASE_OWNER_EMAIL"] = "authenticated Fly and Neon account emails differ; explicit Owner identity decision required"
		}
		if ownerEmail != "" && strings.TrimSpace(values["CHASE_OWNER_EMAIL"]) == "" {
			values["CHASE_OWNER_EMAIL"] = ownerEmail
			provenance.Sources["CHASE_OWNER_EMAIL"] = "platform_api"
			delete(provenance.Blocked, "CHASE_OWNER_EMAIL")
		}
		for _, discovered := range []map[string]string{flyVals, neonVals} {
			for k, v := range discovered {
				if strings.TrimSpace(v) == "" {
					continue
				}
				if strings.TrimSpace(values[k]) == "" {
					values[k] = v
				}
				if values[k] == v {
					if provenance.Sources[k] == "" {
						provenance.Sources[k] = "platform_api"
					}
					delete(provenance.Blocked, k)
				}
			}
		}
		org := strings.TrimSpace(values["FLY_ORG"])
		if org == "" {
			org = flyVals["FLY_ORG"]
		}
		discoverConnectors(ctx, opts.Runner, org, values, provenance.Blocked, provenance.Sources)
		// Derive the Fly Core URL and OAuth redirect URIs from the approved app
		// name; the public Fly hostname is deterministic for the app.
		if coreApp := strings.TrimSpace(values["CHASE_CORE_APP"]); coreApp != "" && strings.TrimSpace(values["CHASE_CORE_URL"]) == "" {
			values["CHASE_CORE_URL"] = "https://" + coreApp + ".fly.dev"
			provenance.Sources["CHASE_CORE_URL"] = "platform_api"
			delete(provenance.Blocked, "CHASE_CORE_URL")
		}
		if coreURL := strings.TrimSpace(values["CHASE_CORE_URL"]); coreURL != "" {
			if strings.TrimSpace(values["CHASE_OIDC_REDIRECT_URL"]) == "" {
				values["CHASE_OIDC_REDIRECT_URL"] = strings.TrimRight(coreURL, "/") + "/auth/google/callback"
				provenance.Sources["CHASE_OIDC_REDIRECT_URL"] = "platform_api"
				delete(provenance.Blocked, "CHASE_OIDC_REDIRECT_URL")
			}
			if strings.TrimSpace(values["CHASE_GMAIL_REDIRECT_URL"]) == "" {
				values["CHASE_GMAIL_REDIRECT_URL"] = strings.TrimRight(coreURL, "/") + "/gmail/callback"
				provenance.Sources["CHASE_GMAIL_REDIRECT_URL"] = "platform_api"
				delete(provenance.Blocked, "CHASE_GMAIL_REDIRECT_URL")
			}
		}
	}
	for _, k := range m.Keys {
		if !m.AppliesTo(k, profile) || externalKeyNames[k.Name] {
			continue
		}
		if strings.TrimSpace(values[k.Name]) != "" {
			if provenance.Sources[k.Name] == "" {
				// Existing value without a verified provenance is not accepted.
				delete(values, k.Name)
				provenance.Blocked[k.Name] = "value lacked authorized acquisition provenance"
			}
			continue
		}
		if k.Acquisition == "generated" {
			continue
		}
		if opts.ProtectedStore != nil {
			if v, ok, err := opts.ProtectedStore.Get(ctx, k.Name); err == nil && ok && strings.TrimSpace(v) != "" {
				values[k.Name] = v
				if k.Acquisition == "platform_api" {
					provenance.Sources[k.Name] = "platform_api"
				} else {
					provenance.Sources[k.Name] = "protected_store"
				}
				delete(provenance.Blocked, k.Name)
				continue
			}
		}
		reason := "authorized " + k.Acquisition + " acquisition unavailable through existing connectors/platform/OAuth/protected store"
		if k.Acquisition == "browser_authorization" || k.Acquisition == "oauth" {
			reason = "requires Owner browser authorization/OAuth flow; no credential copy permitted"
		}
		provenance.Blocked[k.Name] = reason
	}
	if err := WriteEnvFile(path, values); err != nil {
		return InitResult{}, err
	}
	if err := SaveProvenance(dir, profile, provenance); err != nil {
		return InitResult{}, err
	}
	effective, err := LoadEffectiveValues(dir, profile)
	if err != nil {
		return InitResult{}, err
	}
	statuses, _ := Validate(m, profile, effective, nil)
	return InitResult{Path: path, Statuses: statuses, Values: effective, Provenance: provenance}, nil
}

// RecordAcquisition atomically records new values and their verified
// acquisition source in the protected external config and provenance state.
func RecordAcquisition(dir, profile string, updates, sources map[string]string) error {
	path := filepath.Join(dir, profile+".env")
	values, err := LoadEnvFile(path)
	if err != nil {
		return err
	}
	prov, err := LoadProvenance(dir, profile)
	if err != nil {
		return err
	}
	for k, v := range updates {
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		values[k] = v
		if src := strings.TrimSpace(sources[k]); src != "" {
			prov.Sources[k] = src
		}
		delete(prov.Blocked, k)
	}
	prov.UpdatedAt = time.Now().UTC()
	if err := WriteEnvFile(path, values); err != nil {
		return err
	}
	return SaveProvenance(dir, profile, prov)
}

// AdoptProtectedValues records explicit Owner-provided values already present in
// the protected profile env file as protected_store provenance after validating
// their manifest format. Values are never printed or returned.
func AdoptProtectedValues(m *Manifest, dir, profile string, keys []string) ([]string, error) {
	if profile != "local" && profile != "live" {
		return nil, fmt.Errorf("unknown profile %q", profile)
	}
	if len(keys) == 0 {
		return nil, fmt.Errorf("at least one key name required")
	}
	values, err := LoadEnvFile(filepath.Join(dir, profile+".env"))
	if err != nil {
		return nil, err
	}
	prov, err := LoadProvenance(dir, profile)
	if err != nil {
		return nil, err
	}
	if prov.Sources == nil {
		prov.Sources = map[string]string{}
	}
	byName := map[string]KeySpec{}
	for _, k := range m.Keys {
		if m.AppliesTo(k, profile) {
			byName[k.Name] = k
		}
	}
	seen := map[string]bool{}
	var adopted []string
	for _, raw := range keys {
		name := strings.TrimSpace(raw)
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		spec, ok := byName[name]
		if !ok {
			return nil, fmt.Errorf("unknown or non-applicable key %s", name)
		}
		v := strings.TrimSpace(values[name])
		if v == "" {
			return nil, fmt.Errorf("key %s is missing in protected configuration", name)
		}
		if err := validFormat(spec, v, profile); err != nil {
			return nil, fmt.Errorf("key %s invalid: %v", name, err)
		}
		prov.Sources[name] = "protected_store"
		delete(prov.Blocked, name)
		adopted = append(adopted, name)
	}
	if len(adopted) == 0 {
		return nil, fmt.Errorf("no keys to adopt")
	}
	prov.UpdatedAt = time.Now().UTC()
	if err := SaveProvenance(dir, profile, prov); err != nil {
		return nil, err
	}
	sort.Strings(adopted)
	return adopted, nil
}
