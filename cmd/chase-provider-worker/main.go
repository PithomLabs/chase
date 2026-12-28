package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/PithomLabs/miniapp-studio/t1/httpbound"

	"github.com/pithomlabs/chase/internal/evidence"
	"github.com/pithomlabs/chase/internal/host"
	"github.com/pithomlabs/chase/internal/providers"
	"github.com/pithomlabs/chase/internal/runtimeconfig"
	"github.com/pithomlabs/chase/internal/security"
)

func main() {
	keys, err := security.ParseCorePublicKeys(os.Getenv("CHASE_CORE_PUBLIC_KEYS"))
	if err != nil {
		log.Fatalf("chase-provider-worker: CHASE_CORE_PUBLIC_KEYS: %v", err)
	}
	verifier, err := security.NewCoreTokenVerifier(keys)
	if err != nil {
		log.Fatal(err)
	}
	mode, err := runtimeconfig.RequireMode("CHASE_PROVIDER_MODE", os.Getenv("CHASE_PROVIDER_MODE"))
	if err != nil {
		log.Fatalf("chase-provider-worker: %v", err)
	}
	var box providers.BoxOps
	var pine providers.PineconeOps
	var stripe providers.StripeOps
	switch mode {
	case "local":
		localBox := providers.NewLocalBoxOps()
		localPine := providers.NewLocalPineconeOps()
		tenant := os.Getenv("CHASE_TENANT_ID")
		if tenant == "" {
			tenant = host.DemoTenantID
		}
		evidence.SeedLocalProviders(localBox, localPine, tenant, tenant)
		box, pine, stripe = localBox, localPine, providers.NewLocalStripeOps()
		log.Printf("chase-provider-worker mode=local (reference fixtures; NOT LIVE)")
	case "live":
		box, err = providers.NewLiveBoxOps(os.Getenv("BOX_ACCESS_TOKEN"), os.Getenv("BOX_API_BASE_URL"), os.Getenv("BOX_UPLOAD_URL"))
		if err != nil {
			log.Fatalf("chase-provider-worker: %v", err)
		}
		pine, err = providers.NewLivePineconeOps(os.Getenv("PINECONE_API_KEY"), os.Getenv("PINECONE_INDEX_HOST"))
		if err != nil {
			log.Fatalf("chase-provider-worker: %v", err)
		}
		stripe, err = providers.NewLiveStripeOpsWithBase(os.Getenv("STRIPE_SECRET_KEY"), os.Getenv("STRIPE_PRICE_ID"),
			os.Getenv("STRIPE_SUCCESS_URL"), os.Getenv("STRIPE_CANCEL_URL"), os.Getenv("STRIPE_API_BASE_URL"))
		if err != nil {
			log.Fatalf("chase-provider-worker: %v", err)
		}
	default:
		log.Fatalf("chase-provider-worker: unknown CHASE_PROVIDER_MODE %q (want local|live)", mode)
	}
	coreURL := os.Getenv("CHASE_CORE_URL")
	if coreURL == "" {
		coreURL = "http://127.0.0.1:8080"
	}
	server := &providers.ProviderServer{Tokens: verifier, Replay: providers.NewHTTPReplayChecker(coreURL, nil), Box: box, Pinecone: pine, Stripe: stripe}
	addr := os.Getenv("CHASE_HTTP_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8091"
	}
	httpSrv := httpbound.NewServer(httpbound.Config{
		ReadTimeout: 15 * time.Second, WriteTimeout: 20 * time.Second,
		IdleTimeout: 60 * time.Second, MaxBodyBytes: 2 << 20,
	})
	httpSrv.Mux().Handle("/", server.Handler())
	httpSrv.HandleReady(func() bool { return true })
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() { <-ctx.Done(); _ = httpSrv.Shutdown(context.Background()) }()
	log.Printf("chase-provider-worker listening on %s mode=%s", addr, mode)
	if err := httpSrv.ListenAndServe(addr); err != nil {
		log.Fatalf("chase-provider-worker: %v", err)
	}
}
