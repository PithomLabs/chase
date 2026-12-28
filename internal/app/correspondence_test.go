package app

import (
	"testing"

	"github.com/pithomlabs/chase/internal/providers"
)

func TestParseMailboxAddress(t *testing.T) {
	cases := []struct {
		raw  string
		want string
		ok   bool
	}{
		{"Gani Mendoza <gani.mendoza@gmail.com>", "gani.mendoza@gmail.com", true},
		{"billing@acme.test", "billing@acme.test", true},
		{"Billing Team <BILLING@ACME.TEST>", "billing@acme.test", true},
		{"  billing@acme.test  ", "billing@acme.test", true},
		{"<billing@acme.test>", "billing@acme.test", true},
		{"", "", false},
		{"not-an-address", "", false},
		{"a@example.com, b@example.com", "", false},
		{"A <a@example.com>, B <b@example.com>", "", false},
		{"Mallory <billing@acme.test.evil.com>", "billing@acme.test.evil.com", true},
	}
	for _, tc := range cases {
		got, ok := parseMailboxAddress(tc.raw)
		if got != tc.want || ok != tc.ok {
			t.Errorf("parseMailboxAddress(%q) = %q, %v; want %q, %v", tc.raw, got, ok, tc.want, tc.ok)
		}
	}
}

func TestEligibleAndDeriveFacts(t *testing.T) {
	msgs := []providers.GmailMessage{
		{ID: "msg-1", ThreadID: "t1", From: "Gani Mendoza <gani.mendoza@gmail.com>", Subject: "S1", Snippet: "one"},
		{ID: "msg-2", ThreadID: "t1", From: "mallory@example.com", Subject: "S2", Snippet: "two"},
		{ID: "msg-3", ThreadID: "t2", From: "gani.mendoza@gmail.com", Subject: "S3", Snippet: "three"},
		{ID: "msg-4", ThreadID: "t2", From: "Gani Mendoza <gani.mendoza@gmail.com>", Subject: "S4", Snippet: "four"},
		{ID: "msg-5", ThreadID: "t3", From: "Gani Mendoza <gani.mendoza@gmail.com>", Subject: "S5", Snippet: "five"},
		{ID: "msg-6", ThreadID: "t3", From: "Gani Mendoza <gani.mendoza@gmail.com>", Subject: "S6", Snippet: "six"},
	}
	eligible := eligibleClientMessages(msgs, "gani.mendoza@gmail.com")
	if len(eligible) != 5 {
		t.Fatalf("eligible = %d, want 5", len(eligible))
	}
	facts := deriveDisputeFacts(eligible)
	if len(facts) != 4 {
		t.Fatalf("facts = %d, want cap 4", len(facts))
	}
	wantIDs := []string{"msg-1", "msg-3", "msg-4", "msg-5"}
	for i, id := range wantIDs {
		if facts[i].SourceMessage != id {
			t.Fatalf("fact %d source = %q, want %q (order preserved)", i, facts[i].SourceMessage, id)
		}
	}
	if facts[0].Fact != "S1: one" || facts[0].SourceThread != "t1" {
		t.Fatalf("fact[0] = %+v", facts[0])
	}
	if got := eligibleClientMessages(msgs, ""); len(got) != 0 {
		t.Fatalf("empty authorized matched %d, want 0", len(got))
	}
}
