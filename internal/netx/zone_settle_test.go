// SPDX-License-Identifier: GPL-3.0-only
// Copyright © 2026 infraBuilder SASU and contributors

package netx_test

import (
	"net"
	"sync/atomic"
	"testing"
	"time"
)

// TestSettledCountersWaitForTheAcceptLag pins the window behind B-096. A
// TCP connection is established by the kernel from the listen backlog, so
// a dialer (the test proxy) can be told "connected" while the listener's
// Accept has not returned yet: the proxy has counted a tunnel, the origin
// has not counted the connection.
func TestSettledCountersWaitForTheAcceptLag(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })

	var tunnels, accepted atomic.Int64
	c, err := net.Dial("tcp", l.Addr().String())
	if err != nil {
		t.Fatalf("the kernel refused a connection the listener has not accepted: %v", err)
	}
	t.Cleanup(func() { _ = c.Close() })
	tunnels.Add(1) // what the proxy does as soon as its dial returned
	if accepted.Load() != 0 {
		t.Fatal("the premise is wrong: the origin counted before accepting")
	}

	// The origin's Accept loop runs a little later.
	go func() {
		time.Sleep(50 * time.Millisecond)
		if conn, err := l.Accept(); err == nil {
			accepted.Add(1)
			_ = conn.Close()
		}
	}()

	a, tn := settledCounters(accepted.Load, tunnels.Load, 10*time.Second)
	if a != 1 || tn != 1 {
		t.Errorf("settled on %d accepted for %d tunnels, want 1 for 1", a, tn)
	}
}

// TestSettledCountersNeverWaitOutABypass: a connection the origin accepted
// that no tunnel carried is the very thing the proof exists to catch. It
// is returned at once, so the assertion sees it.
func TestSettledCountersNeverWaitOutABypass(t *testing.T) {
	var tunnels, accepted atomic.Int64
	accepted.Store(2)
	tunnels.Store(1)
	start := time.Now()
	a, tn := settledCounters(accepted.Load, tunnels.Load, 10*time.Second)
	if a != 2 || tn != 1 {
		t.Errorf("got %d accepted for %d tunnels, want 2 for 1", a, tn)
	}
	if time.Since(start) > time.Second {
		t.Errorf("a bypass was waited on for %v", time.Since(start))
	}
}

// TestSettledCountersGiveUpHonestly: when a tunnel never gets its
// connection the snapshot returns what is true, so the assertion fails
// with the real numbers instead of hanging.
func TestSettledCountersGiveUpHonestly(t *testing.T) {
	var tunnels, accepted atomic.Int64
	tunnels.Store(2)
	accepted.Store(1)
	a, tn := settledCounters(accepted.Load, tunnels.Load, 30*time.Millisecond)
	if a != 1 || tn != 2 {
		t.Errorf("got %d accepted for %d tunnels, want the raw 1 for 2", a, tn)
	}
}
