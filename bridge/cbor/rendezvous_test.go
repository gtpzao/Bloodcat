package main

import (
	"context"
	"testing"
	"testing/synctest"
)

func TestBloodcatRendezvousLifecycle(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		id := rvNew()
		done := make(chan int32, 1)
		go func() { done <- rvSend(id, 123) }()
		synctest.Wait()
		select {
		case <-done:
			t.Fatal("buffered send unexpectedly finished")
		default:
		}
		if v := rvRecv(id, context.Background()); v != 123 {
			t.Fatalf("token %d", v)
		}
		if v := <-done; v != 0 {
			t.Fatalf("send %d", v)
		}
		go func() { done <- rvSend(id, 124) }()
		synctest.Wait()
		if rvClose(id) != 0 || rvClose(id) != -1 || rvLookup(id) != nil {
			t.Fatal("close not atomic")
		}
		if v := <-done; v != -1 {
			t.Fatalf("blocked sender %d", v)
		}
		if rvSend(id, 999) != -1 || rvRecv(id, context.Background()) != -1 {
			t.Fatal("closed handle accepted")
		}
	})
	synctest.Test(t, func(t *testing.T) {
		id := rvNew()
		done := make(chan int64, 1)
		ctx, cancel := context.WithCancel(context.Background())
		go func() { done <- rvRecv(id, ctx) }()
		synctest.Wait()
		cancel()
		if v := <-done; v != -2 {
			t.Fatalf("cancel %d", v)
		}
		go func() { done <- rvRecv(id, context.Background()) }()
		synctest.Wait()
		if rvSend(id, 125) != 0 {
			t.Fatal("cancel closed rendezvous")
		}
		if v := <-done; v != 125 {
			t.Fatalf("next receive %d", v)
		}
		go func() { done <- rvRecv(id, context.Background()) }()
		synctest.Wait()
		if rvClose(id) != 0 {
			t.Fatal("close")
		}
		if v := <-done; v != -1 {
			t.Fatalf("blocked receiver %d", v)
		}
		if rvRecv(id, ctx) != -2 {
			t.Fatal("pre-cancelled context must precede closure")
		}
	})
}
