package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/PithomLabs/miniapp-studio/t1/httpbound"

	"github.com/pithomlabs/chase/internal/providers"
	"github.com/pithomlabs/chase/internal/runtimeconfig"
	"github.com/pithomlabs/chase/internal/security"
)

func main() {
	keys, err := security.ParseCorePublicKeys(os.Getenv("CHASE_CORE_PUBLIC_KEYS"))
	if err != nil {
		log.Fatalf("chase-notification-worker: CHASE_CORE_PUBLIC_KEYS: %v", err)
	}
	verifier, err := security.NewCoreTokenVerifier(keys)
	if err != nil {
		log.Fatal(err)
	}
	mode, err := runtimeconfig.RequireMode("CHASE_NOTIFICATION_MODE", os.Getenv("CHASE_NOTIFICATION_MODE"))
	if err != nil {
		log.Fatalf("chase-notification-worker: %v", err)
	}
	var backend providers.ResendOps
	switch mode {
	case "local":
		backend = providers.NewLocalResendOps()
		log.Printf("chase-notification-worker mode=local (reference fixtures; NOT LIVE)")
	case "live":
		backend, err = providers.NewLiveResendOpsWithBase(os.Getenv("RESEND_API_KEY"), os.Getenv("RESEND_FROM"), os.Getenv("RESEND_API_BASE_URL"))
		if err != nil {
			log.Fatalf("chase-notification-worker: %v", err)
		}
	default:
		log.Fatalf("chase-notification-worker: unknown CHASE_NOTIFICATION_MODE %q", mode)
	}
	ownerEmail := os.Getenv("CHASE_OWNER_EMAIL")
	if ownerEmail == "" {
		log.Fatalf("chase-notification-worker: CHASE_OWNER_EMAIL required for approved template recipient")
	}
	coreURL := os.Getenv("CHASE_CORE_URL")
	if coreURL == "" {
		coreURL = "http://127.0.0.1:8080"
	}
	server := &providers.NotificationServer{Tokens: verifier, Replay: providers.NewHTTPReplayChecker(coreURL, nil), Resend: backend, OwnerEmail: ownerEmail, ResendFrom: os.Getenv("RESEND_FROM"), CustomerAdapterVersion: providers.ResendAdapterVersion}
	addr := os.Getenv("CHASE_HTTP_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8092"
	}
	httpSrv := httpbound.NewServer(httpbound.Config{
		ReadTimeout: 15 * time.Second, WriteTimeout: 15 * time.Second,
		IdleTimeout: 60 * time.Second, MaxBodyBytes: 2 << 20,
	})
	httpSrv.Mux().Handle("/", server.Handler())
	httpSrv.HandleReady(func() bool { return true })
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() { <-ctx.Done(); _ = httpSrv.Shutdown(context.Background()) }()
	log.Printf("chase-notification-worker listening on %s mode=%s", addr, mode)
	if err := httpSrv.ListenAndServe(addr); err != nil {
		log.Fatalf("chase-notification-worker: %v", err)
	}
}
