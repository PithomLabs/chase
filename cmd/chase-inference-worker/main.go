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
		log.Fatalf("chase-inference-worker: CHASE_CORE_PUBLIC_KEYS: %v", err)
	}
	verifier, err := security.NewCoreTokenVerifier(keys)
	if err != nil {
		log.Fatal(err)
	}
	mode, err := runtimeconfig.RequireMode("CHASE_INFERENCE_MODE", os.Getenv("CHASE_INFERENCE_MODE"))
	if err != nil {
		log.Fatalf("chase-inference-worker: %v", err)
	}
	var backend providers.InferenceOps
	switch mode {
	case "local":
		backend = providers.NewLocalInferenceOps()
		log.Printf("chase-inference-worker mode=local (reference fixtures; NOT LIVE)")
	case "live":
		backend, err = providers.NewLiveInferenceOps(os.Getenv("INFERENCE_BASE_URL"),
			os.Getenv("INFERENCE_API_KEY"), os.Getenv("INFERENCE_MODEL"))
		if err != nil {
			log.Fatalf("chase-inference-worker: %v", err)
		}
	default:
		log.Fatalf("chase-inference-worker: unknown CHASE_INFERENCE_MODE %q", mode)
	}
	coreURL := os.Getenv("CHASE_CORE_URL")
	if coreURL == "" {
		coreURL = "http://127.0.0.1:8080"
	}
	server := &providers.InferenceServer{Tokens: verifier, Replay: providers.NewHTTPReplayChecker(coreURL, nil), Inference: backend}
	addr := os.Getenv("CHASE_HTTP_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8093"
	}
	httpSrv := httpbound.NewServer(httpbound.Config{
		ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second,
		IdleTimeout: 60 * time.Second, MaxBodyBytes: 2 << 20,
	})
	httpSrv.Mux().Handle("/", server.Handler())
	httpSrv.HandleReady(func() bool { return true })
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() { <-ctx.Done(); _ = httpSrv.Shutdown(context.Background()) }()
	log.Printf("chase-inference-worker listening on %s mode=%s", addr, mode)
	if err := httpSrv.ListenAndServe(addr); err != nil {
		log.Fatalf("chase-inference-worker: %v", err)
	}
}
