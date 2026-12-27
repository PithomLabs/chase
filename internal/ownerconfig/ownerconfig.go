// Package ownerconfig implements the versioned CHASE external configuration
// manifest, safe dotenv parsing, validation, service rendering, and
// agent-managed initialization. It never logs or prints secret values.
package ownerconfig

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/mail"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/pithomlabs/chase/internal/keygen"
	"github.com/pithomlabs/chase/internal/security"
)

type KeySpec struct {
	Name         string   `json:"name"`
	Profiles     []string `json:"profiles"`
	RequiredFor  []string `json:"required_for"`
	Secret       bool     `json:"secret"`
	Format       string   `json:"format"`
	Enum         []string `json:"enum,omitempty"`
	Destinations []string `json:"destinations"`
	Acquisition  string   `json:"acquisition"`
}

type Manifest struct {
	Version int       `json:"version"`
	Keys    []KeySpec `json:"keys"`
}

type Status struct {
	Name         string
	State        string // CONFIGURED | MISSING | INVALID
	Required     bool
	Secret       bool
	Destinations []string
	Acquisition  string
	Detail       string // key-name/reason only; never values
}

var allowedDestinations = map[string]bool{
	"core": true, "agent": true, "provider-worker": true,
	"notification-worker": true, "inference-worker": true, "taskfile": true,
}

var allowedFormats = map[string]bool{
	"nonempty": true, "url": true, "postgres_url": true, "email": true,
	"email_list": true, "identifier": true, "enum": true,
	"ed25519_private": true, "ed25519_public": true,
	"core_public_keys": true, "gmail_key": true,
}

var externalKeyNames = map[string]bool{
	"CHASE_CORE_SIGNING_KEY":  true,
	"CHASE_AGENT_PRIVATE_KEY": true,
}

var keyFileNames = []string{"core.env", "agent.env", "workers.env"}

func LoadManifest(path string) (*Manifest, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read manifest: %w", err)
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	var m Manifest
	if err := dec.Decode(&m); err != nil {
		return nil, fmt.Errorf("parse manifest: %w", err)
	}
	if m.Version < 1 {
		return nil, fmt.Errorf("manifest version required")
	}
	seen := map[string]bool{}
	for _, k := range m.Keys {
		if strings.TrimSpace(k.Name) == "" {
			return nil, fmt.Errorf("manifest key name required")
		}
		if seen[k.Name] {
			return nil, fmt.Errorf("duplicate manifest key %s", k.Name)
		}
		seen[k.Name] = true
		if len(k.Destinations) == 0 {
			return nil, fmt.Errorf("manifest key %s has no destination", k.Name)
		}
		for _, d := range k.Destinations {
			if !allowedDestinations[d] {
				return nil, fmt.Errorf("manifest key %s has invalid destination %q", k.Name, d)
			}
		}
		if !allowedFormats[k.Format] {
			return nil, fmt.Errorf("manifest key %s has invalid format %q", k.Name, k.Format)
		}
		if len(k.Profiles) == 0 {
			return nil, fmt.Errorf("manifest key %s has no profiles", k.Name)
		}
		for _, p := range k.Profiles {
			if p != "local" && p != "live" {
				return nil, fmt.Errorf("manifest key %s has invalid profile %q", k.Name, p)
			}
		}
		if k.Format == "enum" && len(k.Enum) == 0 {
			return nil, fmt.Errorf("manifest enum key %s has no values", k.Name)
		}
		if k.Acquisition == "" {
			return nil, fmt.Errorf("manifest key %s has no acquisition", k.Name)
		}
	}
	return &m, nil
}

func (m *Manifest) AppliesTo(k KeySpec, profile string) bool {
	for _, p := range k.Profiles {
		if p == profile {
			return true
		}
	}
	return false
}

func (k KeySpec) IsRequiredFor(profile string) bool {
	for _, p := range k.RequiredFor {
		if p == profile {
			return true
		}
	}
	return false
}

func (k KeySpec) AllowsDestination(dest string) bool {
	for _, d := range k.Destinations {
		if d == dest {
			return true
		}
	}
	return false
}

// ParseDotenv parses flat KEY=VALUE lines without shell evaluation. It rejects
// duplicate keys and malformed names; it never executes or sources input.
func ParseDotenv(raw string) (map[string]string, error) {
	out := map[string]string{}
	lines := strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")
	nameRe := regexp.MustCompile(`^[A-Z][A-Z0-9_]*$`)
	for i, line := range lines {
		lineNo := i + 1
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if strings.HasPrefix(trimmed, "export ") {
			trimmed = strings.TrimSpace(strings.TrimPrefix(trimmed, "export "))
		}
		idx := strings.Index(trimmed, "=")
		if idx <= 0 {
			return nil, fmt.Errorf("malformed config line %d", lineNo)
		}
		key := strings.TrimSpace(trimmed[:idx])
		if !nameRe.MatchString(key) {
			return nil, fmt.Errorf("invalid config key name on line %d", lineNo)
		}
		if _, exists := out[key]; exists {
			return nil, fmt.Errorf("duplicate config key %s", key)
		}
		val := strings.TrimSpace(trimmed[idx+1:])
		if strings.HasPrefix(val, "\"") {
			end := -1
			escaped := false
			for j := 1; j < len(val); j++ {
				if escaped {
					escaped = false
					continue
				}
				if val[j] == '\\' {
					escaped = true
					continue
				}
				if val[j] == '"' {
					end = j
					break
				}
			}
			if end < 0 {
				return nil, fmt.Errorf("malformed double-quoted value for %s", key)
			}
			unq, err := strconv.Unquote(val[:end+1])
			if err != nil {
				return nil, fmt.Errorf("malformed double-quoted value for %s", key)
			}
			rest := strings.TrimSpace(val[end+1:])
			if rest != "" && !strings.HasPrefix(rest, "#") {
				return nil, fmt.Errorf("trailing content after quoted value for %s", key)
			}
			val = unq
		} else if strings.HasPrefix(val, "'") {
			end := strings.Index(val[1:], "'")
			if end < 0 {
				return nil, fmt.Errorf("malformed single-quoted value for %s", key)
			}
			rest := strings.TrimSpace(val[1+end+1:])
			if rest != "" && !strings.HasPrefix(rest, "#") {
				return nil, fmt.Errorf("trailing content after quoted value for %s", key)
			}
			val = val[1 : 1+end]
		} else {
			// unquoted inline comment starts after whitespace
			for j := 0; j < len(val); j++ {
				if val[j] == '#' && (j == 0 || val[j-1] == ' ' || val[j-1] == '\t') {
					val = strings.TrimSpace(val[:j])
					break
				}
			}
		}
		out[key] = val
	}
	return out, nil
}

func LoadEnvFile(path string) (map[string]string, error) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("config file unavailable: %s", filepath.Base(path))
	}
	if st.Mode().Perm()&0o077 != 0 {
		return nil, fmt.Errorf("config file permissions must be 0600 (found %o)", st.Mode().Perm())
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config file: %w", err)
	}
	return ParseDotenv(string(raw))
}

func LoadEffectiveValues(dir, profile string) (map[string]string, error) {
	values, err := LoadEnvFile(filepath.Join(dir, profile+".env"))
	if err != nil {
		return nil, err
	}
	// Generated Ed25519 identities live in separate 0600 files and are merged
	// only for validation/rendering; they are not required in the general env.
	for _, name := range keyFileNames {
		path := filepath.Join(dir, "keys", name)
		st, err := os.Stat(path)
		if err != nil {
			continue
		}
		if st.Mode().Perm()&0o077 != 0 {
			return nil, fmt.Errorf("key file permissions must be 0600 for %s", name)
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		kv, err := ParseDotenv(string(raw))
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", name, err)
		}
		for k, v := range kv {
			if strings.TrimSpace(values[k]) == "" {
				values[k] = v
			}
		}
	}
	return values, nil
}

func validFormat(k KeySpec, value, profile string) error {
	v := strings.TrimSpace(value)
	if v == "" {
		return errors.New("missing")
	}
	switch k.Format {
	case "nonempty":
		return nil
	case "url":
		u, err := url.Parse(v)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return errors.New("invalid URL")
		}
		if profile == "live" && u.Scheme != "https" {
			return errors.New("live URL must use https")
		}
		return nil
	case "postgres_url":
		if !strings.HasPrefix(v, "postgres://") && !strings.HasPrefix(v, "postgresql://") {
			return errors.New("invalid PostgreSQL URL")
		}
		u, err := url.Parse(v)
		if err != nil || u.Host == "" {
			return errors.New("invalid PostgreSQL URL")
		}
		if profile == "live" && !strings.Contains(v, "sslmode=verify-full") {
			return errors.New("live PostgreSQL URL requires sslmode=verify-full")
		}
		return nil
	case "email":
		addr, err := mail.ParseAddress(v)
		if err != nil || addr.Address != v {
			return errors.New("invalid email")
		}
		return nil
	case "email_list":
		for _, part := range strings.Split(v, ",") {
			e := strings.TrimSpace(part)
			addr, err := mail.ParseAddress(e)
			if err != nil || addr.Address != e {
				return errors.New("invalid email list")
			}
		}
		return nil
	case "identifier":
		ok, _ := regexp.MatchString(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`, v)
		if !ok {
			return errors.New("invalid identifier")
		}
		return nil
	case "enum":
		for _, allowed := range k.Enum {
			if v == allowed {
				return nil
			}
		}
		return errors.New("value not in allowed enum")
	case "ed25519_private":
		if _, err := security.ParseEd25519PrivateKey(v); err != nil {
			return errors.New("invalid Ed25519 private key")
		}
		return nil
	case "ed25519_public":
		if _, err := security.ParseEd25519PublicKey(v); err != nil {
			return errors.New("invalid Ed25519 public key")
		}
		return nil
	case "core_public_keys":
		if _, err := security.ParseCorePublicKeys(v); err != nil {
			return errors.New("invalid Core public key map")
		}
		return nil
	case "gmail_key":
		if _, err := security.ParseKey(v); err != nil {
			return errors.New("invalid Gmail vault key")
		}
		return nil
	default:
		return errors.New("unsupported format")
	}
}

// Validate validates effective values against manifest/profile and inherited
// process environment. Returned errors/statuses contain names only.
func Validate(m *Manifest, profile string, values, inherited map[string]string) ([]Status, error) {
	if profile != "local" && profile != "live" {
		return nil, fmt.Errorf("unknown profile %q", profile)
	}
	manifestNames := map[string]bool{}
	var statuses []Status
	var errs []string
	for _, k := range m.Keys {
		if !m.AppliesTo(k, profile) {
			continue
		}
		manifestNames[k.Name] = true
		required := k.IsRequiredFor(profile)
		st := Status{Name: k.Name, Required: required, Secret: k.Secret,
			Destinations: append([]string(nil), k.Destinations...), Acquisition: k.Acquisition}
		value, present := values[k.Name]
		if inherited != nil {
			if iv := strings.TrimSpace(inherited[k.Name]); iv != "" && strings.TrimSpace(value) != "" && iv != strings.TrimSpace(value) {
				st.State = "INVALID"
				st.Detail = "conflicts with inherited environment"
				statuses = append(statuses, st)
				errs = append(errs, k.Name)
				continue
			}
		}
		if !present || strings.TrimSpace(value) == "" {
			if required {
				st.State = "MISSING"
				errs = append(errs, k.Name)
			} else {
				st.State = "MISSING"
			}
			statuses = append(statuses, st)
			continue
		}
		// Empty optional files use a zero value; skip external key env requirement.
		if err := validFormat(k, value, profile); err != nil {
			st.State = "INVALID"
			st.Detail = err.Error()
			errs = append(errs, k.Name)
		} else {
			st.State = "CONFIGURED"
		}
		statuses = append(statuses, st)
	}
	var unknown []string
	for name := range values {
		if !manifestNames[name] {
			unknown = append(unknown, name)
		}
	}
	sort.Strings(unknown)
	if len(unknown) > 0 {
		for _, name := range unknown {
			statuses = append(statuses, Status{Name: name, State: "INVALID", Detail: "unknown key"})
		}
		errs = append(errs, unknown...)
	}
	if len(errs) > 0 {
		sort.Strings(errs)
		return statuses, fmt.Errorf("configuration invalid or missing: %s", strings.Join(errs, ", "))
	}
	return statuses, nil
}

func StatusLines(statuses []Status) []string {
	var lines []string
	for _, st := range statuses {
		lines = append(lines, st.State+": "+st.Name)
	}
	return lines
}

func RenderService(m *Manifest, profile string, values map[string]string, service string) (string, error) {
	if !allowedDestinations[service] {
		return "", fmt.Errorf("unknown destination service %q", service)
	}
	var b strings.Builder
	for _, k := range m.Keys {
		if !m.AppliesTo(k, profile) || !k.AllowsDestination(service) {
			continue
		}
		v := strings.TrimSpace(values[k.Name])
		if v == "" {
			continue
		}
		if strings.ContainsAny(v, "\r\n") {
			return "", fmt.Errorf("value for %s contains a newline", k.Name)
		}
		b.WriteString(k.Name)
		b.WriteByte('=')
		if strings.ContainsAny(v, " \t#\"'$`\\") {
			v = "'" + strings.ReplaceAll(v, "'", "'\\''") + "'"
		}
		b.WriteString(v)
		b.WriteByte('\n')
	}
	return b.String(), nil
}

func LocalDefaults(profile string) map[string]string {
	if profile != "local" {
		return map[string]string{}
	}
	return map[string]string{
		"CHASE_DB_MODE":            "local",
		"CHASE_TENANT_ID":          "tenant-acme-demo",
		"CHASE_OWNER_EMAIL":        "owner@acme-demo.test",
		"CHASE_OWNER_NAME":         "Acme Owner",
		"CHASE_HTTP_ADDR":          "127.0.0.1:8080",
		"CHASE_CORE_SIGNING_KID":   "core-v1",
		"CHASE_GMAIL_KEY_VERSION":  "v1",
		"CHASE_GMAIL_SEND_MODE":    "local",
		"CHASE_GMAIL_BASE_URL":     "https://gmail.googleapis.com",
		"GOOGLE_ISSUER":            "https://accounts.google.com",
		"GOOGLE_AUTH_URL":          "https://accounts.google.com/o/oauth2/v2/auth",
		"GOOGLE_TOKEN_URL":         "https://oauth2.googleapis.com/token",
		"GOOGLE_TOKENINFO_URL":     "https://oauth2.googleapis.com/tokeninfo",
		"GOOGLE_REVOKE_URL":        "https://oauth2.googleapis.com/revoke",
		"CHASE_OIDC_REDIRECT_URL":  "http://127.0.0.1:8080/auth/google/callback",
		"CHASE_GMAIL_REDIRECT_URL": "http://127.0.0.1:8080/gmail/callback",
		"CHASE_CORE_URL":           "http://127.0.0.1:8080",
		"CHASE_PROVIDER_MODE":      "local",
		"CHASE_NOTIFICATION_MODE":  "local",
		"CHASE_INFERENCE_MODE":     "local",
	}
}

func generateGmailKey() (string, error) {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

// Init creates/updates the protected external config file and generated key
// files without printing values. Discoverable values come from the authorized
// agent environment; unresolved values remain MISSING/BLOCKED rather than
// being assigned to the Owner for manual copying.
func Init(m *Manifest, dir, profile string, inherited map[string]string) (string, []Status, error) {
	if profile != "local" && profile != "live" {
		return "", nil, fmt.Errorf("unknown profile %q", profile)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", nil, err
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		return "", nil, err
	}
	kid := "core-v1"
	if inherited != nil && strings.TrimSpace(inherited["CHASE_CORE_SIGNING_KID"]) != "" {
		kid = strings.TrimSpace(inherited["CHASE_CORE_SIGNING_KID"])
	}
	if err := keygen.EnsureKeyFiles(filepath.Join(dir, "keys"), kid); err != nil {
		return "", nil, err
	}
	path := filepath.Join(dir, profile+".env")
	values := map[string]string{}
	if _, err := os.Stat(path); err == nil {
		existing, lerr := LoadEnvFile(path)
		if lerr != nil {
			return "", nil, lerr
		}
		for k, v := range existing {
			values[k] = v
		}
	}
	defaults := LocalDefaults(profile)
	for _, k := range m.Keys {
		if !m.AppliesTo(k, profile) {
			continue
		}
		if strings.TrimSpace(values[k.Name]) != "" {
			continue
		}
		if externalKeyNames[k.Name] {
			continue // key files are merged by LoadEffectiveValues
		}
		if inherited != nil && strings.TrimSpace(inherited[k.Name]) != "" {
			values[k.Name] = strings.TrimSpace(inherited[k.Name])
			continue
		}
		if def, ok := defaults[k.Name]; ok {
			values[k.Name] = def
		}
	}
	if strings.TrimSpace(values["CHASE_GMAIL_KEY"]) == "" {
		if key, err := generateGmailKey(); err == nil {
			values["CHASE_GMAIL_KEY"] = key
		}
	}
	var b strings.Builder
	b.WriteString("# CHASE external configuration (agent-managed; mode 0600; never commit)\n")
	for _, k := range m.Keys {
		if !m.AppliesTo(k, profile) {
			continue
		}
		v, ok := values[k.Name]
		if !ok || strings.TrimSpace(v) == "" {
			continue
		}
		// Generated private identities stay in keys/*.env, not this file.
		if externalKeyNames[k.Name] {
			continue
		}
		b.WriteString(k.Name)
		b.WriteByte('=')
		b.WriteString(strconv.Quote(v))
		b.WriteByte('\n')
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(b.String()), 0o600); err != nil {
		return "", nil, err
	}
	if err := os.Chmod(tmp, 0o600); err != nil {
		return "", nil, err
	}
	if err := os.Rename(tmp, path); err != nil {
		return "", nil, err
	}
	effective, err := LoadEffectiveValues(dir, profile)
	if err != nil {
		return "", nil, err
	}
	// Validate without inherited conflict for init-created values; unresolved
	// values are reported as MISSING for the coding agent/platform automation.
	statuses, _ := Validate(m, profile, effective, nil)
	return path, statuses, nil
}

// WriteEnvFile atomically writes a flat protected env file. It is used only
// for agent-managed external files; values are never printed.
func WriteEnvFile(path string, values map[string]string) error {
	keys := make([]string, 0, len(values))
	for k := range values {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	b.WriteString("# CHASE external configuration (agent-managed; mode 0600; never commit)\n")
	for _, k := range keys {
		v := strings.TrimSpace(values[k])
		if v == "" {
			continue
		}
		b.WriteString(k)
		b.WriteByte('=')
		b.WriteString(strconv.Quote(v))
		b.WriteByte('\n')
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(b.String()), 0o600); err != nil {
		return err
	}
	if err := os.Chmod(tmp, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Plan summarises intended destination/key names without values.
func Plan(m *Manifest, profile string, values map[string]string, inherited map[string]string) ([]Status, map[string][]string, error) {
	statuses, verr := Validate(m, profile, values, inherited)
	plan := map[string][]string{}
	for _, k := range m.Keys {
		if !m.AppliesTo(k, profile) {
			continue
		}
		for _, d := range k.Destinations {
			plan[d] = append(plan[d], k.Name)
		}
	}
	for d := range plan {
		sort.Strings(plan[d])
	}
	return statuses, plan, verr
}
