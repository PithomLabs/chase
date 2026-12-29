package app

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/pithomlabs/chase/internal/domain"
	"github.com/pithomlabs/chase/internal/providers"
	"github.com/pithomlabs/chase/internal/store"
)

func composerFixture() DraftInputs {
	return DraftInputs{
		Invoice: domain.Invoice{
			Number: "INV-001", AmountMinor: 123456, Currency: "USD",
			DueDate:      time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC),
			PaymentState: domain.PaymentUnpaid, CollectionState: domain.CollectionDisputed,
		},
		Client: domain.Client{Name: "Acme Studio", ContactEmail: "billing@acme.test"},
		Evidence: []domain.EvidenceRef{{
			ID: "ev-1", BoxFileID: "boxfile1", BoxVersionID: "v3", Page: 2,
			Passage: "The governing rate is 4% per annum from the due date.",
		}},
		Messages: []store.GmailMessageFull{{
			GmailMessageRef: domain.GmailMessageRef{ID: "m1", Subject: "Invoice INV-001 query"},
		}},
	}
}

func TestComposerDeterministicAndProvenance(t *testing.T) {
	in := composerFixture()
	a := ComposeDraft(in)
	b := ComposeDraft(in)
	if !reflect.DeepEqual(a, b) {
		t.Fatalf("composer nondeterministic:\n%+v\n%+v", a, b)
	}
	if err := providers.ValidateInferenceResponse(a); err != nil {
		t.Fatalf("composed draft invalid: %v", err)
	}
	for _, want := range []string{
		"1234.56 USD", "2026-02-01", "disputed",
		"The governing rate is 4% per annum from the due date.",
		"boxfile1@v3 p.2", "Acme Studio", "Invoice INV-001 query",
	} {
		if !strings.Contains(a.Body, want) && !strings.Contains(a.Subject, want) && !strings.Contains(a.Explanation, want) {
			t.Fatalf("draft missing provenance %q\nbody:\n%s", want, a.Body)
		}
	}
	if !strings.Contains(a.Subject, "Re: Invoice INV-001 — resolving the disputed invoice") {
		t.Fatalf("subject = %q, want synthesized dispute subject", a.Subject)
	}
}

func TestComposerDisputeAwareNoPaymentDemand(t *testing.T) {
	demands := []string{"please pay", "pay immediately", "pay now", "payment is due", "must be settled", "amount due"}
	for _, state := range []string{domain.CollectionDisputed, "held", domain.CollectionPaused} {
		in := composerFixture()
		in.Invoice.CollectionState = state
		out := ComposeDraft(in)
		lower := strings.ToLower(out.Body)
		for _, d := range demands {
			if strings.Contains(lower, d) {
				t.Fatalf("state %q: demand phrase %q in body:\n%s", state, d, out.Body)
			}
		}
		if !strings.Contains(lower, "please reply") {
			t.Fatalf("state %q: missing neutral next step:\n%s", state, out.Body)
		}
	}
	// Disputed specifically asks resolution, not payment.
	out := ComposeDraft(composerFixture())
	if !strings.Contains(out.Body, "specific item(s) you dispute") {
		t.Fatalf("disputed draft lacks resolution request:\n%s", out.Body)
	}
}

func TestComposerBudgetsAtMaxInputs(t *testing.T) {
	in := composerFixture()
	in.Invoice.CollectionState = ""
	for i := 0; i < 8; i++ {
		in.Evidence = append(in.Evidence, domain.EvidenceRef{
			ID: "ev-x", BoxFileID: "f", BoxVersionID: "v1", Page: 1,
			Passage: strings.Repeat("evidence words ", 400),
		})
		in.Messages = append(in.Messages, store.GmailMessageFull{
			GmailMessageRef: domain.GmailMessageRef{ID: "mx", Subject: strings.Repeat("long subject ", 40)},
		})
	}
	out := ComposeDraft(in)
	if err := providers.ValidateInferenceResponse(out); err != nil {
		t.Fatalf("max-input draft invalid: %v", err)
	}
	if len(out.Body) > composerBodyBudget {
		t.Fatalf("body %d bytes exceeds composer budget %d", len(out.Body), composerBodyBudget)
	}
	if len(out.Subject) > 256 {
		t.Fatalf("subject %d bytes exceeds 256", len(out.Subject))
	}
	if !strings.Contains(out.Limitations, "truncated") {
		t.Fatal("expected truncation disclosure in limitations at max inputs")
	}
}

func TestComposerPaidAndUnknownStates(t *testing.T) {
	in := composerFixture()
	in.Invoice.PaymentState = domain.PaymentPaid
	in.Invoice.CollectionState = ""
	out := ComposeDraft(in)
	if !strings.Contains(out.Body, "recorded as paid") {
		t.Fatalf("paid position missing:\n%s", out.Body)
	}
	in.Invoice.CollectionState = "some-custom-state"
	out = ComposeDraft(in)
	if !strings.Contains(out.Body, "some-custom-state") {
		t.Fatalf("unknown state not rendered factually:\n%s", out.Body)
	}
}
