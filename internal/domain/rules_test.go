package domain

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestResolveGoverningSOWSingleMatch(t *testing.T) {
	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	sows := []GoverningSOW{
		{ID: "sow-1", TenantID: "t1", ClientID: "c1", DocumentID: "d1",
			BoxFileID: "box-1", BoxVersionID: "v1", EffectiveFrom: now.AddDate(0, -1, 0),
			EffectiveTo: now.AddDate(1, 0, 0), Active: true, Verified: true},
	}
	got, err := ResolveGoverningSOW("t1", "c1", now, sows)
	if err != nil || got.ID != "sow-1" {
		t.Fatalf("ResolveGoverningSOW = %+v, %v", got, err)
	}
}

func TestResolveGoverningSOWFailClosed(t *testing.T) {
	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	cases := []struct {
		name string
		sows []GoverningSOW
		want error
	}{
		{"none", nil, ErrNoGoverningSOW},
		{"expired", []GoverningSOW{{ID: "old", TenantID: "t1", ClientID: "c1", DocumentID: "d1",
			BoxFileID: "b", BoxVersionID: "v", EffectiveFrom: now.AddDate(-2, 0, 0),
			EffectiveTo: now.AddDate(-1, 0, 0), Active: true, Verified: true}}, ErrNoGoverningSOW},
		{"wrong tenant", []GoverningSOW{{ID: "other", TenantID: "t2", ClientID: "c1", DocumentID: "d1",
			BoxFileID: "b", BoxVersionID: "v", EffectiveFrom: now.AddDate(-1, 0, 0), Active: true, Verified: true}}, ErrNoGoverningSOW},
		{"ambiguous", []GoverningSOW{
			{ID: "a", TenantID: "t1", ClientID: "c1", DocumentID: "d1", BoxFileID: "b1", BoxVersionID: "v1",
				EffectiveFrom: now.AddDate(-1, 0, 0), Active: true, Verified: true},
			{ID: "b", TenantID: "t1", ClientID: "c1", DocumentID: "d2", BoxFileID: "b2", BoxVersionID: "v2",
				EffectiveFrom: now.AddDate(-1, 0, 0), Active: true, Verified: true},
		}, ErrAmbiguousGoverningSOW},
		{"unverified", []GoverningSOW{{ID: "u", TenantID: "t1", ClientID: "c1", DocumentID: "d1",
			BoxFileID: "b", BoxVersionID: "v", EffectiveFrom: now.AddDate(-1, 0, 0), Active: true, Verified: false}}, ErrUnverifiedEvidence},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ResolveGoverningSOW("t1", "c1", now, tc.sows)
			if !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestValidateEvidenceTenantAndSourceIdentity(t *testing.T) {
	doc := Document{ID: "d1", TenantID: "t1", BoxFileID: "f1", BoxVersionID: "v1",
		ContentHash: "hash1", Verified: true}
	good := EvidenceRef{ID: "e1", TenantID: "t1", DocumentID: "d1", BoxFileID: "f1",
		BoxVersionID: "v1", ContentHash: "hash1", Page: 2, Section: "3.2",
		Passage: "Net 15 applies to disputed invoices.", Verified: true}
	if err := ValidateEvidence("t1", []EvidenceRef{good}, map[string]Document{"d1": doc}); err != nil {
		t.Fatalf("valid evidence rejected: %v", err)
	}
	cross := good
	cross.TenantID = "t2"
	if err := ValidateEvidence("t1", []EvidenceRef{cross}, map[string]Document{"d1": doc}); !errors.Is(err, ErrCrossTenant) {
		t.Fatalf("cross-tenant err = %v, want ErrCrossTenant", err)
	}
	stale := good
	stale.BoxVersionID = "v2"
	if err := ValidateEvidence("t1", []EvidenceRef{stale}, map[string]Document{"d1": doc}); !errors.Is(err, ErrUnverifiedEvidence) {
		t.Fatalf("stale version err = %v, want ErrUnverifiedEvidence", err)
	}
	unverifiedDoc := doc
	unverifiedDoc.Verified = false
	if err := ValidateEvidence("t1", []EvidenceRef{good}, map[string]Document{"d1": unverifiedDoc}); !errors.Is(err, ErrUnverifiedEvidence) {
		t.Fatalf("unverified document err = %v, want ErrUnverifiedEvidence", err)
	}
}

func TestApprovalDigestBindsExactPayloadAndTTL(t *testing.T) {
	now := time.Date(2026, 12, 27, 0, 0, 0, 0, time.UTC)
	invoice := Invoice{ID: "inv1", TenantID: "t1", ClientID: "c1", Number: "INV-001", Revision: 3}
	client := Client{ID: "c1", TenantID: "t1", ContactEmail: "billing@acme.test"}
	binding := DeliveryBinding{From: "CHASE <onboarding@resend.dev>", Provider: "resend", Mode: "resend", ProviderVersion: "resend:v1"}
	payload := ApprovalPayloadFor("t1", "owner@chase.test", invoice, client, "send_gmail_reply", "Re: Invoice INV-001", "Hello Acme", binding, MessageIDFor("prop1", binding.From), "", "")
	approval, err := NewApproval("t1", "owner@chase.test", "prop1", payload, now)
	if err != nil {
		t.Fatal(err)
	}
	if approval.PayloadDigest == "" || len(ShortDigest(approval.PayloadDigest)) != 8 {
		t.Fatalf("digest missing: %+v", approval)
	}
	if !approval.ExpiresAt.Equal(now.Add(24 * time.Hour)) {
		t.Fatalf("expiry = %v, want 24h", approval.ExpiresAt)
	}
	if err := ValidateApprovalForSend(approval, payload, now.Add(time.Hour)); err != nil {
		t.Fatalf("valid approval rejected: %v", err)
	}
	changed := payload
	changed.Body = "Hello Acme, changed."
	if err := ValidateApprovalForSend(approval, changed, now.Add(time.Hour)); !errors.Is(err, ErrApprovalPayloadChanged) {
		t.Fatalf("changed body err = %v, want ErrApprovalPayloadChanged", err)
	}
	changedSubject := payload
	changedSubject.Subject = "Re: something else"
	if err := ValidateApprovalForSend(approval, changedSubject, now.Add(time.Hour)); !errors.Is(err, ErrApprovalPayloadChanged) {
		t.Fatalf("changed subject err = %v, want ErrApprovalPayloadChanged", err)
	}
	if err := ValidateApprovalForSend(approval, payload, now.Add(24*time.Hour)); !errors.Is(err, ErrApprovalExpired) {
		t.Fatalf("expired err = %v, want ErrApprovalExpired", err)
	}
	approval.Status = ApprovalConsumed
	if err := ValidateApprovalForSend(approval, payload, now.Add(time.Hour)); !errors.Is(err, ErrApprovalConsumed) {
		t.Fatalf("consumed err = %v, want ErrApprovalConsumed", err)
	}
}

func TestPaymentClaimNeverMarksPaid(t *testing.T) {
	msg := GmailMessageRef{ID: "m1", Subject: "I already paid this invoice", Snippet: "Paid in full"}
	if got := PaymentStateAfterCorrespondence(PaymentUnpaid, msg); got != PaymentUnpaid {
		t.Fatalf("payment state = %q, want unpaid", got)
	}
}

func TestEscalatePausesWithoutApproval(t *testing.T) {
	inv := Invoice{ID: "inv1", CollectionState: CollectionDisputed, Revision: 2}
	if err := Escalate(&inv, "", time.Now()); !errors.Is(err, ErrEscalationReasonRequired) {
		t.Fatalf("empty reason err = %v, want ErrEscalationReasonRequired", err)
	}
	if err := Escalate(&inv, "Owner requested pause", time.Now()); err != nil {
		t.Fatal(err)
	}
	if inv.CollectionState != CollectionPaused || inv.Revision != 3 {
		t.Fatalf("invoice = %+v, want paused with revision 3", inv)
	}
}

func TestValidateProposalRejectsStaleAndCrossTenant(t *testing.T) {
	invoice := Invoice{ID: "inv1", TenantID: "t1", ClientID: "c1", Revision: 2}
	doc := Document{ID: "d1", TenantID: "t1", BoxFileID: "f1", BoxVersionID: "v1", ContentHash: "h1", Verified: true}
	ev := EvidenceRef{ID: "e1", TenantID: "t1", DocumentID: "d1", BoxFileID: "f1",
		BoxVersionID: "v1", ContentHash: "h1", Page: 1, Passage: "Clause text", Verified: true}
	valid := AgentProposal{
		RunRef: "run1", InvoiceRef: "inv1", BaseRevision: 2,
		DisputeFacts: []DisputeFact{{Fact: "Client disputes amount", SourceMessage: "m1", SourceThread: "th1"}},
		EvidenceRefs: []EvidenceRef{ev}, Subject: "Re: invoice", Body: "Response",
		Action: "send_gmail_reply",
	}
	if err := ValidateProposal(valid, "t1", invoice, map[string]Document{"d1": doc}); err != nil {
		t.Fatalf("valid proposal rejected: %v", err)
	}
	stale := valid
	stale.BaseRevision = 1
	if err := ValidateProposal(stale, "t1", invoice, map[string]Document{"d1": doc}); !errors.Is(err, ErrInvalidProposal) {
		t.Fatalf("stale proposal err = %v, want ErrInvalidProposal", err)
	}
	cross := valid
	cross.EvidenceRefs = []EvidenceRef{ev}
	cross.EvidenceRefs[0].TenantID = "t2"
	if err := ValidateProposal(cross, "t1", invoice, map[string]Document{"d1": doc}); !errors.Is(err, ErrCrossTenant) {
		t.Fatalf("cross-tenant proposal err = %v, want ErrCrossTenant", err)
	}
	missingSource := valid
	missingSource.DisputeFacts = []DisputeFact{{Fact: "unsupported"}}
	if err := ValidateProposal(missingSource, "t1", invoice, map[string]Document{"d1": doc}); !errors.Is(err, ErrInvalidProposal) {
		t.Fatalf("missing source err = %v, want ErrInvalidProposal", err)
	}
}

func TestBlockedMessagesAreSpecific(t *testing.T) {
	want := map[string]string{
		BlockedGmailExpired:             "Gmail authorization expired",
		BlockedBoxUnverifiable:          "Box document unverifiable",
		BlockedPineconeNoCandidate:      "No matching evidence found",
		BlockedGoverningSOWAmbiguous:    "Governing SOW ambiguous",
		BlockedGoverningEvidenceMissing: "No governing agreement found",
		BlockedApprovalPayloadChanged:   "Approved message changed",
		BlockedGmailOutcomeUnknown:      "Gmail send outcome UNKNOWN",
	}
	for reason, fragment := range want {
		if got := BlockedMessage(reason); !strings.Contains(got, fragment) {
			t.Errorf("BlockedMessage(%q) = %q, want contains %q", reason, got, fragment)
		}
	}
}

func TestApprovalDigestBindsCompleteDeliveryIntent(t *testing.T) {
	invoice := Invoice{ID: "inv1", TenantID: "t1", ClientID: "c1", Number: "INV-001", Revision: 3}
	client := Client{ID: "c1", TenantID: "t1", ContactEmail: "billing@acme.test"}
	binding := DeliveryBinding{From: "CHASE <onboarding@resend.dev>", Provider: "resend", Mode: "resend", ProviderVersion: "resend:v1"}
	mk := func(b DeliveryBinding, msgID, irt, refs string) ApprovalPayload {
		return ApprovalPayloadFor("t1", "owner@chase.test", invoice, client, "send_email", "Re: INV-001", "Body", b, msgID, irt, refs)
	}
	base := mk(binding, MessageIDFor("prop9", binding.From), "", "")
	baseDigest, err := ComputeApprovalDigest(base)
	if err != nil {
		t.Fatal(err)
	}
	mutations := map[string]ApprovalPayload{}
	m := binding
	m.From = "CHASE <other@pithomlabs.com>"
	mutations["from"] = mk(m, base.MessageID, "", "")
	m = binding
	m.Provider = "gmail"
	mutations["provider"] = mk(m, base.MessageID, "", "")
	m = binding
	m.Mode = "local"
	mutations["mode"] = mk(m, base.MessageID, "", "")
	m = binding
	m.ProviderVersion = "resend:v2"
	mutations["provider_version"] = mk(m, base.MessageID, "", "")
	mutations["message_id"] = mk(binding, MessageIDFor("prop10", binding.From), "", "")
	mutations["in_reply_to"] = mk(binding, base.MessageID, "<a@x.test>", "")
	mutations["references"] = mk(binding, base.MessageID, "", "<a@x.test>")
	p := base
	p.Cc = []string{"cc@acme.test"}
	mutations["cc"] = p
	p = base
	p.Bcc = []string{"bcc@acme.test"}
	mutations["bcc"] = p
	p = base
	p.HtmlBody = "<p>Body</p>"
	mutations["html_body"] = p
	for name, mutated := range mutations {
		d, err := ComputeApprovalDigest(mutated)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if d == baseDigest {
			t.Errorf("%s drift did not change digest", name)
		}
	}
	// nil and empty recipient lists canonicalize identically.
	p = base
	p.Cc, p.Bcc = nil, nil
	d, err := ComputeApprovalDigest(p)
	if err != nil {
		t.Fatal(err)
	}
	if d != baseDigest {
		t.Errorf("nil cc/bcc digest differs from empty-list digest")
	}
	// Missing binding identity is invalid, never silently unbound.
	p = base
	p.From = ""
	if _, err := ComputeApprovalDigest(p); err == nil {
		t.Error("empty From accepted into digest")
	}
	// Message-ID derivation: sender domain, display name stripped.
	if got := MessageIDFor("prop9", "CHASE <onboarding@resend.dev>"); got != "chase-prop9@resend.dev" {
		t.Errorf("MessageIDFor = %q", got)
	}
	if got := MessageIDFor("prop9", "plain"); got != "chase-prop9@chase.local" {
		t.Errorf("MessageIDFor fallback = %q", got)
	}
	// Distinct cycles get distinct Message-IDs; same cycle stable.
	if MessageIDFor("prop9", binding.From) != MessageIDFor("prop9", binding.From) {
		t.Error("same-cycle Message-ID unstable")
	}
}
