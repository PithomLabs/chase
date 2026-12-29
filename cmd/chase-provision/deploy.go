package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

type spriteBinary struct {
	service     string
	cmd         string
	appKey      string
	serviceName string
	port        int
	alwaysOn    bool
}

func spriteBinaries() []spriteBinary {
	return []spriteBinary{
		{service: "agent", cmd: "chase-agent", appKey: "CHASE_AGENT_APP", serviceName: "agent", port: 0, alwaysOn: true},
		{service: "provider-worker", cmd: "chase-provider-worker", appKey: "CHASE_PROVIDER_WORKER_APP", serviceName: "http", port: 8080},
		{service: "notification-worker", cmd: "chase-notification-worker", appKey: "CHASE_NOTIFICATION_WORKER_APP", serviceName: "http", port: 8080},
		{service: "inference-worker", cmd: "chase-inference-worker", appKey: "CHASE_INFERENCE_WORKER_APP", serviceName: "http", port: 8080},
	}
}

// extractArchive materializes the exact committed tree of commit
// into a temp directory via `git archive`, so deployment builds
// cannot be influenced by working-tree modifications or untracked
// files. The caller removes the directory via the returned cleanup.
func extractArchive(ctx context.Context, commit string) (string, func(), error) {
	dir, err := os.MkdirTemp("", "chase-archive-")
	if err != nil {
		return "", nil, err
	}
	cleanup := func() { _ = os.RemoveAll(dir) }
	archive, err := exec.CommandContext(ctx, "git", "archive", "--format=tar", commit).Output()
	if err != nil {
		cleanup()
		return "", nil, fmt.Errorf("git archive %s failed", commit)
	}
	tarCmd := exec.CommandContext(ctx, "tar", "-x", "-C", dir)
	tarCmd.Stdin = bytes.NewReader(archive)
	if out, terr := tarCmd.CombinedOutput(); terr != nil {
		cleanup()
		return "", nil, fmt.Errorf("extract archive failed (%d bytes output)", len(out))
	}
	return dir, cleanup, nil
}

// boundSourceCommit extracts the digest-bound source-commit entry
// from a saved plan's seed actions.
func boundSourceCommit(actions []string) (string, error) {
	for _, a := range actions {
		if strings.HasPrefix(a, "source-commit:") {
			commit := strings.TrimSpace(strings.TrimPrefix(a, "source-commit:"))
			if commit != "" {
				return commit, nil
			}
		}
	}
	return "", fmt.Errorf("saved plan carries no source-commit binding")
}

func buildSpriteBinaries(ctx context.Context, srcDir string) (map[string]string, func(), error) {
	dir, err := os.MkdirTemp("", "chase-sprite-bin-")
	if err != nil {
		return nil, nil, err
	}
	cleanup := func() { _ = os.RemoveAll(dir) }
	out := map[string]string{}
	for _, b := range spriteBinaries() {
		path := filepath.Join(dir, b.cmd)
		cmd := exec.CommandContext(ctx, "go", "build", "-trimpath", "-ldflags=-s -w", "-o", path, "./cmd/"+b.cmd)
		cmd.Dir = srcDir
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS=linux", "GOARCH=amd64")
		combined, berr := cmd.CombinedOutput()
		if berr != nil {
			cleanup()
			return nil, nil, fmt.Errorf("build sprite binary %s failed (%d bytes output)", b.cmd, len(combined))
		}
		out[b.service] = path
	}
	return out, cleanup, nil
}
