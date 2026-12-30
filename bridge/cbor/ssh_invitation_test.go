package main

import (
	"testing"
	"time"
)

func TestSSHInvitationDeadline(t *testing.T) {
	now := time.Unix(100, 0)
	for _, tc := range []struct {
		raw     string
		allowed bool
	}{{"", true}, {"101", true}, {"100", false}, {"99", false}, {"invalid", false}} {
		if got := sshInvitationOpen(tc.raw, now); got != tc.allowed {
			t.Errorf("deadline %q: got %v want %v", tc.raw, got, tc.allowed)
		}
	}
}
