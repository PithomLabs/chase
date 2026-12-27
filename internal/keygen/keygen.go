// Package keygen generates CHASE Core and Agent Ed25519 identities for the
// zero-CLI provisioning path. Values are written only to 0600 files.
package keygen

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func WriteKeyFiles(dir, kid string) error {
	if strings.TrimSpace(dir) == "" {
		return fmt.Errorf("output directory required")
	}
	if strings.TrimSpace(kid) == "" {
		return fmt.Errorf("key id required")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("output directory: %w", err)
	}
	corePub, corePriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return fmt.Errorf("generate Core key: %w", err)
	}
	agentPub, agentPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return fmt.Errorf("generate Agent key: %w", err)
	}
	corePubEnc := base64.StdEncoding.EncodeToString(corePub)
	agentPubEnc := base64.StdEncoding.EncodeToString(agentPub)
	corePrivEnc := base64.StdEncoding.EncodeToString(corePriv)
	agentPrivEnc := base64.StdEncoding.EncodeToString(agentPriv)

	coreEnv := "CHASE_CORE_SIGNING_KEY=" + corePrivEnc + "\n" +
		"CHASE_CORE_SIGNING_KID=" + kid + "\n" +
		"CHASE_CORE_PUBLIC_KEYS=" + kid + ":" + corePubEnc + "\n" +
		"CHASE_AGENT_PUBLIC_KEY=" + agentPubEnc + "\n"
	agentEnv := "CHASE_AGENT_PRIVATE_KEY=" + agentPrivEnc + "\n" +
		"CHASE_CORE_PUBLIC_KEYS=" + kid + ":" + corePubEnc + "\n"
	workerEnv := "CHASE_CORE_PUBLIC_KEYS=" + kid + ":" + corePubEnc + "\n"
	for name, content := range map[string]string{
		"core.env": coreEnv, "agent.env": agentEnv, "workers.env": workerEnv,
	} {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			return fmt.Errorf("write %s: %w", name, err)
		}
		if err := os.Chmod(path, 0o600); err != nil {
			return fmt.Errorf("chmod %s: %w", name, err)
		}
	}
	return nil
}

func EnsureKeyFiles(dir, kid string) error {
	for _, name := range []string{"core.env", "agent.env", "workers.env"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			return WriteKeyFiles(dir, kid)
		}
	}
	return nil
}
