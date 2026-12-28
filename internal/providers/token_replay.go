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

// ReplayChecker consumes a Core-issued token at the durable Core authority. It
// is implemented by HTTPReplayChecker for deployed workers; tests may use
// AllowAllReplay only when exercising unrelated worker behavior.
type ReplayChecker interface {
	Check(ctx context.Context, token, audience, operation string) error
}

type AllowAllReplay struct{}

func (AllowAllReplay) Check(context.Context, string, string, string) error { return nil }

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

func (c *HTTPReplayChecker) Check(ctx context.Context, token, audience, operation string) error {
	if c == nil || c.CoreURL == "" {
		return fmt.Errorf("token replay checker: Core URL unavailable")
	}
	raw, err := json.Marshal(struct {
		Audience  string `json:"audience"`
		Operation string `json:"operation"`
	}{Audience: audience, Operation: operation})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		c.CoreURL+"/internal/service-token/consume", bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := c.Client.Do(req)
	if err != nil {
		return fmt.Errorf("%w: transport", ErrReplayUnavailable)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}
	if resp.StatusCode >= 400 && resp.StatusCode < 500 {
		return fmt.Errorf("%w: HTTP %d", ErrReplayRejected, resp.StatusCode)
	}
	return fmt.Errorf("%w: HTTP %d", ErrReplayUnavailable, resp.StatusCode)
}
