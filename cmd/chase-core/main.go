package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/pithomlabs/chase/internal/benchmark"
	"github.com/pithomlabs/chase/internal/evidence"
	"github.com/pithomlabs/chase/internal/host"
)

func main() {
	seed := flag.Bool("seed-demo", false, "seed the single Acme demo tenant and return")
	verifyCorpus := flag.Bool("verify-corpus", false, "verify deterministic demo corpus metadata and return")
	migrateOnly := flag.Bool("migrate-only", false, "apply database migrations using CHASE_MIGRATION_DATABASE_URL and return")
	canary := flag.Bool("canary", false, "run the read-only synthetic BoxVerify deployment canary and return")
	flag.Parse()
	if *canary {
		// The canary is read-only: never migrate on this path.
		os.Setenv("CHASE_SKIP_STARTUP_MIGRATIONS", "true")
	}
	cfg := host.LoadConfig()
	if *migrateOnly {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		if err := host.MigrateOnly(ctx, cfg); err != nil {
			log.Fatalf("chase-core migrate: %v", err)
		}
		fmt.Println("migrations applied")
		return
	}
	if *verifyCorpus {
		docs := evidence.DemoDocuments()
		for _, d := range docs {
			fmt.Printf("%s\t%s\t%s\t%s\tpages=%d\n", d.ID, d.BoxFileID, d.BoxVersionID, d.ContentHash(), len(d.Pages))
		}
		scenario, err := benchmark.LoadEmbedded(benchmark.ReferenceScenarioID)
		if err != nil {
			log.Fatalf("chase-core verify-corpus: %v", err)
		}
		fmt.Printf("corpus documents=%d messages=%d\n", len(docs), len(scenario.Messages))
		return
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	h, err := host.Build(ctx, cfg)
	if err != nil {
		log.Fatalf("chase-core: %v", err)
	}
	defer h.Close()
	if *canary {
		// Deployment canary (prompt19): build only — Run (listeners,
		// workers, jobs) is never called on this path.
		res, err := h.RunCanary(ctx)
		if err != nil {
			fmt.Printf("CANARY box_verify: FAIL class=worker_internal code=canary_setup elapsed_ms=%d\n", res.Elapsed.Milliseconds())
			h.Close()
			os.Exit(1)
		}
		if !res.Passed {
			fmt.Printf("CANARY box_verify: FAIL class=%s code=%s upstream_status=%d transport=%s request_id=%s elapsed_ms=%d\n",
				res.FailureClass, res.Code, res.UpstreamStatus, res.Transport, res.RequestID, res.Elapsed.Milliseconds())
			h.Close()
			os.Exit(1)
		}
		fmt.Printf("CANARY box_verify: PASS elapsed_ms=%d\n", res.Elapsed.Milliseconds())
		return
	}
	if *seed {
		scenario, err := benchmark.LoadEmbedded(benchmark.ReferenceScenarioID)
		if err != nil {
			log.Fatalf("chase-core seed: load scenario: %v", err)
		}
		if err := h.SeedDemo(ctx, scenario); err != nil {
			log.Fatalf("chase-core seed: %v", err)
		}
		fmt.Println("seeded demo tenant", h.Cfg.TenantID)
		return
	}
	log.Printf("chase-core listening on %s (tenant=%s)", h.Cfg.HTTPAddr, h.Cfg.TenantID)
	if err := h.Run(ctx); err != nil && err != http.ErrServerClosed {
		log.Fatalf("chase-core: %v", err)
	}
}
