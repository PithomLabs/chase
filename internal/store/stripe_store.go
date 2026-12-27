package store

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

// UpsertStripeCheckout records a CHASE SaaS Checkout session for tenant
// attribution. It never references the Promise Ledger invoice.
func UpsertStripeCheckout(ctx context.Context, e Execer, sessionID, tenantID, plan, priceID, customerID string) error {
	_, err := e.Exec(ctx, `
INSERT INTO chase_stripe_checkouts (session_id, tenant_id, plan, price_id, status, updated_at)
VALUES ($1,$2,$3,$4,'created',now())
ON CONFLICT (session_id) DO UPDATE SET
  plan = EXCLUDED.plan, price_id = EXCLUDED.price_id, status = 'created', updated_at = now()`,
		sessionID, tenantID, plan, priceID)
	_ = customerID
	return err
}

func SetStripeCheckoutCustomer(ctx context.Context, e Execer, sessionID, customerID, status string) error {
	_, err := e.Exec(ctx, `
UPDATE chase_stripe_checkouts SET customer_id = $1, status = $2, updated_at = now()
WHERE session_id = $3`, customerID, status, sessionID)
	return err
}

func UpsertStripeCustomer(ctx context.Context, e Execer, tenantID, customerID string) error {
	_, err := e.Exec(ctx, `
INSERT INTO chase_stripe_customers (tenant_id, stripe_customer_id) VALUES ($1,$2)
ON CONFLICT (tenant_id) DO UPDATE SET stripe_customer_id = EXCLUDED.stripe_customer_id`,
		tenantID, customerID)
	return err
}

func UpsertEntitlement(ctx context.Context, e Execer, tenantID, plan, status, customerID, subscriptionID string) error {
	_, err := e.Exec(ctx, `
INSERT INTO chase_entitlements
(tenant_id, plan, status, stripe_customer_id, stripe_subscription_id, updated_at)
VALUES ($1,$2,$3,$4,$5,now())
ON CONFLICT (tenant_id) DO UPDATE SET
  plan = EXCLUDED.plan, status = EXCLUDED.status,
  stripe_customer_id = EXCLUDED.stripe_customer_id,
  stripe_subscription_id = EXCLUDED.stripe_subscription_id, updated_at = now()`,
		tenantID, plan, status, customerID, subscriptionID)
	return err
}

// Resolve functions intentionally use the narrow SECURITY DEFINER lookups so
// a signed webhook can be attributed before any tenant transaction is opened.
func TenantForCheckout(ctx context.Context, q Queryer, sessionID string) (string, error) {
	return resolveTenantFunc(ctx, q, "chase_tenant_for_checkout", sessionID)
}

func TenantForStripeCustomer(ctx context.Context, q Queryer, customerID string) (string, error) {
	return resolveTenantFunc(ctx, q, "chase_tenant_for_stripe_customer", customerID)
}

func TenantForNotification(ctx context.Context, q Queryer, providerID string) (string, error) {
	return resolveTenantFunc(ctx, q, "chase_tenant_for_notification", providerID)
}

func resolveTenantFunc(ctx context.Context, q Queryer, fn, arg string) (string, error) {
	if arg == "" {
		return "", ErrNotFound
	}
	var tenant *string
	err := q.QueryRow(ctx, `SELECT `+fn+`($1)`, arg).Scan(&tenant)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}
	if tenant == nil || *tenant == "" {
		return "", ErrNotFound
	}
	return *tenant, nil
}
