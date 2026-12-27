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
	"github.com/pithomlabs/chase/internal/security"
)

func main() {
	secret, err := security.ParseServiceSecret(os.Getenv("CHASE_SERVICE_TOKEN_SECRET"))
	if err != nil {
		log.Fatalf("chase-notification-worker: CHASE_SERVICE_TOKEN_SECRET: %v", err)
	}
	codec, err := security.NewServiceTokenCodec(secret)
	if err != nil {
		log.Fatal(err)
	}
	mode := os.Getenv("CHASE_NOTIFICATION_MODE")
	if mode == "" {
		mode = "local"
	}
	var backend providers.ResendOps
	switch mode {
	case "local":
		backend = providers.NewLocalResendOps()
		log.Printf("chase-notification-worker mode=local (reference fixtures; NOT LIVE)")
	case "live":
		backend, err = providers.NewLiveResendOps(os.Getenv("RESEND_API_KEY"), os.Getenv("RESEND_FROM"))
		if err != nil {
			log.Fatalf("chase-notification-worker: %v", err)
		}
	default:
		log.Fatalf("chase-notification-worker: unknown CHASE_NOTIFICATION_MODE %q", mode)
	}
	server := &providers.NotificationServer{Tokens: codec, Resend: backend}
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
