package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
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

func buildSpriteBinaries(ctx context.Context) (map[string]string, func(), error) {
	dir, err := os.MkdirTemp("", "chase-sprite-bin-")
	if err != nil {
		return nil, nil, err
	}
	cleanup := func() { _ = os.RemoveAll(dir) }
	out := map[string]string{}
	for _, b := range spriteBinaries() {
		path := filepath.Join(dir, b.cmd)
		cmd := exec.CommandContext(ctx, "go", "build", "-trimpath", "-ldflags=-s -w", "-o", path, "./cmd/"+b.cmd)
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
