package host

import (
	"context"
	"crypto/ed25519"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/PithomLabs/miniapp-studio/broker"
	"github.com/PithomLabs/miniapp-studio/dbenv"
	"github.com/PithomLabs/miniapp-studio/kernel/minirun"
	"github.com/PithomLabs/miniapp-studio/kernel/pgstore"
	"github.com/PithomLabs/miniapp-studio/runtime/execa"
	"github.com/PithomLabs/miniapp-studio/runtime/execb"
	"github.com/PithomLabs/miniapp-studio/runtime/fx"
	rtmigrate "github.com/PithomLabs/miniapp-studio/runtime/migrate"
	sdk "github.com/PithomLabs/miniapp-studio/sdk"
	"github.com/PithomLabs/miniapp-studio/sdk/policy"
	tdurable "github.com/PithomLabs/miniapp-studio/t1/durable"
	"github.com/PithomLabs/miniapp-studio/t1/httpbound"
	t1river "github.com/PithomLabs/miniapp-studio/t1/river"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivertype"

	"github.com/pithomlabs/chase/internal/app"
	"github.com/pithomlabs/chase/internal/domain"
	"github.com/pithomlabs/chase/internal/providers"
	"github.com/pithomlabs/chase/internal/security"
	"github.com/pithomlabs/chase/internal/store"
)

type Host struct {
	Cfg           Config
	Pool          *pgxpool.Pool
	MigrationPool *pgxpool.Pool
	KS            *pgstore.Store
	Grants        *fx.GrantStore
	Stores        *minirun.Stores
	Driver        *fx.Driver
	Execb         *execb.Host
	Sweep         *execb.SweepWorker
	Exec          *execa.Executor
	Bundle        *app.Bundle
	Service       *app.Service
	Sessions      *store.SessionStore
	FlowRT        *tdurable.Runtime
	FlowSt        *tdurable.PGStore
	River         *river.Client[pgx.Tx]
	OpsRiver      *river.Client[pgx.Tx]
	HTTP          *httpbound.Server
	Tokens        *security.CoreTokenIssuer
	CoreVerifier  *security.CoreTokenVerifier
	Components    *security.ComponentVerifier
	OIDC          security.OIDCVerifier
	Vault         *security.GmailVault

	// legacyReconciler, when set, overrides the sweep's legacy Gmail
	// reconciler (same-package tests substitute a fake-transport one).
	legacyReconciler *providers.LegacyGmailReconciler

	startedRiver    bool
	startedOpsRiver bool
}

func Build(ctx context.Context, cfg Config) (*Host, error) {
	if strings.TrimSpace(cfg.DatabaseURL) == "" {
		return nil, fmt.Errorf("CHASE_DATABASE_URL required")
	}
	if !cfg.LocalDB && !cfg.SkipStartupMigrations {
		if strings.TrimSpace(cfg.MigrationDatabaseURL) == "" {
			return nil, fmt.Errorf("CHASE_MIGRATION_DATABASE_URL required when CHASE_DB_MODE is not local")
		}
		if strings.TrimSpace(cfg.MigrationDatabaseURL) == strings.TrimSpace(cfg.DatabaseURL) {
			return nil, fmt.Errorf("CHASE_DATABASE_URL and CHASE_MIGRATION_DATABASE_URL must be separate roles/DSNs outside local mode")
		}
	}
	for kind, raw := range map[string]string{
		"issuer": cfg.GoogleIssuer, "auth": cfg.GoogleAuthURL, "token": cfg.GoogleTokenURL,
		"tokeninfo": cfg.GoogleTokenInfoURL, "revoke": cfg.GoogleRevokeURL,
	} {
		if strings.TrimSpace(raw) != "" {
			if err := validateGoogleEndpointURL(raw, kind); err != nil {
				return nil, err
			}
		}
	}
	if strings.TrimSpace(cfg.CoreSigningKey) == "" {
		return nil, fmt.Errorf("CHASE_CORE_SIGNING_KEY required")
	}
	if cfg.TenantID == "" || cfg.OwnerEmail == "" {
		return nil, fmt.Errorf("tenant and owner email required")
	}
	corePriv, err := security.ParseEd25519PrivateKey(cfg.CoreSigningKey)
	if err != nil {
		return nil, fmt.Errorf("CHASE_CORE_SIGNING_KEY: %w", err)
	}
	issuer, err := security.NewCoreTokenIssuer(corePriv, cfg.CoreSigningKID)
	if err != nil {
		return nil, err
	}
	corePubKeys := map[string]ed25519.PublicKey{issuer.KeyID(): issuer.PublicKey()}
	if strings.TrimSpace(cfg.CorePublicKeys) != "" {
		corePubKeys, err = security.ParseCorePublicKeys(cfg.CorePublicKeys)
		if err != nil {
			return nil, fmt.Errorf("CHASE_CORE_PUBLIC_KEYS: %w", err)
		}
	}
	coreVerifier, err := security.NewCoreTokenVerifier(corePubKeys)
	if err != nil {
		return nil, err
	}
	componentKeys := map[string]ed25519.PublicKey{}
	for component, raw := range map[string]string{
		security.ComponentAgent:        cfg.AgentPublicKey,
		security.ComponentProvider:     cfg.ProviderPublicKey,
		security.ComponentNotification: cfg.NotificationPublicKey,
		security.ComponentInference:    cfg.InferencePublicKey,
	} {
		if strings.TrimSpace(raw) == "" {
			continue
		}
		pub, perr := security.ParseEd25519PublicKey(raw)
		if perr != nil {
			return nil, fmt.Errorf("%s public key: %w", component, perr)
		}
		componentKeys[component] = pub
	}
	var componentVerifier *security.ComponentVerifier
	if len(componentKeys) > 0 {
		componentVerifier, err = security.NewComponentVerifier(componentKeys)
		if err != nil {
			return nil, err
		}
	}

	var endpointPolicy dbenv.EndpointPolicy
	if cfg.endpointPolicyForTest != nil {
		endpointPolicy = *cfg.endpointPolicyForTest
	} else if cfg.LocalDB {
		endpointPolicy, err = dbenv.LocalTestPolicy("127.0.0.1", "localhost")
		if err != nil {
			return nil, err
		}
	} else {
		endpointPolicy, err = dbenv.PolicyFromEnv()
		if err != nil {
			return nil, fmt.Errorf("production endpoint policy: %w", err)
		}
	}
	pool, err := dbenv.Pool(ctx, cfg.DatabaseURL, endpointPolicy)
	if err != nil {
		return nil, fmt.Errorf("open pool: %w", err)
	}
	if cfg.SkipStartupMigrations && !cfg.LocalDB {
		// Migrations were applied separately with the migration-owner DSN.
		// The runtime receives only the NOBYPASSRLS application DSN.
		h := &Host{Cfg: cfg, Pool: pool, Tokens: issuer, CoreVerifier: coreVerifier, Components: componentVerifier}
		runtimeKS, kerr := pgstore.OpenWithPool(ctx, pool)
		if kerr != nil {
			h.closePools()
			return nil, fmt.Errorf("runtime kernel store: %w", kerr)
		}
		h.KS = runtimeKS
		if rerr := store.VerifyRuntimeRole(ctx, h.Pool, cfg.LocalDB); rerr != nil {
			h.closePools()
			return nil, rerr
		}
		if werr := h.wire(ctx, endpointPolicy); werr != nil {
			h.closePools()
			return nil, werr
		}
		return h, nil
	}
	migrationURL := strings.TrimSpace(cfg.MigrationDatabaseURL)
	if migrationURL == "" {
		migrationURL = cfg.DatabaseURL
	}
	migrationPool := pool
	if migrationURL != cfg.DatabaseURL {
		migrationPool, err = dbenv.Pool(ctx, migrationURL, endpointPolicy)
		if err != nil {
			pool.Close()
			return nil, fmt.Errorf("open migration pool: %w", err)
		}
	}
	h := &Host{Cfg: cfg, Pool: pool, MigrationPool: migrationPool, Tokens: issuer, CoreVerifier: coreVerifier, Components: componentVerifier}
	if err := h.migrate(ctx, endpointPolicy, migrationPool, migrationURL); err != nil {
		h.closePools()
		return nil, err
	}
	if err := store.VerifyRuntimeRole(ctx, h.Pool, cfg.LocalDB); err != nil {
		h.closePools()
		return nil, err
	}
	if err := h.wire(ctx, endpointPolicy); err != nil {
		h.closePools()
		return nil, err
	}
	return h, nil
}

// deliveryBinding derives the validated sender/provider binding for
// the configured send mode. Every approval-payload derivation uses
// it, so changing sender, provider, mode, or adapter version after
// approval invalidates the approval digest.
func (h *Host) deliveryBinding() domain.DeliveryBinding {
	switch h.Cfg.GmailSendMode {
	case "resend":
		return domain.DeliveryBinding{
			From: h.Cfg.DeliveryFrom, Provider: "resend", Mode: "resend",
			ProviderVersion: providers.ResendAdapterVersion,
		}
	case "local":
		return domain.DeliveryBinding{
			From: "chase@chase.local", Provider: "local", Mode: "local",
			ProviderVersion: providers.LocalAdapterVersion,
		}
	case "option-a":
		return domain.DeliveryBinding{
			From: h.Cfg.OwnerEmail, Provider: "gmail", Mode: "option-a",
			ProviderVersion: providers.GmailAdapterVersion,
		}
	default:
		return domain.DeliveryBinding{
			From: "chase@chase.local", Provider: "local", Mode: h.Cfg.GmailSendMode,
			ProviderVersion: providers.LocalAdapterVersion,
		}
	}
}

func (h *Host) migrate(ctx context.Context, endpointPolicy dbenv.EndpointPolicy, migrationPool *pgxpool.Pool, migrationURL string) error {
	ks, err := pgstore.OpenWithPool(ctx, migrationPool)
	if err != nil {
		return fmt.Errorf("kernel store: %w", err)
	}
	if err := ks.Migrate(ctx); err != nil {
		return fmt.Errorf("kernel migrate: %w", err)
	}
	reg, err := rtmigrate.NewRegistry([]rtmigrate.ModuleFS{
		{Module: "fx", FS: fx.MigrationFiles(), Dir: "migrations"},
		{Module: "execa", FS: execa.MigrationFiles(), Dir: "migrations"},
		{Module: "execb", FS: execb.MigrationFiles(), Dir: "migrations"},
	})
	if err != nil {
		return fmt.Errorf("runtime migration registry: %w", err)
	}
	if _, err := rtmigrate.Migrate(ctx, migrationPool, reg); err != nil {
		return fmt.Errorf("runtime migrate: %w", err)
	}
	if _, err := tdurable.MigrateUp(ctx, migrationPool); err != nil {
		return fmt.Errorf("durable migrate: %w", err)
	}
	if _, err := t1river.MigrateUp(ctx, migrationPool); err != nil {
		return fmt.Errorf("river migrate: %w", err)
	}
	if err := h.ensureMigratePrerequisites(ctx, migrationPool, migrationURL, endpointPolicy); err != nil {
		return err
	}
	if err := broker.Migrate(ctx, migrationURL, endpointPolicy); err != nil {
		return fmt.Errorf("broker migrate: %w", err)
	}
	if err := store.Migrate(ctx, migrationURL, endpointPolicy); err != nil {
		return fmt.Errorf("chase migrate: %w", err)
	}
	runtimeKS, err := pgstore.OpenWithPool(ctx, h.Pool)
	if err != nil {
		return fmt.Errorf("runtime kernel store: %w", err)
	}
	h.KS = runtimeKS
	return nil
}

func (h *Host) closePools() {
	if h.MigrationPool != nil && h.MigrationPool != h.Pool {
		h.MigrationPool.Close()
	}
	if h.Pool != nil {
		h.Pool.Close()
	}
}

func (h *Host) wire(ctx context.Context, endpointPolicy dbenv.EndpointPolicy) error {
	grants, err := fx.NewGrantStore(h.Pool)
	if err != nil {
		return err
	}
	h.Grants = grants
	stores := &minirun.Stores{
		Idempotency: h.KS.Idempotency(), Journal: h.KS.Journal(),
		Receipts: h.KS.Receipts(), Audit: h.KS.Sink(),
		Authz: grants, Atomic: h.KS, Lifecycle: h.KS,
	}
	h.Stores = stores
	driver, err := fx.NewDriver(stores, h.Pool, grants, policy.Default(), fx.DefaultRetryPolicy())
	if err != nil {
		return fmt.Errorf("fx driver: %w", err)
	}
	h.Driver = driver
	host, err := execb.NewGovernedHost(driver, h.Pool, h.KS.Idempotency(), policy.Default())
	if err != nil {
		return fmt.Errorf("execb host: %w", err)
	}
	h.Execb = host

	// Durable Flow runtime used by the approval/send path.
	dstore, err := tdurable.NewPGStore(h.Pool)
	if err != nil {
		return err
	}
	h.FlowSt = dstore
	flowClaimTTL := h.Cfg.FlowClaimTTL
	if flowClaimTTL <= 0 {
		flowClaimTTL = 5 * time.Second
	}
	var fencedRiverClient *river.Client[pgx.Tx]
	flowRT, err := tdurable.NewRuntime(tdurable.Config{
		Store: dstore, Claims: h.KS.Idempotency(), Audit: h.KS.Sink(),
		Receipts: h.KS.Receipts(), ClaimTTL: flowClaimTTL,
		EnqueueResume: func(ctx context.Context, tenant, id string) error {
			if fencedRiverClient == nil {
				return fmt.Errorf("flow resume client not initialized")
			}
			return host.EnqueueResumeFor(fencedRiverClient)(ctx, tenant, id)
		},
	})
	if err != nil {
		return err
	}
	h.FlowRT = flowRT
	host.BindFlowRuntime(flowRT, dstore, h.KS.Sink())

	svc := app.NewService()
	svc.Clock = func() time.Time { return time.Now().UTC() }
	svc.SyncGmail = h.SyncGmail
	svc.FetchGmail = func(ctx context.Context, tenantID, clientID, invoiceID string) (int, error) {
		if _, err := h.SyncGmail(ctx, tenantID); err != nil {
			return 0, err
		}
		var n int
		if err := store.InTenantReadTx(ctx, h.Pool, tenantID, func(db store.DB) error {
			msgs, err := store.ListGmailMessagesForCase(ctx, db, tenantID, clientID, invoiceID, 25)
			if err != nil {
				return err
			}
			n = len(msgs)
			return nil
		}); err != nil {
			return 0, err
		}
		return n, nil
	}
	svc.GmailSendEnabled = h.Cfg.GmailSendMode == "local" || h.Cfg.GmailSendMode == "resend"
	svc.Delivery = h.deliveryBinding()
	tokenFor := func(audience, subject string) providers.TokenResolver {
		return func(ctx context.Context, tenant, operation string) (string, error) {
			if tenant == "" {
				return "", fmt.Errorf("Core token tenant required")
			}
			if operation == "" {
				return "", fmt.Errorf("Core token operation required")
			}
			return h.Tokens.Sign(security.CoreTokenClaims{
				Audience: audience, Subject: subject, Tenant: tenant,
				Operations: []string{operation},
				ExpiresAt:  time.Now().Add(2 * time.Minute).Unix(),
			})
		}
	}
	if h.Cfg.ProviderWorkerURL != "" {
		conn, err := fx.NewConn(&http.Client{Timeout: 20 * time.Second}, h.Cfg.ProviderWorkerURL, 2<<20)
		if err != nil {
			return fmt.Errorf("provider worker conn: %w", err)
		}
		svc.Providers = providers.NewProviderClient(conn,
			tokenFor(security.AudienceProviderWorker, security.ComponentProvider))
	}
	if h.Cfg.NotificationWorkerURL != "" {
		conn, err := fx.NewConn(&http.Client{Timeout: 15 * time.Second}, h.Cfg.NotificationWorkerURL, 2<<20)
		if err != nil {
			return fmt.Errorf("notification worker conn: %w", err)
		}
		svc.Notifications = providers.NewNotificationClient(conn,
			tokenFor(security.AudienceNotification, security.ComponentNotification))
	}
	if h.Cfg.InferenceWorkerURL != "" {
		conn, err := fx.NewConn(&http.Client{Timeout: 45 * time.Second}, h.Cfg.InferenceWorkerURL, 2<<20)
		if err != nil {
			return fmt.Errorf("inference worker conn: %w", err)
		}
		svc.Inference = providers.NewInferenceClient(conn,
			tokenFor(security.AudienceInference, security.ComponentInference))
	}
	h.Service = svc
	bundle, err := app.Build(svc)
	if err != nil {
		return err
	}
	h.Bundle = bundle

	// Durable approval Flow and its human approval binding.
	if err := execb.BindFlow(host, bundle.App, execb.FlowBinding[app.GmailSendInput, app.GmailSendOutput]{
		Ref: bundle.GmailSendFlowRef, Spec: bundle.GmailSendFlowSpec,
		Manifest: bundle.GmailSendFlowManifest, Handler: bundle.GmailSendFlowHandler,
	}); err != nil {
		return fmt.Errorf("bind approval flow: %w", err)
	}
	if err := execb.BindApproval(host, app.OpGmailSendFlow, execb.ApprovalBinding[app.GmailSendInput, app.ApprovalDecision, app.ApprovalView]{
		Name: app.ApprovalSignalName, Permission: app.PermApprovalDecide,
		Binder: app.BindApproval, Expiry: 24 * time.Hour,
	}); err != nil {
		return fmt.Errorf("bind approval signal: %w", err)
	}

	// EmailDelivery capability: one provider-neutral mutating effect.
	// Resend executes only in the Notification Worker; local mode
	// uses the in-process fake adapter. Gmail is never a customer
	// send adapter (legacy reconciliation + corpus fixture only).
	var emailAdapter providers.EmailAdapter
	capConnBase := h.Cfg.GmailBaseURL
	if h.Cfg.GmailSendMode == "resend" {
		emailAdapter = providers.NewResendEmailAdapter(svc.Notifications)
		capConnBase = h.Cfg.NotificationWorkerURL
	} else {
		emailAdapter = providers.NewLocalEmailAdapter()
	}
	if capConnBase == "" {
		capConnBase = "https://gmail.googleapis.com"
	}
	capConn, err := fx.NewConn(&http.Client{Timeout: 15 * time.Second}, capConnBase, 2<<20)
	if err != nil {
		return fmt.Errorf("emaildelivery conn: %w", err)
	}
	emailCap := providers.NewEmailDeliveryCapability(emailAdapter)
	emailCap.UnknownRecorder = h.recordDeliveryUnknown
	emailCap.NotAppliedRecorder = h.recordDeliveryNotApplied
	emailCap.AppliedAttemptRecorder = h.recordDeliveryProviderApplied
	emailCap.FirstAttemptAt = h.deliveryFirstAttemptAt
	emailCap.RecordInitiated = h.recordDeliveryInitiated
	emailCap.ProviderIDFor = h.deliveryProviderIDFor
	emailCap.Log = func(msg string, args ...any) { slog.Info(msg, args...) }
	if err := execb.BindCapability(host, emailCap,
		app.EmailDeliveryDeclaration(h.Cfg.GmailSendMode), capConn); err != nil {
		return fmt.Errorf("bind emaildelivery capability: %w", err)
	}

	// River client for starting/running approval Flows.
	fw, err := execb.NewFlowWorker(host, h.Pool)
	if err != nil {
		return fmt.Errorf("flow worker: %w", err)
	}
	rrw := &t1river.ResumeWorker{Runtime: host.DurableRuntimeForRiver()}
	fencing, err := t1river.NewFencingMiddleware(t1river.FencingConfig{
		Auth: chaseTenantAuth{pool: h.Pool}, Claims: h.KS.Idempotency(), LeaseTTL: 5 * time.Second,
	})
	if err != nil {
		return fmt.Errorf("river fencing: %w", err)
	}
	workers := river.NewWorkers()
	river.AddWorker(workers, fw)
	river.AddWorker(workers, rrw)
	riverClient, err := river.NewClient(riverpgxv5.New(h.Pool), &river.Config{
		Queues: map[string]river.QueueConfig{
			"default":          {MaxWorkers: 2},
			execa.QueueFlows:   {MaxWorkers: 2},
			execb.QueueResumes: {MaxWorkers: 2},
		},
		Workers:    workers,
		Middleware: []rivertype.Middleware{fencing},
	})
	if err != nil {
		return fmt.Errorf("river client: %w", err)
	}
	h.River = riverClient
	fencedRiverClient = riverClient
	host.BindRiverClient(riverClient)
	host.BindGrants(grants)

	// Unfenced operations client: the framework sweep job is tenantless by
	// design and must not pass through the per-job tenant fencing middleware.
	sweepWorker, err := execb.NewSweepWorker(host, riverClient)
	if err != nil {
		return fmt.Errorf("sweep worker: %w", err)
	}
	opsWorkers := river.NewWorkers()
	river.AddWorker(opsWorkers, sweepWorker)
	river.AddWorker(opsWorkers, &gmailAttemptSweepWorker{h: h})
	opsClient, err := river.NewClient(riverpgxv5.New(h.Pool), &river.Config{
		Queues: map[string]river.QueueConfig{
			gmailAttemptSweepQueue: {MaxWorkers: 1},
			execb.QueueSweep:       {MaxWorkers: 1},
		},
		Workers: opsWorkers,
	})
	if err != nil {
		return fmt.Errorf("ops river client: %w", err)
	}
	opsClient.PeriodicJobs().Add(execb.SweepPeriodicJob(river.PeriodicInterval(execb.SweepInterval)))
	opsClient.PeriodicJobs().Add(river.NewPeriodicJob(river.PeriodicInterval(30*time.Second),
		func() (river.JobArgs, *river.InsertOpts) {
			return gmailAttemptSweepArgs{}, &river.InsertOpts{Queue: gmailAttemptSweepQueue}
		}, &river.PeriodicJobOpts{ID: "gmail-attempt-sweep"}))
	h.OpsRiver = opsClient
	h.Sweep = sweepWorker

	ex, err := execa.New(execa.Config{
		Pool: h.Pool, Pol: policy.Default(), Auth: grants, App: bundle.App, River: riverClient,
		Deliver: func(tx pgx.Tx, tenant, principal string) sdk.DeliverHook {
			return host.DeliverHookFor(tx, riverClient, tenant, principal)
		},
	})
	if err != nil {
		return fmt.Errorf("execa: %w", err)
	}
	h.Exec = ex
	if err := execa.BindFlow(ex, bundle.GmailSendFlowRef, bundle.GmailSendFlowSpec); err != nil {
		return fmt.Errorf("bind flow start target: %w", err)
	}
	host.BindCommander(ex)

	def, err := host.DefinitionFor(app.OpGmailSendFlow)
	if err != nil {
		return fmt.Errorf("flow definition: %w", err)
	}
	if err := flowRT.Register(def); err != nil {
		return fmt.Errorf("flow register: %w", err)
	}

	h.Sessions = store.NewSessionStore(h.Pool)
	h.OIDC = h.Cfg.OIDCVerifier
	if h.OIDC == nil && h.Cfg.GoogleClientID != "" {
		v, verr := security.NewGoogleOIDCVerifier(ctx, h.Cfg.GoogleIssuer, h.Cfg.GoogleClientID)
		if verr != nil {
			return fmt.Errorf("OIDC verifier: %w", verr)
		}
		h.OIDC = v
	}
	if h.Cfg.GmailKey != "" {
		key, kerr := security.ParseKey(h.Cfg.GmailKey)
		if kerr != nil {
			return fmt.Errorf("gmail key: %w", kerr)
		}
		vault, verr := security.NewGmailVault(h.Cfg.GmailKeyVersion, map[string][]byte{h.Cfg.GmailKeyVersion: key})
		if verr != nil {
			return fmt.Errorf("gmail vault: %w", verr)
		}
		h.Vault = vault
	}
	// Send-mode allowlist: option-a (direct Gmail customer sends) is
	// removed. Gmail OAuth remains only for reading correspondence,
	// legacy reconciliation, and corpus fixture generation.
	switch h.Cfg.GmailSendMode {
	case "", "resend", "local", "disabled": // empty normalizes to disabled
	default:
		return fmt.Errorf("CHASE_GMAIL_SEND_MODE %q is not a supported send mode (use resend, local, or disabled)", h.Cfg.GmailSendMode)
	}
	if h.Cfg.GmailSendMode == "resend" {
		if strings.TrimSpace(h.Cfg.DeliveryFrom) == "" {
			return fmt.Errorf("CHASE_GMAIL_SEND_MODE=resend requires CHASE_DELIVERY_FROM")
		}
		if strings.TrimSpace(h.Cfg.NotificationWorkerURL) == "" {
			return fmt.Errorf("CHASE_GMAIL_SEND_MODE=resend requires CHASE_NOTIFICATION_WORKER_URL")
		}
	}
	h.HTTP = httpbound.NewServer(httpbound.Config{
		ReadTimeout: 15 * time.Second, WriteTimeout: 60 * time.Second,
		IdleTimeout: 60 * time.Second, MaxBodyBytes: 2 << 20,
	})
	h.registerRoutes()
	return nil
}

// chaseTenantAuth verifies River job tenants against CHASE's tenant table.
type chaseTenantAuth struct{ pool *pgxpool.Pool }

func (a chaseTenantAuth) VerifyTenant(ctx context.Context, tenantID string) error {
	var ok bool
	if err := a.pool.QueryRow(ctx, `SELECT chase_tenant_exists($1)`, tenantID).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return t1river.ErrTenantUnknown
	}
	return nil
}

func (h *Host) StartRiver(ctx context.Context) error {
	if h.OpsRiver != nil && !h.startedOpsRiver {
		if err := h.OpsRiver.Start(ctx); err != nil {
			return err
		}
		h.startedOpsRiver = true
	}
	if h.River != nil && !h.startedRiver {
		if err := h.River.Start(ctx); err != nil {
			if h.OpsRiver != nil && h.startedOpsRiver {
				_ = h.OpsRiver.Stop(context.Background())
				h.startedOpsRiver = false
			}
			return err
		}
		h.startedRiver = true
	}
	return nil
}

func (h *Host) Close() {
	if h.River != nil && h.startedRiver {
		_ = h.River.Stop(context.Background())
		h.startedRiver = false
	}
	if h.OpsRiver != nil && h.startedOpsRiver {
		_ = h.OpsRiver.Stop(context.Background())
		h.startedOpsRiver = false
	}
	h.closePools()
}

func (h *Host) Run(ctx context.Context) error {
	if err := h.StartRiver(ctx); err != nil {
		return err
	}
	return h.HTTP.ListenAndServe(h.Cfg.HTTPAddr)
}
