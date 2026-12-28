package provisioning

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
)

// NeonCLIClient uses the authenticated Neon CLI profile (`neon roles`,
// `neon databases`, `neon connection-string`) without requiring an API key in
// the config bundle. Scoped runtime roles are created with NOBYPASSRLS
// semantics via `--access read_write`; they are not superusers/table owners.
type NeonCLIClient struct {
	Bin   string
	Run   Runner
	Extra []string
}

func NewNeonCLIClient(runner Runner, env []string) *NeonCLIClient {
	if runner == nil {
		runner = ExecRunner{}
	}
	return &NeonCLIClient{Bin: "neon", Run: runner, Extra: env}
}

func (n *NeonCLIClient) run(ctx context.Context, args ...string) (string, error) {
	if n == nil || n.Run == nil {
		return "", fmt.Errorf("Neon CLI runner unavailable")
	}
	out, _, err := n.Run.Run(ctx, n.Bin, args, "", n.Extra)
	if err != nil {
		return "", fmt.Errorf("Neon CLI command failed")
	}
	return out, nil
}

func (n *NeonCLIClient) ensureRoleCLI(ctx context.Context, projectID, branchID, role, database string, admin bool) error {
	out, err := n.run(ctx, "roles", "list", "--project-id", projectID, "--branch", branchID, "--output", "json")
	if err != nil {
		return err
	}
	var roles []struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal([]byte(out), &roles); err != nil {
		return fmt.Errorf("Neon CLI roles response malformed")
	}
	for _, r := range roles {
		if r.Name == role {
			return nil
		}
	}
	args := []string{"roles", "create", "--project-id", projectID, "--branch", branchID,
		"--name", role, "--access", "admin"}
	if !admin {
		args = []string{"roles", "create", "--project-id", projectID, "--branch", branchID,
			"--name", role, "--access", "read_write", "--database", database}
	}
	_, err = n.run(ctx, args...)
	return err
}

func (n *NeonCLIClient) ensureDatabaseCLI(ctx context.Context, projectID, branchID, database, owner string) error {
	out, err := n.run(ctx, "databases", "list", "--project-id", projectID, "--branch", branchID, "--output", "json")
	if err != nil {
		return err
	}
	var dbs []struct {
		Name      string `json:"name"`
		OwnerName string `json:"owner_name"`
	}
	if err := json.Unmarshal([]byte(out), &dbs); err != nil {
		return fmt.Errorf("Neon CLI databases response malformed")
	}
	for _, db := range dbs {
		if db.Name == database {
			if db.OwnerName != "" && db.OwnerName != owner {
				return fmt.Errorf("Neon database %s is owned by %s, want migration owner %s", database, db.OwnerName, owner)
			}
			return nil
		}
	}
	_, err = n.run(ctx, "databases", "create", "--project-id", projectID, "--branch", branchID,
		"--name", database, "--owner-name", owner)
	return err
}

func (n *NeonCLIClient) connectionStringCLI(ctx context.Context, projectID, branchID, role, database string) (string, error) {
	args := []string{"connection-string", branchID, "--project-id", projectID,
		"--role-name", role, "--database-name", database, "--ssl", "verify-full"}
	out, err := n.run(ctx, args...)
	if err != nil {
		return "", fmt.Errorf("Neon CLI connection string request failed")
	}
	var found string
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "postgres://") || strings.HasPrefix(line, "postgresql://") {
			found = ensureVerifyFull(line)
		}
	}
	if found == "" {
		return "", fmt.Errorf("Neon CLI returned no connection string")
	}
	return found, nil
}

// EnsureRolesCLI creates/reuses the migration-owner and scoped runtime roles
// and database using the authenticated Neon CLI profile, returning DSNs in
// memory only.
func (n *NeonCLIClient) EnsureRolesCLI(ctx context.Context, projectID, branchID, database, migrationRole, runtimeRole string) (runtimeDSN, migrationDSN string, err error) {
	if projectID == "" || branchID == "" || database == "" {
		return "", "", fmt.Errorf("NEON_PROJECT_ID, NEON_BRANCH_ID and database name required")
	}
	if migrationRole == "" {
		migrationRole = "chase_migration_owner"
	}
	if runtimeRole == "" {
		runtimeRole = "chase_runtime_app"
	}
	if migrationRole == runtimeRole {
		return "", "", fmt.Errorf("migration and runtime roles must be separate")
	}
	if err := n.ensureRoleCLI(ctx, projectID, branchID, migrationRole, database, true); err != nil {
		return "", "", err
	}
	if err := n.ensureDatabaseCLI(ctx, projectID, branchID, database, migrationRole); err != nil {
		return "", "", err
	}
	if err := n.ensureRoleCLI(ctx, projectID, branchID, runtimeRole, database, false); err != nil {
		return "", "", err
	}
	migrationDSN, err = n.connectionStringCLI(ctx, projectID, branchID, migrationRole, database)
	if err != nil {
		return "", "", err
	}
	runtimeDSN, err = n.connectionStringCLI(ctx, projectID, branchID, runtimeRole, database)
	if err != nil {
		return "", "", err
	}
	return runtimeDSN, migrationDSN, nil
}

type NeonBranchInfo struct {
	ID        string
	Name      string
	Protected bool
	ParentID  string
	Endpoint  string
}

type NeonProvisionResult struct {
	Branch        NeonBranchInfo
	RuntimeDSN    string
	MigrationDSN  string
	DatabaseName  string
	MigrationRole string
	RuntimeRole   string
}

func (n *NeonCLIClient) listBranches(ctx context.Context, projectID string) ([]struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Primary   bool   `json:"primary"`
	Protected bool   `json:"protected"`
	ParentID  string `json:"parent_id"`
	State     string `json:"current_state"`
}, error) {
	out, err := n.run(ctx, "branches", "list", "--project-id", projectID, "--output", "json")
	if err != nil {
		return nil, err
	}
	var branches []struct {
		ID        string `json:"id"`
		Name      string `json:"name"`
		Primary   bool   `json:"primary"`
		Protected bool   `json:"protected"`
		ParentID  string `json:"parent_id"`
		State     string `json:"current_state"`
	}
	if err := json.Unmarshal([]byte(out), &branches); err != nil {
		return nil, fmt.Errorf("Neon CLI branch list malformed")
	}
	return branches, nil
}

// EnsureChaseBranch reuses a branch by name or creates it from the project's
// primary branch. It never deletes or resets existing branches.
func (n *NeonCLIClient) EnsureChaseBranch(ctx context.Context, projectID, branchName, database string) (NeonBranchInfo, error) {
	if projectID == "" || branchName == "" {
		return NeonBranchInfo{}, fmt.Errorf("Neon project and branch name required")
	}
	branches, err := n.listBranches(ctx, projectID)
	if err != nil {
		return NeonBranchInfo{}, err
	}
	find := func() (NeonBranchInfo, bool) {
		for _, b := range branches {
			if strings.EqualFold(b.Name, branchName) {
				return NeonBranchInfo{ID: b.ID, Name: b.Name, Protected: b.Protected, ParentID: b.ParentID}, true
			}
		}
		return NeonBranchInfo{}, false
	}
	info, found := find()
	if !found {
		parent := ""
		for _, b := range branches {
			if b.Primary || strings.EqualFold(b.Name, "main") {
				parent = b.ID
				break
			}
		}
		if parent == "" && len(branches) > 0 {
			parent = branches[0].ID
		}
		if parent == "" {
			return NeonBranchInfo{}, fmt.Errorf("Neon project has no parent branch for %s", branchName)
		}
		if _, err := n.run(ctx, "branches", "create", "--project-id", projectID,
			"--parent", parent, "--name", branchName, "--no-secrets"); err != nil {
			return NeonBranchInfo{}, fmt.Errorf("Neon branch creation failed for %s", branchName)
		}
		branches, err = n.listBranches(ctx, projectID)
		if err != nil {
			return NeonBranchInfo{}, err
		}
		info, found = find()
		if !found {
			return NeonBranchInfo{}, fmt.Errorf("Neon branch %s missing after creation", branchName)
		}
	}
	// Discover the actual branch endpoint host without retaining/printing DSN.
	// The database must be named explicitly: once the branch holds more
	// than one database the CLI refuses a bare connection-string call.
	discoverArgs := []string{"connection-string", info.ID, "--project-id", projectID, "--ssl", "verify-full"}
	if database != "" {
		discoverArgs = append(discoverArgs, "--database-name", database)
	}
	out, err := n.run(ctx, discoverArgs...)
	if err == nil {
		for _, line := range strings.Split(out, "\n") {
			line = strings.TrimSpace(line)
			if !strings.HasPrefix(line, "postgres://") && !strings.HasPrefix(line, "postgresql://") {
				continue
			}
			if parsed, perr := url.Parse(line); perr == nil && parsed.Hostname() != "" {
				info.Endpoint = strings.ToLower(parsed.Hostname())
			}
			break
		}
	}
	if info.Endpoint == "" {
		return NeonBranchInfo{}, fmt.Errorf("Neon branch endpoint host discovery failed")
	}
	return info, nil
}

func (n *NeonCLIClient) ProvisionCLI(ctx context.Context, projectID, branchName, database, migrationRole, runtimeRole string) (NeonProvisionResult, error) {
	branch, err := n.EnsureChaseBranch(ctx, projectID, branchName, database)
	if err != nil {
		return NeonProvisionResult{}, err
	}
	runtimeDSN, migrationDSN, err := n.EnsureRolesCLI(ctx, projectID, branch.ID, database, migrationRole, runtimeRole)
	if err != nil {
		return NeonProvisionResult{}, err
	}
	return NeonProvisionResult{
		Branch: branch, RuntimeDSN: runtimeDSN, MigrationDSN: migrationDSN,
		DatabaseName: database, MigrationRole: migrationRole, RuntimeRole: runtimeRole,
	}, nil
}
