package providers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"strings"
	"time"

	kernelretry "github.com/PithomLabs/miniapp-studio/kernel/retry"
	sdk "github.com/PithomLabs/miniapp-studio/sdk"
)

type TokenResolver func(ctx context.Context, tenant, operation string) (string, error)

// ProviderClient talks to the constrained Provider Connector Worker.
type ProviderClient struct {
	conn     sdk.Connection
	tokenFor TokenResolver
	// retryClock/retrySleep drive kernel/retry in doReadOnly; tests in
	// this package inject fakes for deterministic delays.
	retryClock kernelretry.Clock
	retrySleep kernelretry.Sleeper
}

func NewProviderClient(conn sdk.Connection, tokenFor TokenResolver) *ProviderClient {
	return &ProviderClient{conn: conn, tokenFor: tokenFor, retryClock: time.Now, retrySleep: kernelretry.Sleep}
}

func (c *ProviderClient) doJSON(ctx context.Context, tenant, operation, path string, in, out any) error {
	if c == nil || c.conn == nil {
		return fmt.Errorf("provider client unavailable")
	}
	if c.tokenFor == nil {
		return fmt.Errorf("provider client token resolver unavailable")
	}
	token, err := c.tokenFor(ctx, tenant, operation)
	if err != nil {
		return fmt.Errorf("provider client token: %w", err)
	}
	raw, err := json.Marshal(in)
	if err != nil {
		return err
	}
	resp, err := c.conn.Do(ctx, sdk.ProviderRequest{
		Method: "POST", Path: path,
		Header: map[string]string{
			"Content-Type": "application/json",
			ServiceHeader:  token,
		},
		Body: raw,
	})
	if err != nil {
		return fmt.Errorf("provider worker %s: %w", path, err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var env struct {
			Error          string `json:"error"`
			Code           string `json:"code"`
			RetryAfterMs   int64  `json:"retry_after_ms,omitempty"`
			FailureClass   string `json:"failure_class,omitempty"`
			UpstreamStatus int    `json:"upstream_status,omitempty"`
			Transport      string `json:"transport,omitempty"`
			RequestID      string `json:"request_id,omitempty"`
		}
		if json.Unmarshal(resp.Body, &env) == nil && env.Code != "" {
			return &ProviderCallError{
				Op: path, Code: env.Code, Status: resp.StatusCode,
				Retryable:      retryableProviderCode(env.Code, resp.StatusCode),
				RetryAfter:     clampRetryAfter(time.Duration(env.RetryAfterMs) * time.Millisecond),
				FailureClass:   env.FailureClass,
				UpstreamStatus: env.UpstreamStatus,
				Transport:      env.Transport,
				RequestID:      env.RequestID,
			}
		}
		body := strings.TrimSpace(string(resp.Body))
		if len(body) > 512 {
			body = body[:512]
		}
		return &ProviderHTTPError{Op: path, Status: resp.StatusCode, Body: body}
	}
	if out != nil {
		if err := json.Unmarshal(resp.Body, out); err != nil {
			return fmt.Errorf("provider worker %s response: %w", path, err)
		}
	}
	return nil
}

// readOnlyAttemptBudget bounds one attempt of a read-only provider call.
// Retries mint a fresh Core token per attempt (doJSON signs per call) and
// never reuse a consumed token.
const readOnlyAttemptBudget = 18 * time.Second

func readOnlyAttemptContext(ctx context.Context) (context.Context, context.CancelFunc) {
	if dl, ok := ctx.Deadline(); ok {
		if remaining := time.Until(dl); remaining < readOnlyAttemptBudget {
			return context.WithTimeout(ctx, remaining)
		}
	}
	return context.WithTimeout(ctx, readOnlyAttemptBudget)
}

func readOnlyBudgetLeft(ctx context.Context) bool {
	dl, ok := ctx.Deadline()
	if !ok {
		return true
	}
	return time.Until(dl) > readOnlyAttemptBudget
}

func isRetryableProviderErr(err error) bool {
	var ce *ProviderCallError
	if errors.As(err, &ce) {
		return ce.Retryable
	}
	var he *ProviderHTTPError
	if errors.As(err, &he) {
		return he.Status == 429 || he.Status >= 500
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var ne net.Error
	return errors.As(err, &ne)
}

// readOnlyRetryPolicy bounds read-only retries: 4 attempts with
// deterministic exponential backoff (250ms, 500ms, 1s) capped at 5s per
// wait. The caller's context deadline remains the outer bound; a
// provider Retry-After above the cap stops this loop (the caller
// escalates, e.g. evidence lease reclaim) instead of being clamped.
var readOnlyRetryPolicy = kernelretry.Policy{
	MaxAttempts:    4,
	InitialBackoff: 250 * time.Millisecond,
	Multiplier:     2,
	MaxBackoff:     5 * time.Second,
}

// providerDiagFields extracts the safe diagnostic tuple (failure
// class, upstream status, transport, worker request ID) for attempt
// logging and correlation with the worker-side diagnostic line.
func providerDiagFields(err error) (class string, upstreamStatus int, transport, requestID string) {
	var ce *ProviderCallError
	if errors.As(err, &ce) {
		return ce.FailureClass, ce.UpstreamStatus, ce.Transport, ce.RequestID
	}
	var he *ProviderHTTPError
	if errors.As(err, &he) {
		return "upstream_http", he.Status, "", ""
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "transport_error", 0, "", ""
	}
	var ne net.Error
	if errors.As(err, &ne) {
		return "transport_error", 0, "", ""
	}
	return "worker_internal", 0, "", ""
}

// providerErrCode renders a safe enum for attempt diagnostics: typed
// codes pass through, HTTP statuses map to upstream classes, and no
// provider text ever appears.
func providerErrCode(err error) string {
	var ce *ProviderCallError
	if errors.As(err, &ce) {
		return ce.Code
	}
	var he *ProviderHTTPError
	if errors.As(err, &he) {
		switch {
		case he.Status == 429:
			return "upstream_http_429"
		case he.Status >= 500:
			return "upstream_http_5xx"
		default:
			return "upstream_http_4xx"
		}
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "timeout"
	}
	var ne net.Error
	if errors.As(err, &ne) {
		return "transport_error"
	}
	return "internal_error"
}

// doReadOnly executes a read-only provider call under kernel/retry:
// transient failures retry with a fresh Core token per attempt
// (doJSON signs per call), durable-validation errors stop immediately,
// and the caller's overall deadline bounds the loop. Non-read
// operations (checkout, sends, uploads) must not use this helper.
func (c *ProviderClient) doReadOnly(ctx context.Context, tenant, operation, path string, in, out any) error {
	now := c.retryClock
	if now == nil {
		now = time.Now
	}
	sleep := c.retrySleep
	if sleep == nil {
		sleep = kernelretry.Sleep
	}
	var lastErr error
	_, rerr := kernelretry.Runner(ctx, readOnlyRetryPolicy, now, sleep, func(attempt int) (kernelretry.Class, time.Duration, error) {
		if attempt > 1 {
			if lastErr != nil && !readOnlyBudgetLeft(ctx) {
				return kernelretry.Terminal, 0, lastErr
			}
			if ctx.Err() != nil {
				if lastErr != nil {
					return kernelretry.Terminal, 0, lastErr
				}
				return kernelretry.Terminal, 0, ctx.Err()
			}
		}
		actx, cancel := readOnlyAttemptContext(ctx)
		start := now()
		err := c.doJSON(actx, tenant, operation, path, in, out)
		elapsed := now().Sub(start)
		cancel()
		if err == nil {
			return kernelretry.Terminal, 0, nil
		}
		lastErr = err
		failureClass, upstreamStatus, transport, requestID := providerDiagFields(err)
		slog.Warn("provider read-only attempt failed", "operation", operation, "attempt", attempt,
			"code", providerErrCode(err), "failure_class", failureClass,
			"upstream_status", upstreamStatus, "transport", transport, "request_id", requestID,
			"elapsed_ms", elapsed.Milliseconds(),
			"retry_after_ms", retryAfterFromErr(err).Milliseconds())
		if ctx.Err() != nil || !isRetryableProviderErr(err) || attempt >= readOnlyRetryPolicy.MaxAttempts {
			return kernelretry.Terminal, 0, err
		}
		return kernelretry.Retryable, retryAfterFromErr(err), err
	})
	if rerr == nil {
		return nil
	}
	// Cap-exceeded and wait-abort outcomes preserve the last provider
	// error: its typed code (and Retry-After) drives upstream
	// classification, e.g. evidence-transient lease extension.
	var capErr *kernelretry.ErrRetryAfterExceedsCap
	if lastErr != nil && (errors.As(rerr, &capErr) || errors.Is(rerr, context.Canceled) || errors.Is(rerr, context.DeadlineExceeded)) {
		return lastErr
	}
	if lastErr != nil && strings.Contains(rerr.Error(), "attempts exhausted") {
		return lastErr
	}
	return rerr
}

func (c *ProviderClient) BoxVerify(ctx context.Context, req BoxVerifyRequest) (BoxVerifyResponse, error) {
	var out BoxVerifyResponse
	err := c.doReadOnly(ctx, req.TenantID, "box.verify", "/v1/box/verify", req, &out)
	return out, err
}

func (c *ProviderClient) BoxUploadIndex(ctx context.Context, req BoxUploadIndexRequest) (BoxUploadIndexResponse, error) {
	var out BoxUploadIndexResponse
	err := c.doJSON(ctx, req.TenantID, "box.evidence-index", "/v1/box/evidence-index", req, &out)
	return out, err
}

func (c *ProviderClient) PineconeUpsert(ctx context.Context, req PineconeUpsertRequest) (PineconeUpsertResponse, error) {
	var out PineconeUpsertResponse
	err := c.doJSON(ctx, req.TenantID, "pinecone.upsert", "/v1/pinecone/upsert", req, &out)
	return out, err
}

func (c *ProviderClient) PineconeQuery(ctx context.Context, req PineconeQueryRequest) (PineconeQueryResponse, error) {
	var out PineconeQueryResponse
	err := c.doReadOnly(ctx, req.TenantID, "pinecone.query", "/v1/pinecone/query", req, &out)
	return out, err
}

func (c *ProviderClient) StripeCheckout(ctx context.Context, req StripeCheckoutRequest) (StripeCheckoutResponse, error) {
	var out StripeCheckoutResponse
	err := c.doJSON(ctx, req.TenantID, "stripe.checkout", "/v1/stripe/checkout", req, &out)
	return out, err
}

// NotificationClient talks to the Resend-only Notification Worker.
type NotificationClient struct {
	conn     sdk.Connection
	tokenFor TokenResolver
}

func NewNotificationClient(conn sdk.Connection, tokenFor TokenResolver) *NotificationClient {
	return &NotificationClient{conn: conn, tokenFor: tokenFor}
}

func (c *NotificationClient) SendApprovalNeeded(ctx context.Context, req ResendRequest) (ResendResponse, error) {
	var out ResendResponse
	if c == nil || c.conn == nil {
		return out, fmt.Errorf("notification client unavailable")
	}
	if c.tokenFor == nil {
		return out, fmt.Errorf("notification client token resolver unavailable")
	}
	token, err := c.tokenFor(ctx, req.TenantID, "resend.approval-needed")
	if err != nil {
		return out, err
	}
	raw, err := json.Marshal(req)
	if err != nil {
		return out, err
	}
	resp, err := c.conn.Do(ctx, sdk.ProviderRequest{
		Method: "POST", Path: "/v1/resend/approval-needed",
		Header: map[string]string{"Content-Type": "application/json", ServiceHeader: token},
		Body:   raw,
	})
	if err != nil {
		return out, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return out, &ProviderHTTPError{Op: "resend", Status: resp.StatusCode, Body: string(resp.Body)}
	}
	if err := json.Unmarshal(resp.Body, &out); err != nil {
		return out, err
	}
	return out, nil
}

// SendCustomerEmail executes one approved customer email through
// the Notification Worker. Worker rejections before any provider
// call (digest/from/idempotency mismatch, auth) surface as an
// UNKNOWN outcome plus the transport error: CHASE never treats an
// unconfirmed refusal as proof of non-send.
func (c *NotificationClient) SendCustomerEmail(ctx context.Context, req EmailDeliveryRequest) (EmailDeliveryResponse, error) {
	var out EmailDeliveryResponse
	if c == nil || c.conn == nil || c.tokenFor == nil {
		return EmailDeliveryResponse{Outcome: EmailUnknown, Provider: "resend", Diagnostic: "worker_client_unavailable"}, fmt.Errorf("notification client unavailable")
	}
	token, err := c.tokenFor(ctx, req.TenantID, "customer.send")
	if err != nil {
		return EmailDeliveryResponse{Outcome: EmailUnknown, Provider: "resend", Diagnostic: "worker_token_error"}, err
	}
	raw, err := json.Marshal(req)
	if err != nil {
		return EmailDeliveryResponse{Outcome: EmailUnknown, Provider: "resend", Diagnostic: "encode_error"}, err
	}
	resp, err := c.conn.Do(ctx, sdk.ProviderRequest{
		Method: "POST", Path: "/v1/resend/customer-send",
		Header: map[string]string{"Content-Type": "application/json", ServiceHeader: token},
		Body:   raw,
	})
	if err != nil {
		return EmailDeliveryResponse{Outcome: EmailUnknown, Provider: "resend", Diagnostic: "worker_transport_error"}, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return EmailDeliveryResponse{Outcome: EmailUnknown, Provider: "resend", Diagnostic: workerEnvelopeCode(resp.Body)},
			&ProviderHTTPError{Op: "customer.send", Status: resp.StatusCode, Body: string(resp.Body)}
	}
	if err := json.Unmarshal(resp.Body, &out); err != nil {
		return EmailDeliveryResponse{Outcome: EmailUnknown, Provider: "resend", Diagnostic: "malformed_worker_response"}, err
	}
	return out, nil
}

// RetrieveCustomerEmail looks up a previously accepted message by
// provider ID through the Notification Worker (never sends).
func (c *NotificationClient) RetrieveCustomerEmail(ctx context.Context, tenantID, providerMessageID string) (EmailDeliveryResponse, error) {
	if c == nil || c.conn == nil || c.tokenFor == nil {
		return EmailDeliveryResponse{Outcome: EmailUnknown, Provider: "resend", Diagnostic: "worker_client_unavailable"}, fmt.Errorf("notification client unavailable")
	}
	token, err := c.tokenFor(ctx, tenantID, "customer.reconcile")
	if err != nil {
		return EmailDeliveryResponse{Outcome: EmailUnknown, Provider: "resend", Diagnostic: "worker_token_error"}, err
	}
	raw, err := json.Marshal(map[string]string{"tenant_id": tenantID, "provider_message_id": providerMessageID})
	if err != nil {
		return EmailDeliveryResponse{Outcome: EmailUnknown, Provider: "resend", Diagnostic: "encode_error"}, err
	}
	resp, err := c.conn.Do(ctx, sdk.ProviderRequest{
		Method: "POST", Path: "/v1/resend/customer-reconcile",
		Header: map[string]string{"Content-Type": "application/json", ServiceHeader: token},
		Body:   raw,
	})
	if err != nil {
		return EmailDeliveryResponse{Outcome: EmailUnknown, Provider: "resend", Diagnostic: "worker_transport_error"}, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return EmailDeliveryResponse{Outcome: EmailUnknown, Provider: "resend", Diagnostic: workerEnvelopeCode(resp.Body)},
			&ProviderHTTPError{Op: "customer.reconcile", Status: resp.StatusCode, Body: string(resp.Body)}
	}
	var out EmailDeliveryResponse
	if err := json.Unmarshal(resp.Body, &out); err != nil {
		return EmailDeliveryResponse{Outcome: EmailUnknown, Provider: "resend", Diagnostic: "malformed_worker_response"}, err
	}
	return out, nil
}

// workerEnvelopeCode extracts the safe structured error code from a
// worker error envelope (never raw provider text).
func workerEnvelopeCode(body []byte) string {
	var env struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(body, &env); err == nil && env.Code != "" {
		return env.Code
	}
	return "worker_http_error"
}

// InferenceClient talks to the model-only Inference Worker.
type InferenceClient struct {
	conn     sdk.Connection
	tokenFor TokenResolver
}

func NewInferenceClient(conn sdk.Connection, tokenFor TokenResolver) *InferenceClient {
	return &InferenceClient{conn: conn, tokenFor: tokenFor}
}

func (c *InferenceClient) Draft(ctx context.Context, req InferenceRequest) (InferenceResponse, error) {
	var out InferenceResponse
	if c == nil || c.conn == nil {
		return out, fmt.Errorf("inference client unavailable")
	}
	if c.tokenFor == nil {
		return out, fmt.Errorf("inference client token resolver unavailable")
	}
	token, err := c.tokenFor(ctx, req.TenantID, "infer")
	if err != nil {
		return out, err
	}
	raw, err := json.Marshal(req)
	if err != nil {
		return out, err
	}
	resp, err := c.conn.Do(ctx, sdk.ProviderRequest{
		Method: "POST", Path: "/v1/infer",
		Header: map[string]string{"Content-Type": "application/json", ServiceHeader: token},
		Body:   raw,
	})
	if err != nil {
		return out, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var env struct {
			Error string `json:"error"`
			Code  string `json:"code"`
		}
		if json.Unmarshal(resp.Body, &env) == nil && env.Code != "" {
			return out, &ProviderCallError{
				Op: "inference", Code: env.Code, Status: resp.StatusCode,
				Retryable: retryableProviderCode(env.Code, resp.StatusCode),
			}
		}
		return out, &ProviderHTTPError{Op: "inference", Status: resp.StatusCode, Body: string(resp.Body)}
	}
	if err := json.Unmarshal(resp.Body, &out); err != nil {
		return out, err
	}
	return out, nil
}
