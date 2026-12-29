package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/PithomLabs/miniapp-studio/flowtranslate"
	"github.com/PithomLabs/miniapp-studio/runtime/execa"
	sdk "github.com/PithomLabs/miniapp-studio/sdk"

	"github.com/pithomlabs/chase/internal/domain"
	"github.com/pithomlabs/chase/internal/store"
)

// Bundle holds the SDK registrations and the typed handler values needed by
// runtime/execa and runtime/execb host wiring.
type Bundle struct {
	App     *sdk.App
	Service *Service

	DashboardOp         execa.QueryOp[DashboardInput, domain.DashboardState]
	ProposalGetOp       execa.QueryOp[ProposalInput, domain.Proposal]
	RunRequestOp        execa.CommandOp[RunRequestInput, RunRequestOutput]
	SubmitProposalOp    execa.CommandOp[ProposalSubmitInput, ProposalSubmitOutput]
	PersistProposalOp   execa.CommandOp[ProposalPersistInput, ProposalSubmitOutput]
	StartApprovalFlowOp execa.CommandOp[StartApprovalFlowInput, StartApprovalFlowOutput]
	DecideApprovalOp    execa.CommandOp[ApprovalDecisionInput, ApprovalDecisionOutput]
	EscalateOp          execa.CommandOp[EscalationInput, EscalationOutput]
	GmailSyncOp         execa.CommandOp[GmailSyncInput, GmailSyncOutput]
	GmailBindThreadOp   execa.CommandOp[GmailBindThreadInput, GmailBindThreadOutput]
	StripeCheckoutOp    execa.CommandOp[StripeCheckoutInput, StripeCheckoutOutput]

	GmailSendFlowRef      sdk.AsyncOperationRef[GmailSendInput]
	GmailSendFlowSpec     sdk.Spec[GmailSendInput]
	GmailSendFlowManifest flowtranslate.Manifest
	GmailSendFlowHandler  func(sdk.Run, GmailSendInput) (GmailSendOutput, error)
}

// Build creates the CHASE app registrations. The package-level flow service is
// injected for the durable Flow handler, which must be a package-level function
// for the flow translator.
func Build(svc *Service) (*Bundle, error) {
	if svc == nil {
		svc = NewService()
	}
	b := &Bundle{App: sdk.New(AppName), Service: svc}

	// --- Queries ---
	dashSpec := sdk.Spec[DashboardInput]{
		Permission: PermDashboard,
		LogicalKey: func(in DashboardInput) string { return "dashboard:" + in.InvoiceID },
	}
	b.DashboardOp = execa.QueryOp[DashboardInput, domain.DashboardState]{
		Ref: sdk.Query[DashboardInput, domain.DashboardState](b.App, OpDashboardGet, dashSpec,
			func(ctx sdk.Reader, in DashboardInput) (domain.DashboardState, error) {
				tenant := ctx.Identity().Tenant
				return svc.Dashboard(ctx.Context(), store.FromSDKRead(ctx.DB()), tenant, in.InvoiceID)
			}),
		Spec: dashSpec,
		Handler: func(ctx sdk.Reader, in DashboardInput) (domain.DashboardState, error) {
			tenant := ctx.Identity().Tenant
			return svc.Dashboard(ctx.Context(), store.FromSDKRead(ctx.DB()), tenant, in.InvoiceID)
		},
	}

	propSpec := sdk.Spec[ProposalInput]{
		Permission: PermDashboard,
		LogicalKey: func(in ProposalInput) string { return "proposal:" + in.InvoiceID },
	}
	b.ProposalGetOp = execa.QueryOp[ProposalInput, domain.Proposal]{
		Ref: sdk.Query[ProposalInput, domain.Proposal](b.App, OpProposalGet, propSpec,
			func(ctx sdk.Reader, in ProposalInput) (domain.Proposal, error) {
				p, err := store.LatestProposalForInvoice(ctx.Context(), store.FromSDKRead(ctx.DB()), ctx.Identity().Tenant, in.InvoiceID)
				if err != nil {
					return domain.Proposal{}, err
				}
				if p == nil {
					return domain.Proposal{}, store.ErrNotFound
				}
				return *p, nil
			}),
		Spec: propSpec,
		Handler: func(ctx sdk.Reader, in ProposalInput) (domain.Proposal, error) {
			p, err := store.LatestProposalForInvoice(ctx.Context(), store.FromSDKRead(ctx.DB()), ctx.Identity().Tenant, in.InvoiceID)
			if err != nil {
				return domain.Proposal{}, err
			}
			if p == nil {
				return domain.Proposal{}, store.ErrNotFound
			}
			return *p, nil
		},
	}

	// --- Commands ---
	runSpec := sdk.Spec[RunRequestInput]{
		Permission: PermRunRequest,
		LogicalKey: func(in RunRequestInput) string {
			return "run:" + strings.TrimSpace(in.InvoiceID) + ":" + strings.TrimSpace(in.RequestID)
		},
		KeyedBy: func(in RunRequestInput) sdk.Aggregate {
			return sdk.Aggregate{Type: "invoice", ID: strings.TrimSpace(in.InvoiceID)}
		},
	}
	validateRunRequest := func(in RunRequestInput) error {
		if strings.TrimSpace(in.InvoiceID) == "" || strings.TrimSpace(in.RequestID) == "" {
			return fmt.Errorf("invoice_id and request_id required")
		}
		return nil
	}
	b.RunRequestOp = execa.CommandOp[RunRequestInput, RunRequestOutput]{
		Ref: sdk.Command[RunRequestInput, RunRequestOutput](b.App, OpRunRequest, runSpec,
			func(ctx sdk.Writer, in RunRequestInput) (RunRequestOutput, error) {
				if err := validateRunRequest(in); err != nil {
					return RunRequestOutput{}, err
				}
				db := store.FromSDKWrite(ctx.DB())
				return svc.RequestRun(ctx.Context(), db, db, ctx.Identity().Tenant, in.InvoiceID)
			}),
		Spec: runSpec,
		Handler: func(ctx sdk.Writer, in RunRequestInput) (RunRequestOutput, error) {
			if err := validateRunRequest(in); err != nil {
				return RunRequestOutput{}, err
			}
			db := store.FromSDKWrite(ctx.DB())
			return svc.RequestRun(ctx.Context(), db, db, ctx.Identity().Tenant, in.InvoiceID)
		},
	}

	submitSpec := sdk.Spec[ProposalSubmitInput]{
		Permission: PermProposalSubmit,
		LogicalKey: func(in ProposalSubmitInput) string { return "proposal:" + in.RunID },
	}
	submitHandler := func(ctx sdk.Writer, in ProposalSubmitInput) (ProposalSubmitOutput, error) {
		db := store.FromSDKWrite(ctx.DB())
		tenant := ctx.Identity().Tenant
		out, err := svc.SubmitProposal(ctx.Context(), db, db, tenant, in.RunID, in.Proposal)
		if err != nil {
			return ProposalSubmitOutput{}, err
		}
		if out.AlreadyRecorded && out.ExecRef != "" {
			return out, nil
		}
		execRef, err := sdk.Start(ctx, "start_approval_flow", b.GmailSendFlowRef, out.SendInput)
		if err != nil {
			return ProposalSubmitOutput{}, err
		}
		if err := store.SetApprovalFlowExecRef(ctx.Context(), db, tenant, out.ApprovalID, execRef); err != nil {
			return ProposalSubmitOutput{}, err
		}
		out.ExecRef = execRef
		return out, nil
	}
	b.SubmitProposalOp = execa.CommandOp[ProposalSubmitInput, ProposalSubmitOutput]{
		Ref:  sdk.Command[ProposalSubmitInput, ProposalSubmitOutput](b.App, OpProposalSubmit, submitSpec, submitHandler),
		Spec: submitSpec, Handler: submitHandler,
	}

	persistSpec := sdk.Spec[ProposalPersistInput]{
		Permission: PermProposalSubmit,
		LogicalKey: func(in ProposalPersistInput) string { return "proposal-persist:" + in.RunID },
	}
	persistHandler := func(ctx sdk.Writer, in ProposalPersistInput) (ProposalSubmitOutput, error) {
		db := store.FromSDKWrite(ctx.DB())
		tenant := ctx.Identity().Tenant
		return svc.PersistProposal(ctx.Context(), db, tenant, in.RunID, in.Prepared)
	}
	b.PersistProposalOp = execa.CommandOp[ProposalPersistInput, ProposalSubmitOutput]{
		Ref:  sdk.Command[ProposalPersistInput, ProposalSubmitOutput](b.App, OpProposalPersist, persistSpec, persistHandler),
		Spec: persistSpec, Handler: persistHandler,
	}

	startFlowSpec := sdk.Spec[StartApprovalFlowInput]{
		Permission: PermProposalSubmit,
		LogicalKey: func(in StartApprovalFlowInput) string { return "approval-flow:" + in.ApprovalID },
	}
	startFlowHandler := func(ctx sdk.Writer, in StartApprovalFlowInput) (StartApprovalFlowOutput, error) {
		db := store.FromSDKWrite(ctx.DB())
		tenant := ctx.Identity().Tenant
		approval, err := store.GetApproval(ctx.Context(), db, tenant, in.ApprovalID)
		if err != nil {
			return StartApprovalFlowOutput{}, wrapProposalStage("flow_ref_persist", err)
		}
		if approval != nil && approval.FlowExecRef != "" {
			return StartApprovalFlowOutput{ExecRef: approval.FlowExecRef, AlreadyStarted: true}, nil
		}
		execRef, err := sdk.Start(ctx, "start_approval_flow", b.GmailSendFlowRef, in.SendInput)
		if err != nil {
			return StartApprovalFlowOutput{}, wrapProposalStage("flow_start", err)
		}
		if err := store.SetApprovalFlowExecRef(ctx.Context(), db, tenant, in.ApprovalID, execRef); err != nil {
			return StartApprovalFlowOutput{}, wrapProposalStage("flow_ref_persist", err)
		}
		return StartApprovalFlowOutput{ExecRef: execRef}, nil
	}
	b.StartApprovalFlowOp = execa.CommandOp[StartApprovalFlowInput, StartApprovalFlowOutput]{
		Ref:  sdk.Command[StartApprovalFlowInput, StartApprovalFlowOutput](b.App, OpApprovalFlowStart, startFlowSpec, startFlowHandler),
		Spec: startFlowSpec, Handler: startFlowHandler,
	}

	decideSpec := sdk.Spec[ApprovalDecisionInput]{
		Permission: PermApprovalDecide,
		LogicalKey: func(in ApprovalDecisionInput) string { return "decision:" + in.ApprovalID },
	}
	decideHandler := func(ctx sdk.Writer, in ApprovalDecisionInput) (ApprovalDecisionOutput, error) {
		db := store.FromSDKWrite(ctx.DB())
		tenant := ctx.Identity().Tenant
		approval, err := store.GetApproval(ctx.Context(), db, tenant, in.ApprovalID)
		if err != nil {
			return ApprovalDecisionOutput{}, err
		}
		if approval == nil {
			return ApprovalDecisionOutput{}, store.ErrNotFound
		}
		switch in.Decision {
		case "approve":
			if !svc.GmailSendEnabled {
				return ApprovalDecisionOutput{}, fmt.Errorf("Gmail sending is disabled pending Owner Gmail Option A/B decision")
			}
			if in.PayloadDigest != "" && in.PayloadDigest != approval.PayloadDigest {
				return ApprovalDecisionOutput{}, domain.ErrApprovalPayloadChanged
			}
			if err := svc.validateCurrentApproval(ctx.Context(), db, tenant, approval); err != nil {
				return ApprovalDecisionOutput{}, err
			}
			if approval.FlowExecRef == "" {
				return ApprovalDecisionOutput{}, fmt.Errorf("approval has no flow execution reference")
			}
			if err := sdk.Deliver(ctx, approval.FlowExecRef, "deliver_approval",
				sdk.Signal[ApprovalDecision]{Name: ApprovalSignalName},
				ApprovalDecision{Decision: "approve", Owner: ctx.Identity().Principal,
					PayloadDigest: approval.PayloadDigest}); err != nil {
				return ApprovalDecisionOutput{}, err
			}
			return ApprovalDecisionOutput{ApprovalID: approval.ID, Status: "delivered"}, nil
		case "reject":
			if err := store.SetApprovalStatus(ctx.Context(), db, tenant, approval.ID, domain.ApprovalRejected); err != nil {
				return ApprovalDecisionOutput{}, err
			}
			if err := store.SetProposalStatus(ctx.Context(), db, tenant, approval.ProposalID, domain.ProposalRejected); err != nil {
				return ApprovalDecisionOutput{}, err
			}
			return ApprovalDecisionOutput{ApprovalID: approval.ID, Status: "rejected"}, nil
		case "escalate":
			if _, err := svc.Escalate(ctx.Context(), db, tenant, in.InvoiceID, in.Reason); err != nil {
				return ApprovalDecisionOutput{}, err
			}
			return ApprovalDecisionOutput{ApprovalID: approval.ID, Status: "paused"}, nil
		default:
			return ApprovalDecisionOutput{}, ErrInvalidDecision
		}
	}
	b.DecideApprovalOp = execa.CommandOp[ApprovalDecisionInput, ApprovalDecisionOutput]{
		Ref:  sdk.Command[ApprovalDecisionInput, ApprovalDecisionOutput](b.App, OpApprovalDecide, decideSpec, decideHandler),
		Spec: decideSpec, Handler: decideHandler,
	}

	escSpec := sdk.Spec[EscalationInput]{
		Permission: PermEscalate,
		LogicalKey: func(in EscalationInput) string { return "escalate:" + in.InvoiceID },
	}
	escHandler := func(ctx sdk.Writer, in EscalationInput) (EscalationOutput, error) {
		db := store.FromSDKWrite(ctx.DB())
		inv, err := svc.Escalate(ctx.Context(), db, ctx.Identity().Tenant, in.InvoiceID, in.Reason)
		if err != nil {
			return EscalationOutput{}, err
		}
		return EscalationOutput{InvoiceID: inv.ID, CollectionState: inv.CollectionState, PauseReason: inv.PauseReason}, nil
	}
	b.EscalateOp = execa.CommandOp[EscalationInput, EscalationOutput]{
		Ref:  sdk.Command[EscalationInput, EscalationOutput](b.App, OpEscalate, escSpec, escHandler),
		Spec: escSpec, Handler: escHandler,
	}

	syncSpec := sdk.Spec[GmailSyncInput]{
		Permission: PermGmailSync,
		LogicalKey: func(in GmailSyncInput) string {
			return "gmail-sync:" + strings.TrimSpace(in.SyncID)
		},
	}
	syncHandler := func(ctx sdk.Writer, in GmailSyncInput) (GmailSyncOutput, error) {
		if strings.TrimSpace(in.SyncID) == "" {
			return GmailSyncOutput{}, fmt.Errorf("sync_id required")
		}
		if svc.SyncGmail == nil {
			return GmailSyncOutput{}, fmt.Errorf("Gmail sync unavailable")
		}
		n, err := svc.SyncGmail(ctx.Context(), ctx.Identity().Tenant)
		if err != nil {
			return GmailSyncOutput{}, err
		}
		return GmailSyncOutput{Fetched: n}, nil
	}
	b.GmailSyncOp = execa.CommandOp[GmailSyncInput, GmailSyncOutput]{
		Ref:  sdk.Command[GmailSyncInput, GmailSyncOutput](b.App, OpGmailSync, syncSpec, syncHandler),
		Spec: syncSpec, Handler: syncHandler,
	}

	bindSpec := sdk.Spec[GmailBindThreadInput]{
		Permission: PermGmailBind,
		LogicalKey: func(in GmailBindThreadInput) string {
			return "gmail-bind:" + in.ThreadID + ":" + in.InvoiceID
		},
	}
	bindHandler := func(ctx sdk.Writer, in GmailBindThreadInput) (GmailBindThreadOutput, error) {
		db := store.FromSDKWrite(ctx.DB())
		return svc.BindGmailThread(ctx.Context(), db, ctx.Identity().Tenant, ctx.Identity().Principal, in.ThreadID, in.InvoiceID)
	}
	b.GmailBindThreadOp = execa.CommandOp[GmailBindThreadInput, GmailBindThreadOutput]{
		Ref:  sdk.Command[GmailBindThreadInput, GmailBindThreadOutput](b.App, OpGmailBindThread, bindSpec, bindHandler),
		Spec: bindSpec, Handler: bindHandler,
	}

	stripeSpec := sdk.Spec[StripeCheckoutInput]{
		Permission: PermStripeCheckout,
		LogicalKey: func(in StripeCheckoutInput) string {
			return "chase-saas-subscription:" + strings.TrimSpace(in.CheckoutID)
		},
	}
	stripeHandler := func(ctx sdk.Writer, in StripeCheckoutInput) (StripeCheckoutOutput, error) {
		if strings.TrimSpace(in.CheckoutID) == "" {
			return StripeCheckoutOutput{}, fmt.Errorf("checkout_id required")
		}
		db := store.FromSDKWrite(ctx.DB())
		tenantID := ctx.Identity().Tenant
		tenant, err := store.GetTenant(ctx.Context(), db, tenantID)
		if err != nil {
			return StripeCheckoutOutput{}, err
		}
		if in.Plan != "" && in.Plan != "standard" {
			return StripeCheckoutOutput{}, fmt.Errorf("unsupported CHASE subscription plan %q", in.Plan)
		}
		out, err := svc.StripeCheckout(ctx.Context(), tenantID, tenant.OwnerEmail, "standard")
		if err != nil {
			return StripeCheckoutOutput{}, err
		}
		if err := store.UpsertStripeCheckout(ctx.Context(), db, out.SessionID, tenantID, "standard", "", ""); err != nil {
			return StripeCheckoutOutput{}, err
		}
		if err := store.AddAudit(ctx.Context(), db, tenantID, "chase-core", "stripe.checkout.created", out.SessionID,
			map[string]any{"plan": "standard"}); err != nil {
			return StripeCheckoutOutput{}, err
		}
		return out, nil
	}
	b.StripeCheckoutOp = execa.CommandOp[StripeCheckoutInput, StripeCheckoutOutput]{
		Ref:  sdk.Command[StripeCheckoutInput, StripeCheckoutOutput](b.App, OpStripeCheckout, stripeSpec, stripeHandler),
		Spec: stripeSpec, Handler: stripeHandler,
	}

	// --- Flow ---
	b.GmailSendFlowSpec, b.GmailSendFlowRef = registerApprovalFlow(b.App)
	b.GmailSendFlowHandler = chaseApprovalFlowHandler
	b.GmailSendFlowManifest = chaseFlowManifest()
	return b, nil
}

func (s *Service) validateCurrentApproval(ctx context.Context, q store.Queryer, tenantID string, approval *domain.Approval) error {
	if approval == nil {
		return store.ErrNotFound
	}
	proposal, err := store.GetProposal(ctx, q, tenantID, approval.ProposalID)
	if err != nil {
		return err
	}
	inv, err := store.GetInvoice(ctx, q, tenantID, proposal.InvoiceID)
	if err != nil {
		return err
	}
	client, err := store.GetClient(ctx, q, tenantID, inv.ClientID)
	if err != nil {
		return err
	}
	payload := s.buildApprovalPayload(tenantID, approval.Owner, inv, client,
		proposal.Action, proposal.Subject, proposal.Body, proposal.ID,
		approval.InReplyTo, approval.References)
	return domain.ValidateApprovalForSend(*approval, payload, flowNow())
}

func flowNow() time.Time { return time.Now().UTC() }
