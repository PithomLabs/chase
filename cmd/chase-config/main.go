package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/pithomlabs/chase/internal/ownerconfig"
)

func defaultConfigDir() string {
	if v := strings.TrimSpace(os.Getenv("CHASE_CONFIG_DIR")); v != "" {
		return v
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ".chase"
	}
	return filepath.Join(home, ".chase")
}

func inheritedEnv() map[string]string {
	out := map[string]string{}
	for _, kv := range os.Environ() {
		if idx := strings.Index(kv, "="); idx > 0 {
			out[kv[:idx]] = kv[idx+1:]
		}
	}
	return out
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: chase-config <init|validate|status|render|plan> --profile local|live [--dir path] [--manifest path] [--service name]")
		os.Exit(2)
	}
	cmd := os.Args[1]
	fs := flag.NewFlagSet(cmd, flag.ExitOnError)
	profile := fs.String("profile", "", "local or live")
	dir := fs.String("dir", defaultConfigDir(), "external config directory")
	manifestPath := fs.String("manifest", "config/chase-config.json", "versioned manifest path")
	service := fs.String("service", "", "destination service for render")
	_ = fs.Parse(os.Args[2:])
	if strings.TrimSpace(*profile) == "" {
		fmt.Fprintln(os.Stderr, "--profile local|live is required")
		os.Exit(2)
	}
	manifest, err := ownerconfig.LoadManifest(*manifestPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "chase-config:", err)
		os.Exit(1)
	}
	switch cmd {
	case "init":
		res, ierr := ownerconfig.Initialize(context.Background(), manifest, *dir, *profile, ownerconfig.InitOptions{Runner: ownerconfig.ExecRunner{}})
		if ierr != nil {
			fmt.Fprintln(os.Stderr, "chase-config init:", ierr)
			os.Exit(1)
		}
		fmt.Printf("INITIALIZED: %s\n", filepath.Base(res.Path))
		for _, line := range ownerconfig.StatusLines(res.Statuses) {
			fmt.Println(line)
		}
		for k := range res.Provenance.Blocked {
			fmt.Printf("BLOCKED: %s\n", k)
		}
	case "validate", "status":
		values, lerr := ownerconfig.LoadEffectiveValues(*dir, *profile)
		if lerr != nil {
			fmt.Fprintln(os.Stderr, "chase-config:", lerr)
			os.Exit(1)
		}
		statuses, verr := ownerconfig.Validate(manifest, *profile, values, inheritedEnv())
		for _, line := range ownerconfig.StatusLines(statuses) {
			fmt.Println(line)
		}
		if verr == nil {
			if prov, perr := ownerconfig.LoadProvenance(*dir, *profile); perr != nil {
				verr = perr
			} else {
				verr = ownerconfig.ValidateProvenance(manifest, *profile, values, prov)
			}
		}
		if verr != nil {
			fmt.Fprintln(os.Stderr, "chase-config:", verr)
			os.Exit(1)
		}
	case "render":
		if strings.TrimSpace(*service) == "" {
			fmt.Fprintln(os.Stderr, "chase-config render: --service required")
			os.Exit(2)
		}
		values, lerr := ownerconfig.LoadEffectiveValues(*dir, *profile)
		if lerr != nil {
			fmt.Fprintln(os.Stderr, "chase-config:", lerr)
			os.Exit(1)
		}
		if _, verr := ownerconfig.Validate(manifest, *profile, values, inheritedEnv()); verr != nil {
			fmt.Fprintln(os.Stderr, "chase-config:", verr)
			os.Exit(1)
		}
		if prov, perr := ownerconfig.LoadProvenance(*dir, *profile); perr != nil {
			fmt.Fprintln(os.Stderr, "chase-config:", perr)
			os.Exit(1)
		} else if verr := ownerconfig.ValidateProvenance(manifest, *profile, values, prov); verr != nil {
			fmt.Fprintln(os.Stderr, "chase-config:", verr)
			os.Exit(1)
		}
		out, rerr := ownerconfig.RenderService(manifest, *profile, values, *service)
		if rerr != nil {
			fmt.Fprintln(os.Stderr, "chase-config render:", rerr)
			os.Exit(1)
		}
		fmt.Print(out)
	case "plan":
		values, lerr := ownerconfig.LoadEffectiveValues(*dir, *profile)
		if lerr != nil {
			fmt.Fprintln(os.Stderr, "chase-config:", lerr)
			os.Exit(1)
		}
		statuses, plan, _ := ownerconfig.Plan(manifest, *profile, values, inheritedEnv())
		_ = statuses
		fmt.Printf("PLAN profile=%s\n", *profile)
		dests := make([]string, 0, len(plan))
		for d := range plan {
			dests = append(dests, d)
		}
		sort.Strings(dests)
		for _, d := range dests {
			fmt.Printf("SERVICE %s:\n", d)
			for _, k := range plan[d] {
				fmt.Printf("  %s\n", k)
			}
		}
		for _, line := range ownerconfig.StatusLines(statuses) {
			fmt.Println(line)
		}
	default:
		fmt.Fprintln(os.Stderr, "chase-config: unknown command", cmd)
		os.Exit(2)
	}
}
