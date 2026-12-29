package providers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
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

// ReplayChecker consumes a Core-issued token at the durable Core authority
// for one immutable logical invocation (invocationKey + fingerprint derived
// from audience, operation, and the exact request body). It is implemented
// by HTTPReplayChecker for deployed workers; tests may use AllowAllReplay
// only when exercising unrelated worker behavior.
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

// Check consumes the token for one invocation at Core. Transient
// transport failures and retryable 5xx/429 responses are retried
// at most twice (three attempts total) inside one overall 15s
// deadline, always with the identical invocation identity — Core
// returns the same stored receipt for an exact retry after a lost
// response, so retrying cannot double-consume. 4xx responses are
// never retried.
func (c *HTTPReplayChecker) Check(ctx context.Context, token, audience, operation, invocationKey, fingerprint string) error {
	if c == nil || c.CoreURL == "" {
		return fmt.Errorf("token replay checker: Core URL unavailable")
	}
	if invocationKey == "" || fingerprint == "" {
		return fmt.Errorf("%w: invocation identity required", ErrReplayUnavailable)
	}
	raw, err := json.Marshal(struct {
		Audience           string `json:"audience"`
		Operation          string `json:"operation"`
		InvocationKey      string `json:"invocation_key"`
		RequestFingerprint string `json:"request_fingerprint"`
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
		req, err := http.NewRequestWithContext(deadlineCtx, http.MethodPost,
			c.CoreURL+"/internal/service-token/consume", bytes.NewReader(raw))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := c.Client.Do(req)
		if err != nil {
			lastErr = fmt.Errorf("%w: transport", ErrReplayUnavailable)
			continue
		}
		status := resp.StatusCode
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
		_ = resp.Body.Close()
		switch {
		case status >= 200 && status < 300:
			return nil
		case status == http.StatusTooManyRequests || status >= 500:
			lastErr = fmt.Errorf("%w: HTTP %d", ErrReplayUnavailable, status)
			continue
		default:
			return fmt.Errorf("%w: HTTP %d", ErrReplayRejected, status)
		}
	}
	return fmt.Errorf("%w: exhausted retries (last: %v)", ErrReplayUnavailable, lastErr)
}
