package store

import "context"

// CaseCandidate is one trusted tenant client/invoice case used to bind Gmail
// threads deterministically. It is never supplied by Role 2a.
type CaseCandidate struct {
	ClientID      string
	ClientName    string
	ContactEmail  string
	InvoiceID     string
	InvoiceNumber string
}

func ListCaseCandidates(ctx context.Context, q Queryer, tenantID string) ([]CaseCandidate, error) {
	rows, err := q.Query(ctx, `
SELECT c.id, c.name, c.contact_email, i.id, i.number
FROM chase_clients c
JOIN chase_invoices i ON i.tenant_id = c.tenant_id AND i.client_id = c.id
WHERE c.tenant_id = $1
ORDER BY i.id`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CaseCandidate
	for rows.Next() {
		var c CaseCandidate
		if err := rows.Scan(&c.ClientID, &c.ClientName, &c.ContactEmail, &c.InvoiceID, &c.InvoiceNumber); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}
