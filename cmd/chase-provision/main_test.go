package main

import "testing"

func TestRequireApprovalFailsClosedWithoutOwnerAuthorization(t *testing.T) {
	t.Setenv("CHASE_OWNER_AUTHORIZATION", "")
	if err := requireApproval(); err == nil {
		t.Fatal("external mutation allowed without Owner authorization")
	}
	t.Setenv("CHASE_OWNER_AUTHORIZATION", "approved")
	if err := requireApproval(); err != nil {
		t.Fatalf("approved mutation rejected: %v", err)
	}
}
