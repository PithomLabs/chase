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
	pollToken := os.Getenv("CHASE_AGENT_POLL_TOKEN")
	if pollToken == "" {
		secret, err := security.ParseServiceSecret(os.Getenv("CHASE_SERVICE_TOKEN_SECRET"))
		if err != nil {
			log.Fatalf("chase-agent: CHASE_AGENT_POLL_TOKEN or CHASE_SERVICE_TOKEN_SECRET required: %v", err)
		}
		codec, err := security.NewServiceTokenCodec(secret)
		if err != nil {
			log.Fatal(err)
		}
		tenant := os.Getenv("CHASE_TENANT_ID")
		if tenant == "" {
			tenant = "tenant-acme-demo"
		}
		pollToken, err = codec.Sign(security.ServiceClaims{
			Tenant: tenant, Principal: "chase-agent",
			Audience: "chase-agent-poll", Role: "role-2a",
			ExpiresAt: time.Now().Add(10 * time.Minute).Unix(),
		})
		if err != nil {
			log.Fatal(err)
		}
	}
	client, err := agent.New(agent.Config{CoreURL: coreURL, PollToken: pollToken})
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
