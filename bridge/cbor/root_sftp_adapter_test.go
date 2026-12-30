package main

import (
	"context"
	"github.com/pkg/sftp"
	"testing"
	"time"
)

func TestRootSFTPCreatedNotificationPreservesRequest(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	h := &rootSFTPBridge{ctx: ctx, requests: make(chan *rootedRequest), pending: make(map[uint64]*rootedRequest)}
	r := sftp.NewRequest("Mkdir", "original")
	r.Target = "original-target"
	done := make(chan error, 1)
	go func() { _, e := h.requestWithTarget(r, "Created", "created-path"); done <- e }()
	select {
	case q := <-h.requests:
		if q.Method != "Created" || q.Path != r.Filepath || q.Target != "created-path" {
			t.Errorf("notification mismatch: %s %s %s", q.Method, q.Path, q.Target)
		}
		q.reply <- rootedPlan{Status: "allowed"}
	case <-ctx.Done():
		t.Fatal("notification timed out")
	}
	if e := <-done; e != nil {
		t.Fatal(e)
	}
	if r.Target != "original-target" {
		t.Fatal("original request was mutated")
	}
}
