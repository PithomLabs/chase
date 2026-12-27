package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/pithomlabs/chase/internal/ownerapproval"
	"github.com/pithomlabs/chase/internal/ownerconfig"
	"github.com/pithomlabs/chase/internal/security"
)

func defaultConfigDir() string {
	if v := strings.TrimSpace(os.Getenv("CHASE_CONFIG_DIR")); v != "" {
		return v
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".chase")
}

func validateGoogleURL(raw, kind string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || strings.Contains(u.Path, "..") {
		return fmt.Errorf("Google %s endpoint invalid", kind)
	}
	host := strings.ToLower(u.Hostname())
	loopback := host == "localhost" || host == "127.0.0.1" || host == "::1"
	if loopback {
		return nil
	}
	if u.Scheme != "https" || (!strings.HasSuffix(host, ".googleapis.com") && !strings.HasSuffix(host, ".google.com") && host != "accounts.google.com") {
		return fmt.Errorf("Google %s endpoint must use a trusted HTTPS Google host", kind)
	}
	return nil
}

func main() {
	profile := flag.String("profile", "live", "config profile")
	dir := flag.String("dir", defaultConfigDir(), "external config directory")
	manifestPath := flag.String("manifest", "config/chase-config.json", "config manifest")
	listen := flag.String("listen", "127.0.0.1:8099", "local address for Owner approval browser server")
	redirect := flag.String("redirect-url", "", "OIDC redirect URL for the approval server (defaults to http://<listen>/auth/callback)")
	flag.Parse()
	m, err := ownerconfig.LoadManifest(*manifestPath)
	if err != nil {
		log.Fatal("chase-approve: ", err)
	}
	values, err := ownerconfig.LoadEffectiveValues(*dir, *profile)
	if err != nil {
		log.Fatal("chase-approve: ", err)
	}
	if _, err := ownerconfig.Validate(m, *profile, values, map[string]string{}); err != nil {
		log.Fatal("chase-approve: configuration BLOCKED: ", err)
	}
	prov, err := ownerconfig.LoadProvenance(*dir, *profile)
	if err != nil {
		log.Fatal("chase-approve: configuration BLOCKED: ", err)
	}
	if err := ownerconfig.ValidateProvenance(m, *profile, values, prov); err != nil {
		log.Fatal("chase-approve: configuration BLOCKED: ", err)
	}
	stateDir := filepath.Join(*dir, "state")
	plan, err := ownerapproval.LoadPlan(stateDir)
	if err != nil {
		log.Fatal("chase-approve: ", err)
	}
	if time.Now().UTC().After(plan.ExpiresAt) {
		log.Fatal("chase-approve: deployment plan expired; generate and review a new plan")
	}
	ownerEmail := strings.TrimSpace(values["CHASE_OWNER_EMAIL"])
	ownerSub := strings.TrimSpace(values["CHASE_OWNER_GOOGLE_SUB"])
	clientID := strings.TrimSpace(values["GOOGLE_CLIENT_ID"])
	clientSecret := strings.TrimSpace(values["GOOGLE_CLIENT_SECRET"])
	if ownerEmail == "" || clientID == "" || clientSecret == "" {
		log.Fatal("chase-approve: Owner email and Google OAuth configuration required for OIDC approval login")
	}
	authURL := strings.TrimSpace(values["GOOGLE_AUTH_URL"])
	tokenURL := strings.TrimSpace(values["GOOGLE_TOKEN_URL"])
	issuer := strings.TrimSpace(values["GOOGLE_ISSUER"])
	if authURL == "" || tokenURL == "" || issuer == "" {
		log.Fatal("chase-approve: Google OIDC endpoints missing")
	}
	for kind, raw := range map[string]string{"auth": authURL, "token": tokenURL, "issuer": issuer} {
		if err := validateGoogleURL(raw, kind); err != nil {
			log.Fatal("chase-approve: ", err)
		}
	}
	redir := strings.TrimSpace(*redirect)
	if redir == "" {
		redir = strings.TrimSpace(values["CHASE_APPROVAL_REDIRECT_URL"])
	}
	if redir == "" {
		redir = "http://" + *listen + "/auth/callback"
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	verifier, err := security.NewGoogleOIDCVerifier(ctx, issuer, clientID)
	if err != nil {
		log.Fatal("chase-approve: OIDC discovery failed: ", err)
	}
	srv, err := ownerapproval.NewApprovalServer(ownerapproval.ServerConfig{
		StateDir: stateDir, Plan: plan, OwnerEmail: ownerEmail, OwnerSubject: ownerSub,
		ClientID: clientID, ClientSecret: clientSecret, AuthURL: authURL,
		TokenURL: tokenURL, RedirectURL: redir, Verifier: verifier,
	})
	if err != nil {
		log.Fatal("chase-approve: ", err)
	}
	httpSrv := &http.Server{Addr: *listen, Handler: srv.Handler(), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(shutdownCtx)
	}()
	fmt.Printf("Owner approval URL: http://%s/\n", *listen)
	fmt.Printf("Approval plan digest: %s\n", plan.Digest)
	if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal("chase-approve: ", err)
	}
}
