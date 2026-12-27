package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWriteKeyFilesUsesPrivatePermissionsAndSeparatesIdentities(t *testing.T) {
	dir := t.TempDir()
	if err := writeKeyFiles(dir, "core-v1"); err != nil {
		t.Fatalf("writeKeyFiles: %v", err)
	}
	files := map[string]string{}
	for _, name := range []string{"core.env", "agent.env", "workers.env"} {
		path := filepath.Join(dir, name)
		st, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if st.Mode().Perm() != 0o600 {
			t.Errorf("%s mode = %o, want 0600", name, st.Mode().Perm())
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		files[name] = string(raw)
	}
	if !strings.Contains(files["core.env"], "CHASE_CORE_SIGNING_KEY=") ||
		!strings.Contains(files["core.env"], "CHASE_AGENT_PUBLIC_KEY=") {
		t.Fatalf("core.env missing required keys")
	}
	if !strings.Contains(files["agent.env"], "CHASE_AGENT_PRIVATE_KEY=") {
		t.Fatalf("agent.env missing agent identity")
	}
	for _, dead := range []string{"CHASE_PROVIDER_PRIVATE_KEY", "CHASE_NOTIFICATION_PRIVATE_KEY", "CHASE_INFERENCE_PRIVATE_KEY"} {
		if strings.Contains(files["workers.env"], dead) || strings.Contains(files["core.env"], dead) || strings.Contains(files["agent.env"], dead) {
			t.Fatalf("dead worker private key %s was provisioned", dead)
		}
	}
	if strings.Contains(files["workers.env"], "PRIVATE_KEY") {
		t.Fatalf("workers.env contains private key material: %s", files["workers.env"])
	}
	// The agent and Core must not share signing identity material.
	var corePriv, agentPriv string
	for _, line := range strings.Split(files["core.env"], "\n") {
		if strings.HasPrefix(line, "CHASE_CORE_SIGNING_KEY=") {
			corePriv = strings.TrimPrefix(line, "CHASE_CORE_SIGNING_KEY=")
		}
	}
	for _, line := range strings.Split(files["agent.env"], "\n") {
		if strings.HasPrefix(line, "CHASE_AGENT_PRIVATE_KEY=") {
			agentPriv = strings.TrimPrefix(line, "CHASE_AGENT_PRIVATE_KEY=")
		}
	}
	if corePriv == "" || agentPriv == "" || corePriv == agentPriv {
		t.Fatalf("Core and Agent private identities missing or identical")
	}
}
