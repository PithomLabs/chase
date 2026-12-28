package providers

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/pithomlabs/chase/internal/security"
)

type fakeInferenceOps struct {
	resp InferenceResponse
	err  error
}

func (f *fakeInferenceOps) Infer(context.Context, InferenceRequest) (InferenceResponse, error) {
	return f.resp, f.err
}

// Local validation failures (other than empty) must carry the typed
// invalid-response sentinel so Core classifies them permanent even when
// a worker returns HTTP 200 with a structurally invalid response.
func TestValidateInferenceResponseInvalidSentinel(t *testing.T) {
	oversize := InferenceResponse{Subject: "s", Body: strings.Repeat("x", MaxInferenceBodyBytes+1)}
	if err := ValidateInferenceResponse(oversize); !errors.Is(err, ErrInferenceInvalidResponse) {
		t.Fatalf("oversize err = %v, want ErrInferenceInvalidResponse", err)
	}
	nul := InferenceResponse{Subject: "s\x00", Body: "b"}
	if err := ValidateInferenceResponse(nul); !errors.Is(err, ErrInferenceInvalidResponse) {
		t.Fatalf("NUL err = %v, want ErrInferenceInvalidResponse", err)
	}
	empty := ValidateInferenceResponse(InferenceResponse{})
	if !errors.Is(empty, ErrInferenceEmptyResponse) || errors.Is(empty, ErrInferenceInvalidResponse) {
		t.Fatalf("empty err = %v, want only ErrInferenceEmptyResponse", empty)
	}
}

// Regression (prompt13): upstream 4xx arrives as outer HTTP 502 but must
// classify non-retryable by its typed code, never by outer status.
func TestRetryableProviderCodeInferenceClasses(t *testing.T) {
	cases := []struct {
		code      string
		status    int
		retryable bool
	}{
		{"upstream_http_4xx", 502, false},
		{"inference_invalid_response", 502, false},
		{"inference_empty_response", 502, false},
		{"upstream_http_429", 502, true},
		{"upstream_http_5xx", 502, true},
		{"replay_unavailable", 502, true},
		{"timeout", 502, true},
	}
	for _, tc := range cases {
		if got := retryableProviderCode(tc.code, tc.status); got != tc.retryable {
			t.Errorf("retryableProviderCode(%q, %d) = %v, want %v", tc.code, tc.status, got, tc.retryable)
		}
	}
}

func inferenceTestClient(t *testing.T, ops InferenceOps) (*InferenceClient, *httptest.Server, *security.CoreTokenIssuer) {
	t.Helper()
	iss, ver := testCoreTokens(t)
	ts := httptest.NewServer((&InferenceServer{Tokens: ver, Replay: AllowAllReplay{}, Inference: ops}).Handler())
	t.Cleanup(ts.Close)
	conn, err := fxConnForTest(ts.URL)
	if err != nil {
		t.Fatal(err)
	}
	client := NewInferenceClient(conn, signedResolver(t, iss, security.AudienceInference, security.ComponentInference, "infer"))
	return client, ts, iss
}

func TestInferenceUpstream4xxEnvelopeNonRetryableDespite502(t *testing.T) {
	ops := &fakeInferenceOps{err: &ProviderHTTPError{Op: "inference.chat", Status: 400, Body: "SENTINEL-DETAIL"}}
	client, _, _ := inferenceTestClient(t, ops)
	_, err := client.Draft(context.Background(), InferenceRequest{
		TenantID: "t1", Purpose: "evidence_backed_dispute_reply",
		Prompt: "invoice dispute", Evidence: []string{"passage"}, InvoiceRef: "INV-1",
	})
	if err == nil {
		t.Fatal("upstream 4xx accepted")
	}
	var callErr *ProviderCallError
	if !errors.As(err, &callErr) {
		t.Fatalf("error type = %T (%v), want *ProviderCallError", err, err)
	}
	if callErr.Code != "upstream_http_4xx" || callErr.Retryable {
		t.Fatalf("call error = %+v, want code upstream_http_4xx retryable=false (outer status is 502)", callErr)
	}
	if strings.Contains(err.Error(), "SENTINEL-DETAIL") {
		t.Fatalf("error leaks upstream detail: %q", err.Error())
	}
}

// The invalid-response envelope must contain only the fixed safe
// diagnostic: exact {error, code} keys, fixed strings, no echo of the
// offending response content.
func TestInferenceInvalidResponseEnvelopeSafe(t *testing.T) {
	ops := &fakeInferenceOps{resp: InferenceResponse{
		Subject: "Re: INV-1",
		Body:    strings.Repeat("SENTINEL ", MaxInferenceBodyBytes),
	}}
	client, ts, iss := inferenceTestClient(t, ops)
	req := InferenceRequest{
		TenantID: "t1", Purpose: "evidence_backed_dispute_reply",
		Prompt: "invoice dispute", Evidence: []string{"passage"}, InvoiceRef: "INV-1",
	}
	_, err := client.Draft(context.Background(), req)
	if err == nil {
		t.Fatal("oversize inference response accepted")
	}
	var callErr *ProviderCallError
	if !errors.As(err, &callErr) || callErr.Code != "inference_invalid_response" || callErr.Retryable {
		t.Fatalf("error = %T %+v (%v), want inference_invalid_response retryable=false", err, callErr, err)
	}
	if strings.Contains(err.Error(), "SENTINEL") {
		t.Fatalf("error leaks response content: %q", err.Error())
	}

	// Raw envelope shape: exactly the fixed keys/values.
	token, terr := signedResolver(t, iss, security.AudienceInference, security.ComponentInference, "infer")(context.Background(), "t1", "infer")
	if terr != nil {
		t.Fatal(terr)
	}
	rawReq, _ := json.Marshal(req)
	httpReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/v1/infer", strings.NewReader(string(rawReq)))
	httpReq.Header.Set(ServiceHeader, token)
	httpReq.Header.Set("Content-Type", "application/json")
	resp, herr := http.DefaultClient.Do(httpReq)
	if herr != nil {
		t.Fatal(herr)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if strings.Contains(string(body), "SENTINEL") {
		t.Fatalf("raw envelope leaks response content: %s", body)
	}
	var doc map[string]string
	if err := json.Unmarshal(body, &doc); err != nil {
		t.Fatalf("envelope not JSON object: %v (%s)", err, body)
	}
	if len(doc) != 2 || doc["code"] != "inference_invalid_response" || doc["error"] != "inference returned an invalid response" {
		t.Fatalf("envelope = %v, want exactly fixed inference_invalid_response diagnostic", doc)
	}
	if resp.StatusCode != http.StatusBadGateway {
		t.Fatalf("envelope HTTP status = %d, want 502", resp.StatusCode)
	}
}
