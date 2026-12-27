package providers

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	sdk "github.com/PithomLabs/miniapp-studio/sdk"
)

type TokenResolver func(ctx context.Context, tenant, operation string) (string, error)

// ProviderClient talks to the constrained Provider Connector Worker.
type ProviderClient struct {
	conn     sdk.Connection
	tokenFor TokenResolver
}

func NewProviderClient(conn sdk.Connection, tokenFor TokenResolver) *ProviderClient {
	return &ProviderClient{conn: conn, tokenFor: tokenFor}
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

func (c *ProviderClient) BoxVerify(ctx context.Context, req BoxVerifyRequest) (BoxVerifyResponse, error) {
	var out BoxVerifyResponse
	err := c.doJSON(ctx, req.TenantID, "box.verify", "/v1/box/verify", req, &out)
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
	err := c.doJSON(ctx, req.TenantID, "pinecone.query", "/v1/pinecone/query", req, &out)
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
		return out, &ProviderHTTPError{Op: "inference", Status: resp.StatusCode, Body: string(resp.Body)}
	}
	if err := json.Unmarshal(resp.Body, &out); err != nil {
		return out, err
	}
	return out, nil
}
