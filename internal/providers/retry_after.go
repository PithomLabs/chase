package providers

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// maxRetryAfter clamps every provider-supplied wait. A provider asking
// for longer than this is treated as asking for this much; the lease
// extension and retry-cap logic layer their own bounds on top.
const maxRetryAfter = 5 * time.Minute

func clampRetryAfter(d time.Duration) time.Duration {
	if d < 0 {
		return 0
	}
	if d > maxRetryAfter {
		return maxRetryAfter
	}
	return d
}

// parseRetryAfterHeader parses a Retry-After header value
// (delta-seconds or HTTP-date) into a clamped duration. Malformed or
// absent values yield zero (no hint); the raw header never propagates.
func parseRetryAfterHeader(v string) time.Duration {
	return parseRetryAfterHeaderAt(v, time.Now())
}

func parseRetryAfterHeaderAt(v string, now time.Time) time.Duration {
	v = strings.TrimSpace(v)
	if v == "" {
		return 0
	}
	if secs, err := strconv.Atoi(v); err == nil {
		if secs <= 0 {
			return 0
		}
		return clampRetryAfter(time.Duration(secs) * time.Second)
	}
	if t, err := http.ParseTime(v); err == nil {
		return clampRetryAfter(t.Sub(now))
	}
	return 0
}

// RetryAfterFromErr extracts the clamped provider minimum wait from a
// typed provider error, or zero when the provider gave no hint.
func RetryAfterFromErr(err error) time.Duration { return retryAfterFromErr(err) }

// retryAfterFromErr extracts the clamped provider minimum wait from a
// typed provider error, or zero when the provider gave no hint.
func retryAfterFromErr(err error) time.Duration {
	var ce *ProviderCallError
	if errors.As(err, &ce) {
		return clampRetryAfter(ce.RetryAfter)
	}
	var he *ProviderHTTPError
	if errors.As(err, &he) {
		return clampRetryAfter(he.RetryAfter)
	}
	return 0
}
