// Package runtimeconfig holds fail-closed runtime configuration helpers for
// CHASE processes.
package runtimeconfig

import (
	"fmt"
	"strings"
)

// RequireMode requires an explicit worker mode. Deployed binaries never
// silently fall back to local fixtures.
func RequireMode(envName, raw string) (string, error) {
	mode := strings.ToLower(strings.TrimSpace(raw))
	if mode == "" {
		return "", fmt.Errorf("%s is required (explicit local or live; no default)", envName)
	}
	switch mode {
	case "local", "live":
		return mode, nil
	default:
		return "", fmt.Errorf("%s=%q is invalid (want local|live)", envName, mode)
	}
}
