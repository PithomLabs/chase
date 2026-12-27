package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func writeKeyFiles(dir, kid string) error {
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

// chase-keygen is an agent-run helper for the zero-CLI key provisioning path.
// It writes key material only to files created with mode 0600 and never prints
// private key values to stdout or stderr.
func main() {
	dir := flag.String("dir", "", "private temporary output directory")
	kid := flag.String("kid", "core-v1", "Core signing key id")
	flag.Parse()
	if strings.TrimSpace(*dir) == "" {
		fmt.Fprintln(os.Stderr, "usage: chase-keygen -dir <private-temp-dir> -kid <kid>")
		os.Exit(2)
	}
	if err := writeKeyFiles(*dir, *kid); err != nil {
		fmt.Fprintln(os.Stderr, "chase-keygen:", err)
		os.Exit(1)
	}
	fmt.Println("key files prepared (values withheld): core.env, agent.env, workers.env")
}
