package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/pithomlabs/chase/internal/agent"
	"github.com/pithomlabs/chase/internal/security"
)

func main() {
	coreURL := os.Getenv("CHASE_CORE_URL")
	if coreURL == "" {
		coreURL = "http://127.0.0.1:8080"
	}
	cfg := agent.Config{CoreURL: coreURL, PollToken: os.Getenv("CHASE_AGENT_POLL_TOKEN")}
	if privRaw := os.Getenv("CHASE_AGENT_PRIVATE_KEY"); privRaw != "" {
		priv, err := security.ParseEd25519PrivateKey(privRaw)
		if err != nil {
			log.Fatalf("chase-agent: CHASE_AGENT_PRIVATE_KEY: %v", err)
		}
		signer, err := security.NewComponentSigner(security.ComponentAgent, priv)
		if err != nil {
			log.Fatal(err)
		}
		tenant := os.Getenv("CHASE_TENANT_ID")
		if tenant == "" {
			tenant = "tenant-acme-demo"
		}
		cfg.TokenSource = func(ctx context.Context) (string, error) {
			return signer.Sign(tenant, time.Now().UTC())
		}
	}
	client, err := agent.New(cfg)
	if err != nil {
		log.Fatal(err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	log.Printf("chase-agent polling %s (Role 2a: proposal-only, no DB/provider credentials)", coreURL)
	if err := client.Run(ctx); err != nil && err != context.Canceled {
		log.Fatalf("chase-agent: %v", err)
	}
}
