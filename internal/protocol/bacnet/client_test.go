package bacnet

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sync"
	"testing"
	"time"
)

// TestReserveInvokeIDConcurrentNoCollision exercises reserveInvokeID under
// heavy concurrent contention (many workers, far more reservations than the
// 256-value invoke-ID space) and asserts no two concurrently in-flight
// reservations ever collide on the same ID — the bug this fix closes:
// allocating an ID and registering it in c.inflight used to happen under
// separate lock acquisitions, leaving a window for two callers to both claim
// the same free ID before either registered it.
func TestReserveInvokeIDConcurrentNoCollision(t *testing.T) {
	c, err := NewClient(0)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	defer c.Close()

	const workers = 50
	const itersPerWorker = 20
	var wg sync.WaitGroup
	errCh := make(chan error, workers*itersPerWorker)

	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < itersPerWorker; i++ {
				p := &pending{ch: make(chan []byte, 1)}
				id := c.reserveInvokeID(p)

				// Hold the slot briefly to maximize contention against other
				// workers racing for the same shrinking pool of free IDs.
				time.Sleep(time.Millisecond)

				c.mu.Lock()
				if c.inflight[id] != p {
					errCh <- fmt.Errorf("invoke id %d was overwritten by another reservation while still in flight", id)
				}
				delete(c.inflight, id)
				c.mu.Unlock()
			}
		}()
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Error(err)
	}
}

// TestRequestRespectsContextWhenSemaphoreFull verifies that once the
// per-network concurrency semaphore (reqSem) is saturated, Request() blocks
// waiting for a free slot but still honors the caller's context deadline
// rather than hanging indefinitely.
func TestRequestRespectsContextWhenSemaphoreFull(t *testing.T) {
	c, err := NewClient(0)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	defer c.Close()

	for i := 0; i < cap(c.reqSem); i++ {
		c.reqSem <- struct{}{}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	apdu := ConfirmedReqHeader(0, ServiceReadProperty)
	addr := &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 1}

	start := time.Now()
	_, err = c.Request(ctx, addr, apdu, nil)
	elapsed := time.Since(start)

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected context.DeadlineExceeded while semaphore is saturated, got %v", err)
	}
	if elapsed > time.Second {
		t.Fatalf("Request took too long to respect context deadline: %s", elapsed)
	}
}
