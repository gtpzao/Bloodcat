package enginecore

import (
	"bytes"
	"tailscale.com/types/key"
	"testing"
	"testing/synctest"
	"time"
)

func TestDERPQueueLifecycle(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		q := NewDERPQueue(nil)
		k := key.NewNode().Public()
		pkt := []byte{1, 2, 3}
		result := make(chan bool, 1)
		go func() { result <- q.Dispatch(1, k, pkt) }()
		synctest.Wait()
		pkt[0] = 9
		ev, ok := q.Next(time.Second)
		if !ok || ev.Source != k || ev.Region != 1 || !bytes.Equal(ev.Packet, []byte{1, 2, 3}) {
			t.Fatal("borrowed packet changed")
		}
		if !q.Respond(ev.ID, true) || q.Respond(ev.ID, false) {
			t.Fatal("response ownership")
		}
		if !<-result {
			t.Fatal("handled reply lost")
		}
		go func() { result <- q.Dispatch(1, k, pkt) }()
		synctest.Wait()
		q.Close()
		if <-result {
			t.Fatal("close must fail closed")
		}
		if _, ok := q.Next(time.Second); ok {
			t.Fatal("closed queue delivered")
		}
	})
}
func TestDERPQueueTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		q := NewDERPQueue(nil)
		defer q.Close()
		result := make(chan bool, 1)
		go func() { result <- q.Dispatch(1, key.NewNode().Public(), []byte{1}) }()
		synctest.Wait()
		time.Sleep(2 * time.Second)
		if <-result {
			t.Fatal("timeout must fail closed")
		}
		if _, ok := q.Next(time.Millisecond); ok {
			t.Fatal("expired event delivered")
		}
	})
}
