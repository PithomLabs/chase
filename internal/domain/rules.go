package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"
)

var (
	ErrNoGoverningSOW           = errors.New("no valid governing SOW")
	ErrAmbiguousGoverningSOW    = errors.New("governing SOW ambiguous")
	ErrUnverifiedEvidence       = errors.New("evidence unverifiable")
	ErrCrossTenant              = errors.New("cross-tenant reference")
	ErrInvalidProposal          = errors.New("invalid agent proposal")
	ErrInvalidApprovalPayload   = errors.New("invalid approval payload")
	ErrApprovalExpired          = errors.New("approval expired")
	ErrApprovalConsumed         = errors.New("approval already consumed")
	ErrApprovalPayloadChanged   = errors.New("approved message changed")
	ErrEscalationReasonRequired = errors.New("escalation reason required")
)

const (
	ApprovalTTL        = 24 * time.Hour
	MaxProposalBodyLen = 64 * 1024
	MaxEvidencePassage = 16 * 1024
)

// ResolveGoverningSOW applies the one-SOW rule: exactly one active, tenant-owned,
// verified SOW for the client whose effective window covers the invoice date.
// It never asks a model to choose.
func ResolveGoverningSOW(tenantID, clientID string, invoiceDate time.Time, sows []GoverningSOW) (GoverningSOW, error) {
	var matches []GoverningSOW
	for _, sow := range sows {
		if sow.TenantID != tenantID || sow.ClientID != clientID || !sow.Active {
			continue
		}
		if invoiceDate.Before(sow.EffectiveFrom) {
			continue
		}
		if !sow.EffectiveTo.IsZero() && invoiceDate.After(sow.EffectiveTo) {
			continue
		}
		matches = append(matches, sow)
	}
	if len(matches) == 0 {
		return GoverningSOW{}, ErrNoGoverningSOW
	}
	if len(matches) > 1 {
		return GoverningSOW{}, fmt.Errorf("%w: %d active candidates", ErrAmbiguousGoverningSOW, len(matches))
	}
	winner := matches[0]
	if !winner.Verified || winner.DocumentID == "" || winner.BoxFileID == "" || winner.BoxVersionID == "" {
		return GoverningSOW{}, fmt.Errorf("%w: governing SOW Box source/version is not verified", ErrUnverifiedEvidence)
	}
	return winner, nil
}

// ValidateEvidence verifies tenant ownership and exact Box file/version/hash
// identity for every cited evidence reference.
func ValidateEvidence(tenantID string, refs []EvidenceRef, docs map[string]Document) error {
	if len(refs) == 0 {
		return fmt.Errorf("%w: no evidence references", ErrUnverifiedEvidence)
	}
	for _, ref := range refs {
		if ref.TenantID != tenantID {
			return fmt.Errorf("%w: evidence tenant mismatch", ErrCrossTenant)
		}
		if !ref.Verified {
			return fmt.Errorf("%w: evidence %q not verified", ErrUnverifiedEvidence, ref.ID)
		}
		if ref.ID == "" || ref.BoxFileID == "" || ref.BoxVersionID == "" || ref.ContentHash == "" {
			return fmt.Errorf("%w: evidence %q missing source identity", ErrUnverifiedEvidence, ref.ID)
		}
		doc, ok := docs[ref.DocumentID]
		if !ok {
			return fmt.Errorf("%w: evidence %q references unknown document", ErrUnverifiedEvidence, ref.ID)
		}
		if doc.TenantID != tenantID {
			return fmt.Errorf("%w: document tenant mismatch", ErrCrossTenant)
		}
		if !doc.Verified {
			return fmt.Errorf("%w: document %q not verified", ErrUnverifiedEvidence, doc.ID)
		}
		if doc.BoxFileID != ref.BoxFileID || doc.BoxVersionID != ref.BoxVersionID || doc.ContentHash != ref.ContentHash {
			return fmt.Errorf("%w: evidence %q source/version/hash differs from document", ErrUnverifiedEvidence, ref.ID)
		}
		if ref.Page < 1 {
			return fmt.Errorf("%w: evidence %q has no page reference", ErrUnverifiedEvidence, ref.ID)
		}
		if strings.TrimSpace(ref.Passage) == "" {
			return fmt.Errorf("%w: evidence %q has no passage", ErrUnverifiedEvidence, ref.ID)
		}
		if len(ref.Passage) > MaxEvidencePassage {
			return fmt.Errorf("%w: evidence %q passage exceeds bound", ErrUnverifiedEvidence, ref.ID)
		}
	}
	return nil
}

func validEmail(s string) bool {
	addr, err := mail.ParseAddress(strings.TrimSpace(s))
	return err == nil && addr.Address != ""
}

// ValidateProposal validates Role 2a's structured proposal against trusted Core
// records. It never treats the proposal as authorization.
func ValidateProposal(p AgentProposal, tenantID string, invoice Invoice, docs map[string]Document) error {
	if strings.TrimSpace(p.RunRef) == "" || strings.TrimSpace(p.InvoiceRef) == "" {
		return fmt.Errorf("%w: run and invoice references required", ErrInvalidProposal)
	}
	if p.InvoiceRef != invoice.ID {
		return fmt.Errorf("%w: proposal targets a different invoice", ErrInvalidProposal)
	}
	if p.BaseRevision != invoice.Revision {
		return fmt.Errorf("%w: proposal base revision %d != current %d", ErrInvalidProposal, p.BaseRevision, invoice.Revision)
	}
	if strings.TrimSpace(p.Subject) == "" || strings.TrimSpace(p.Body) == "" {
		return fmt.Errorf("%w: subject and body required", ErrInvalidProposal)
	}
	if len(p.Body) > MaxProposalBodyLen {
		return fmt.Errorf("%w: body exceeds %d bytes", ErrInvalidProposal, MaxProposalBodyLen)
	}
	if strings.TrimSpace(p.Action) == "" {
		return fmt.Errorf("%w: action required", ErrInvalidProposal)
	}
	for i, fact := range p.DisputeFacts {
		if strings.TrimSpace(fact.Fact) == "" || strings.TrimSpace(fact.SourceMessage) == "" {
			return fmt.Errorf("%w: dispute fact %d lacks source", ErrInvalidProposal, i)
		}
	}
	if err := ValidateEvidence(tenantID, p.EvidenceRefs, docs); err != nil {
		return err
	}
	return nil
}

// MessageIDFor derives the deterministic RFC Message-ID for one
// approval cycle from its proposal ID and the sender domain:
// chase-<proposalID>@<from-domain>. Stable across every retry of the
// same approved send; distinct for every new cycle.
func MessageIDFor(proposalID, from string) string {
	domainPart := "chase.local"
	if addr, err := mail.ParseAddress(strings.TrimSpace(from)); err == nil {
		from = addr.Address
	}
	if at := strings.LastIndex(from, "@"); at >= 0 && at+1 < len(from) {
		domainPart = strings.TrimSpace(from[at+1:])
	}
	return "chase-" + proposalID + "@" + domainPart
}

// ApprovalPayloadFor builds the canonical payload bound to an approval.
// The delivery binding and threading identity are part of the approved
// intent: every derivation site (creation, dashboard, bind, apply)
// passes the same validated binding and the approval-persisted
// threading headers.
func ApprovalPayloadFor(tenantID, owner string, invoice Invoice, client Client, action, subject, body string, binding DeliveryBinding, messageID, inReplyTo, references string) ApprovalPayload {
	cc := []string{}
	bcc := []string{}
	return ApprovalPayload{
		TenantID:        tenantID,
		Owner:           owner,
		Action:          action,
		Recipient:       client.ContactEmail,
		Subject:         subject,
		Body:            body,
		InvoiceID:       invoice.ID,
		InvoiceNumber:   invoice.Number,
		InvoiceRevision: invoice.Revision,
		From:            binding.From,
		Provider:        binding.Provider,
		Mode:            binding.Mode,
		ProviderVersion: binding.ProviderVersion,
		Cc:              cc,
		Bcc:             bcc,
		MessageID:       messageID,
		InReplyTo:       inReplyTo,
		References:      references,
	}
}

// Validate checks the exact-payload fields before an approval or send.
func (p ApprovalPayload) Validate() error {
	if strings.TrimSpace(p.TenantID) == "" || strings.TrimSpace(p.Owner) == "" {
		return fmt.Errorf("%w: tenant and owner required", ErrInvalidApprovalPayload)
	}
	if strings.TrimSpace(p.Action) == "" || strings.TrimSpace(p.InvoiceID) == "" {
		return fmt.Errorf("%w: action and invoice required", ErrInvalidApprovalPayload)
	}
	if !validEmail(p.Recipient) {
		return fmt.Errorf("%w: recipient is not a valid email address", ErrInvalidApprovalPayload)
	}
	if strings.TrimSpace(p.Subject) == "" || strings.TrimSpace(p.Body) == "" {
		return fmt.Errorf("%w: subject and body required", ErrInvalidApprovalPayload)
	}
	if p.InvoiceRevision < 1 {
		return fmt.Errorf("%w: invoice revision must be positive", ErrInvalidApprovalPayload)
	}
	if strings.TrimSpace(p.From) == "" || strings.TrimSpace(p.Provider) == "" ||
		strings.TrimSpace(p.Mode) == "" || strings.TrimSpace(p.ProviderVersion) == "" {
		return fmt.Errorf("%w: delivery binding (from/provider/mode/version) required", ErrInvalidApprovalPayload)
	}
	if strings.TrimSpace(p.MessageID) == "" {
		return fmt.Errorf("%w: message-id required", ErrInvalidApprovalPayload)
	}
	return nil
}

// ComputeApprovalDigest is the one canonical digest implementation shared by
// Core, the Flow verifier, and the UI (the UI never computes authority).
func ComputeApprovalDigest(p ApprovalPayload) (string, error) {
	if err := p.Validate(); err != nil {
		return "", err
	}
	// Canonicalize empty recipient lists so nil and [] digest alike.
	if p.Cc == nil {
		p.Cc = []string{}
	}
	if p.Bcc == nil {
		p.Bcc = []string{}
	}
	raw, err := json.Marshal(p)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}

// ShortDigest returns the first 8 hex characters displayed in the UI.
func ShortDigest(digest string) string {
	if len(digest) < 8 {
		return digest
	}
	return digest[:8]
}

// NewApproval creates the exact-payload, single-use, 24h approval record.
func NewApproval(tenantID, owner, proposalID string, p ApprovalPayload, now time.Time) (Approval, error) {
	if p.TenantID != tenantID || p.Owner != owner {
		return Approval{}, fmt.Errorf("%w: approval identity mismatch", ErrInvalidApprovalPayload)
	}
	digest, err := ComputeApprovalDigest(p)
	if err != nil {
		return Approval{}, err
	}
	bodySum := sha256.Sum256([]byte(p.Body))
	return Approval{
		TenantID:        tenantID,
		ProposalID:      proposalID,
		Owner:           owner,
		Action:          p.Action,
		Recipient:       p.Recipient,
		Subject:         p.Subject,
		BodyDigest:      hex.EncodeToString(bodySum[:]),
		PayloadDigest:   digest,
		InReplyTo:       p.InReplyTo,
		References:      p.References,
		InvoiceRevision: p.InvoiceRevision,
		Status:          ApprovalPending,
		ExpiresAt:       now.UTC().Add(ApprovalTTL),
		CreatedAt:       now.UTC(),
	}, nil
}

// ValidateApprovalForSend rechecks the exact approved payload at send time.
func ValidateApprovalForSend(a Approval, p ApprovalPayload, now time.Time) error {
	if a.Status == ApprovalConsumed || a.ConsumedAt != nil {
		return ErrApprovalConsumed
	}
	if a.Status != ApprovalPending {
		return fmt.Errorf("%w: approval status %q", ErrApprovalExpired, a.Status)
	}
	if !now.Before(a.ExpiresAt) {
		return ErrApprovalExpired
	}
	digest, err := ComputeApprovalDigest(p)
	if err != nil {
		return err
	}
	if a.TenantID != p.TenantID || a.Owner != p.Owner || a.Action != p.Action ||
		a.Recipient != p.Recipient || a.Subject != p.Subject ||
		a.InvoiceRevision != p.InvoiceRevision || a.PayloadDigest != digest {
		return ErrApprovalPayloadChanged
	}
	bodySum := sha256.Sum256([]byte(p.Body))
	if a.BodyDigest != hex.EncodeToString(bodySum[:]) {
		return ErrApprovalPayloadChanged
	}
	return nil
}

// PaymentStateAfterCorrespondence always returns the existing payment state;
// email claims never establish payment.
func PaymentStateAfterCorrespondence(current string, _ GmailMessageRef) string {
	if current == "" {
		return PaymentUnpaid
	}
	return current
}

// Escalate pauses collection with a recorded reason and sends/creates nothing.
func Escalate(inv *Invoice, reason string, now time.Time) error {
	if inv == nil {
		return fmt.Errorf("escalate: invoice required")
	}
	if strings.TrimSpace(reason) == "" {
		return ErrEscalationReasonRequired
	}
	inv.CollectionState = CollectionPaused
	inv.Revision++
	_ = now
	return nil
}
