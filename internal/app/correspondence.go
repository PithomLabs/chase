package app

import (
	"context"
	"errors"
	"net/mail"
	"strings"

	"github.com/pithomlabs/chase/internal/domain"
	"github.com/pithomlabs/chase/internal/providers"
	"github.com/pithomlabs/chase/internal/store"
)

// ErrClientCorrespondenceUnmatched means the case contains no messages
// from the verified client-role sender. It is a permanent context
// failure: Core blocks the run before evidence search or inference.
var ErrClientCorrespondenceUnmatched = errors.New("app: no correspondence from the verified client sender")

// parseMailboxAddress strictly extracts the single bare address from a
// raw From header such as "Gani Mendoza <gani.mendoza@gmail.com>".
// ok=false for empty, malformed, or multi-address values.
func parseMailboxAddress(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", false
	}
	addrs, err := mail.ParseAddressList(raw)
	if err != nil || len(addrs) != 1 {
		return "", false
	}
	addr := strings.ToLower(strings.TrimSpace(addrs[0].Address))
	if addr == "" || !strings.Contains(addr, "@") {
		return "", false
	}
	return addr, true
}

// authorizedClientSender resolves the verified, connected client-role
// Gmail identity for the tenant. ok=false when no such connection
// exists or it is not connected (fail closed).
func authorizedClientSender(ctx context.Context, q store.Queryer, tenantID string) (string, bool) {
	conn, err := store.GetGmailConnectionByRole(ctx, q, tenantID, store.GmailRoleClient)
	if err != nil || conn.Status != "connected" {
		return "", false
	}
	return parseMailboxAddress(conn.MailboxEmail)
}

// eligibleClientMessages returns messages whose parsed From address
// equals the authorized sender, preserving input order.
func eligibleClientMessages(msgs []providers.GmailMessage, authorized string) []providers.GmailMessage {
	if authorized == "" {
		return nil
	}
	var out []providers.GmailMessage
	for _, m := range msgs {
		if addr, ok := parseMailboxAddress(m.From); ok && addr == authorized {
			out = append(out, m)
		}
	}
	return out
}

// deriveDisputeFacts builds the canonical dispute facts from eligible
// client correspondence (at most four, order preserved).
func deriveDisputeFacts(eligible []providers.GmailMessage) []domain.DisputeFact {
	var facts []domain.DisputeFact
	for _, m := range eligible {
		facts = append(facts, domain.DisputeFact{
			Fact:          strings.TrimSpace(m.Subject + ": " + m.Snippet),
			SourceMessage: m.ID,
			SourceThread:  m.ThreadID,
		})
		if len(facts) >= 4 {
			break
		}
	}
	return facts
}

// correspondenceFactsForCase recomputes the canonical dispute facts
// for a case from stored messages and the verified client sender.
// Used by SubmitProposal so persisted facts are always Core-derived,
// never agent-asserted.
func (s *Service) correspondenceFactsForCase(ctx context.Context, q store.Queryer, tenantID, clientID, invoiceID string) ([]domain.DisputeFact, error) {
	authorized, ok := authorizedClientSender(ctx, q, tenantID)
	if !ok {
		return nil, ErrClientCorrespondenceUnmatched
	}
	msgs, err := store.ListGmailMessagesForCase(ctx, q, tenantID, clientID, invoiceID, 25)
	if err != nil {
		return nil, err
	}
	converted := make([]providers.GmailMessage, 0, len(msgs))
	for _, m := range msgs {
		converted = append(converted, providers.GmailMessage{
			ID: m.ID, ThreadID: m.ThreadID, From: m.From,
			Subject: m.Subject, Snippet: m.Snippet,
		})
	}
	facts := deriveDisputeFacts(eligibleClientMessages(converted, authorized))
	if len(facts) == 0 {
		return nil, ErrClientCorrespondenceUnmatched
	}
	return facts, nil
}
