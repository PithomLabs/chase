package providers

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptrace"
	"strings"
	"time"
)

// ErrReplayRejected means Core durably rejected the token (4xx consume).
// ErrReplayUnavailable means the replay authority could not be reached or
// failed transiently; workers surface it as retryable 503, never as a
// token rejection.
var (
	ErrReplayRejected    = errors.New("providers: token replay rejected by Core")
	ErrReplayUnavailable = errors.New("providers: token replay authority unavailable")
)

// ReplaySafeOperation reports whether an exact retry may safely
// re-execute the worker handler after receiving the stored
// consumption receipt. Receipt idempotency alone does NOT make
// operation execution idempotent: a replayed receipt must never
// reach a mutating handler twice. Only pure read operations are
// replay-safe; everything else (Box index upload, Pinecone upsert,
// Stripe checkout creation, Resend sends, inference generation)
// uses strict single-use consumption, where any retry — even an
// exact one — is rejected before the handler runs and the caller
// must mint a fresh token for a new attempt.
func ReplaySafeOperation(operation string) bool {
	switch operation {
	case "box.verify", "pinecone.query", "customer.reconcile":
		return true
	}
	return false
}

// ReplayChecker consumes a Core-issued token at the durable Core authority.
// For replay-safe operations the invocation identity (invocationKey +
// fingerprint derived from audience, operation, and the exact request
// body) is required and exact retries return the stored receipt. For all
// other operations the identity must be empty and consumption is strict
// single-use. It is implemented by HTTPReplayChecker for deployed
// workers; tests may use AllowAllReplay only when exercising unrelated
// worker behavior.
type ReplayChecker interface {
	Check(ctx context.Context, token, audience, operation, invocationKey, fingerprint string) error
}

type AllowAllReplay struct{}

func (AllowAllReplay) Check(context.Context, string, string, string, string, string) error {
	return nil
}

type HTTPReplayChecker struct {
	CoreURL string
	Client  *http.Client
}

func NewHTTPReplayChecker(coreURL string, client *http.Client) *HTTPReplayChecker {
	if client == nil {
		client = &http.Client{Timeout: 6 * time.Second}
	}
	return &HTTPReplayChecker{CoreURL: strings.TrimRight(strings.TrimSpace(coreURL), "/"), Client: client}
}

// attemptTrace captures transport phase timings for one consume
// attempt (diagnostics only; unset phases stay zero and are omitted).
type attemptTrace struct {
	start     time.Time
	dnsStart  time.Time
	dnsDone   time.Time
	connStart time.Time
	connDone  time.Time
	tlsDone   time.Time
	firstByte time.Time
}

func (t *attemptTrace) trace() *httptrace.ClientTrace {
	return &httptrace.ClientTrace{
		DNSStart:             func(httptrace.DNSStartInfo) { t.dnsStart = time.Now() },
		DNSDone:              func(httptrace.DNSDoneInfo) { t.dnsDone = time.Now() },
		ConnectStart:         func(network, addr string) { t.connStart = time.Now() },
		ConnectDone:          func(network, addr string, err error) { t.connDone = time.Now() },
		TLSHandshakeStart:    func() {},
		TLSHandshakeDone:     func(tls.ConnectionState, error) { t.tlsDone = time.Now() },
		GotFirstResponseByte: func() { t.firstByte = time.Now() },
		WroteRequest:         func(httptrace.WroteRequestInfo) {},
	}
}

// phaseAttrs renders completed phase durations as slog attrs.
func (t *attemptTrace) phaseAttrs() []any {
	var attrs []any
	if !t.dnsStart.IsZero() && !t.dnsDone.IsZero() {
		attrs = append(attrs, "dns_ms", t.dnsDone.Sub(t.dnsStart).Milliseconds())
	}
	if !t.connStart.IsZero() && !t.connDone.IsZero() {
		attrs = append(attrs, "connect_ms", t.connDone.Sub(t.connStart).Milliseconds())
	}
	if !t.connDone.IsZero() && !t.tlsDone.IsZero() {
		attrs = append(attrs, "tls_ms", t.tlsDone.Sub(t.connDone).Milliseconds())
	}
	if !t.firstByte.IsZero() && !t.start.IsZero() {
		attrs = append(attrs, "first_byte_ms", t.firstByte.Sub(t.start).Milliseconds())
	}
	return attrs
}

// classifyTransportError buckets a transport failure for diagnostics
// without leaking error text (which may embed URLs). Behavior-neutral:
// classification feeds logs only, never control flow.
func classifyTransportError(err error) string {
	if err == nil {
		return "none"
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "timeout"
	}
	if errors.Is(err, context.Canceled) {
		return "canceled"
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return "timeout"
	}
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		return "dns"
	}
	msg := strings.ToLower(err.Error())
	switch {
	case strings.Contains(msg, "connection refused"):
		return "refused"
	case strings.Contains(msg, "connection reset"):
		return "reset"
	case strings.Contains(msg, "tls") || strings.Contains(msg, "certificate"):
		return "tls"
	case strings.Contains(msg, "eof"):
		return "eof"
	case strings.Contains(msg, "timeout") || strings.Contains(msg, "deadline"):
		return "timeout"
	}
	return "transport"
}

// Check consumes the token at Core. Transient transport failures
// and retryable 5xx/429 responses are retried at most twice (three
// attempts total) inside one overall 15s deadline. For replay-safe
// operations the identical invocation identity is resent — Core
// returns the same stored receipt after a lost response, so
// retrying cannot double-consume and re-execution is a safe read.
// For mutating operations no identity is sent: if the first
// response was lost after Core consumed the token, the retry is
// rejected (401) before the handler runs — fail-closed, never a
// duplicate side effect. 4xx responses are never retried.
func (c *HTTPReplayChecker) Check(ctx context.Context, token, audience, operation, invocationKey, fingerprint string) error {
	if c == nil || c.CoreURL == "" {
		return fmt.Errorf("token replay checker: Core URL unavailable")
	}
	if (invocationKey == "") != (fingerprint == "") {
		return fmt.Errorf("%w: invocation identity must be complete or empty", ErrReplayUnavailable)
	}
	if invocationKey != "" && !ReplaySafeOperation(operation) {
		return fmt.Errorf("%w: invocation replay not allowed for operation %q", ErrReplayUnavailable, operation)
	}
	raw, err := json.Marshal(struct {
		Audience           string `json:"audience"`
		Operation          string `json:"operation"`
		InvocationKey      string `json:"invocation_key,omitempty"`
		RequestFingerprint string `json:"request_fingerprint,omitempty"`
	}{Audience: audience, Operation: operation, InvocationKey: invocationKey, RequestFingerprint: fingerprint})
	if err != nil {
		return err
	}
	deadlineCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			backoff := time.Duration(1<<uint(attempt-1)) * 250 * time.Millisecond
			select {
			case <-deadlineCtx.Done():
				return fmt.Errorf("%w: %v (last: %v)", ErrReplayUnavailable, deadlineCtx.Err(), lastErr)
			case <-time.After(backoff):
			}
		}
		trace := &attemptTrace{start: time.Now()}
		reqCtx := httptrace.WithClientTrace(deadlineCtx, trace.trace())
		req, err := http.NewRequestWithContext(reqCtx, http.MethodPost,
			c.CoreURL+"/internal/service-token/consume", bytes.NewReader(raw))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+token)
		attemptStart := time.Now()
		resp, err := c.Client.Do(req)
		if err != nil {
			slog.Warn("replay check attempt failed",
				append([]any{
					"operation", operation, "attempt", attempt + 1,
					"outcome_class", classifyTransportError(err), "http_status", 0,
					"elapsed_ms", time.Since(attemptStart).Milliseconds(),
				}, trace.phaseAttrs()...)...)
			lastErr = fmt.Errorf("%w: transport", ErrReplayUnavailable)
			continue
		}
		status := resp.StatusCode
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
		_ = resp.Body.Close()
		switch {
		case status >= 200 && status < 300:
			if attempt > 0 {
				slog.Info("replay check succeeded after retries",
					"operation", operation, "attempts", attempt+1,
					"elapsed_ms", time.Since(attemptStart).Milliseconds())
			}
			return nil
		case status == http.StatusTooManyRequests || status >= 500:
			slog.Warn("replay check attempt failed",
				append([]any{
					"operation", operation, "attempt", attempt + 1,
					"outcome_class", "http_retryable", "http_status", status,
					"elapsed_ms", time.Since(attemptStart).Milliseconds(),
				}, trace.phaseAttrs()...)...)
			lastErr = fmt.Errorf("%w: HTTP %d", ErrReplayUnavailable, status)
			continue
		default:
			return fmt.Errorf("%w: HTTP %d", ErrReplayRejected, status)
		}
	}
	return fmt.Errorf("%w: exhausted retries (last: %v)", ErrReplayUnavailable, lastErr)
}
