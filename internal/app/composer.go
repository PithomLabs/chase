package app

import (
	"fmt"
	"strings"

	"github.com/pithomlabs/chase/internal/domain"
	"github.com/pithomlabs/chase/internal/providers"
	"github.com/pithomlabs/chase/internal/store"
)

// ComposerVersion identifies the deterministic draft template.
const ComposerVersion = "composer-v1"

// DraftInputs are the typed facts the deterministic composer may
// use. Every substantive claim in the composed draft (amounts,
// dates, states, terms excerpts, next actions) comes from these
// inputs — never from free-form model generation.
type DraftInputs struct {
	Invoice  domain.Invoice
	Client   domain.Client
	Evidence []domain.EvidenceRef
	Messages []store.GmailMessageFull
	// CorrespondenceIncomplete flags unresolved Gmail fetch
	// failures; the composer discloses it in Limitations.
	CorrespondenceIncomplete  bool
	CorrespondenceFailedCount int
}

const (
	composerBodyBudget    = 6144
	composerExcerptStart  = 400
	composerExcerptFloor  = 80
	composerMaxMessages   = 8
	composerSubjectBudget = 250
)

// ComposeDraft builds the sendable proposal draft deterministically
// from typed facts. Identical inputs always produce byte-identical
// substantive output. Disputed/held invoices get a neutral
// resolution request — never an automatic payment demand.
func ComposeDraft(in DraftInputs) providers.InferenceResponse {
	subject := composeSubject(in)
	body, truncated := composeBody(in)
	explanation := composeExplanation(in)
	limitations := "Draft composed deterministically from recorded invoice state, correspondence, and the quoted Box-verified passages above; no additional facts are asserted."
	if truncated {
		limitations += " Some passages are shown truncated (marked …)."
	}
	if in.CorrespondenceIncomplete {
		limitations += fmt.Sprintf(" Correspondence retrieval was incomplete (%d message fetch(es) failed and are recorded for retry); the correspondence considered may be incomplete.", in.CorrespondenceFailedCount)
	}
	return providers.InferenceResponse{
		Subject: subject, Body: body, Explanation: explanation, Limitations: limitations,
	}
}

func composeSubject(in DraftInputs) string {
	// Synthesized deterministically from the invoice number and
	// recorded state — never copied from a correspondence subject
	// (the latest message may be an unrelated notification).
	suffix := "payment follow-up"
	switch {
	case isDisputeClass(in.Invoice.CollectionState):
		suffix = "resolving the disputed invoice"
	case in.Invoice.CollectionState == domain.CollectionPaused:
		suffix = "invoice on hold"
	case in.Invoice.PaymentState == domain.PaymentPaid:
		suffix = "payment confirmation"
	}
	return truncateRunes(fmt.Sprintf("Re: Invoice %s — %s", in.Invoice.Number, suffix), composerSubjectBudget)
}

func composeBody(in DraftInputs) (string, bool) {
	disputed := isDisputeClass(in.Invoice.CollectionState)
	excerptCap := composerExcerptStart
	truncated := false
	for {
		body := renderBody(in, disputed, excerptCap)
		if len(body) <= composerBodyBudget || excerptCap <= composerExcerptFloor {
			if len(body) > composerBodyBudget {
				body = truncateRunes(body, composerBodyBudget)
				truncated = true
			}
			// Per-excerpt truncation is disclosed even when the
			// whole body fits the budget.
			if !truncated {
				for _, ev := range in.Evidence {
					if len([]rune(ev.Passage)) > excerptCap {
						truncated = true
						break
					}
				}
			}
			return body, truncated
		}
		excerptCap -= 80
		truncated = true
	}
}

func renderBody(in DraftInputs, disputed bool, excerptCap int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Dear %s team,\n\n", in.Client.Name)
	b.WriteString("Thank you for your correspondence regarding this invoice.\n\n")
	b.WriteString("Invoice reference\n")
	fmt.Fprintf(&b, "- Invoice: %s\n", in.Invoice.Number)
	fmt.Fprintf(&b, "- Amount: %s %s\n", formatMinor(in.Invoice.AmountMinor), in.Invoice.Currency)
	if !in.Invoice.DueDate.IsZero() {
		fmt.Fprintf(&b, "- Due date: %s\n", in.Invoice.DueDate.Format("2006-01-02"))
	}
	fmt.Fprintf(&b, "- Recorded payment status: %s\n", valueOr(in.Invoice.PaymentState, "recorded as open"))
	fmt.Fprintf(&b, "- Recorded collection status: %s\n\n", valueOr(in.Invoice.CollectionState, "open"))
	b.WriteString(positionSentence(in.Invoice) + "\n\n")
	b.WriteString("What our verified documents say\n")
	for _, ev := range in.Evidence {
		excerpt := truncateRunes(strings.TrimSpace(ev.Passage), excerptCap)
		fmt.Fprintf(&b, "- Box %s@%s p.%d: \"%s\"\n", ev.BoxFileID, ev.BoxVersionID, ev.Page, excerpt)
	}
	b.WriteString("\nYour messages we are responding to\n")
	n := 0
	for _, m := range in.Messages {
		if n >= composerMaxMessages {
			break
		}
		n++
		subj := strings.TrimSpace(m.Subject)
		if subj == "" {
			subj = "(no subject)"
		}
		fmt.Fprintf(&b, "- %s\n", truncateRunes(subj, 120))
	}
	b.WriteString("\nRequested next step\n")
	b.WriteString(nextActionSentence(in.Invoice, disputed) + "\n\n")
	b.WriteString("Kind regards,\nCHASE\n")
	return b.String()
}

// isDisputeClass reports whether the collection state calls for a
// neutral resolution request rather than a payment follow-up.
func isDisputeClass(state string) bool {
	s := strings.ToLower(state)
	return strings.Contains(s, "disput") || strings.Contains(s, "held") || strings.Contains(s, "paus")
}

func positionSentence(inv domain.Invoice) string {
	switch {
	case isDisputeClass(inv.CollectionState):
		return fmt.Sprintf("Invoice %s is recorded as disputed. We are writing to resolve the disagreement by reference to the documents below, not to demand payment.", inv.Number)
	case inv.PaymentState == domain.PaymentPaid:
		return fmt.Sprintf("Invoice %s is recorded as paid. We are writing to confirm the recorded position by reference to the documents below.", inv.Number)
	case inv.CollectionState != "":
		return fmt.Sprintf("Invoice %s is recorded as %s. We are writing by reference to the documents below.", inv.Number, inv.CollectionState)
	default:
		return fmt.Sprintf("Invoice %s is recorded as open. We are writing by reference to the documents below.", inv.Number)
	}
}

func nextActionSentence(inv domain.Invoice, disputed bool) string {
	switch {
	case disputed:
		return "Please reply identifying the specific item(s) you dispute, or confirming that you accept the invoice, referencing the documents above so we can resolve this promptly."
	case inv.CollectionState == domain.CollectionPaused:
		return "Please reply confirming how you would like us to proceed."
	case inv.PaymentState == domain.PaymentPaid:
		return "Please reply confirming receipt of this note."
	default:
		return "Please reply confirming how you would like to proceed."
	}
}

func composeExplanation(in DraftInputs) string {
	ids := make([]string, 0, len(in.Evidence))
	for _, ev := range in.Evidence {
		ids = append(ids, ev.ID)
	}
	return fmt.Sprintf(
		"%s: composed deterministically from invoice %s (amount %d %s minor units, due %s, payment %s, collection %s), %d correspondence message(s), and %d Box-verified evidence passage(s) [%s]. No model-generated wording is included in this release.",
		ComposerVersion, in.Invoice.Number, in.Invoice.AmountMinor, in.Invoice.Currency,
		in.Invoice.DueDate.Format("2006-01-02"), valueOr(in.Invoice.PaymentState, "open"),
		valueOr(in.Invoice.CollectionState, "open"), len(in.Messages), len(in.Evidence), strings.Join(ids, ", "))
}

func formatMinor(minor int64) string {
	sign := ""
	if minor < 0 {
		sign = "-"
		minor = -minor
	}
	return fmt.Sprintf("%s%d.%02d", sign, minor/100, minor%100)
}

func valueOr(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

func truncateRunes(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	if max <= 1 {
		return string(r[:max])
	}
	return string(r[:max-1]) + "…"
}
