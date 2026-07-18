package engine

import (
	"bas-supervisor/internal/model"
	"bas-supervisor/internal/safeguard"
	"container/heap"
	"context"
	"runtime"
	"sync"
	"time"
)

// pollWorkerCount returns the number of worker goroutines per network: 4 × GOMAXPROCS, minimum 4.
func pollWorkerCount() int {
	n := runtime.GOMAXPROCS(0) * 4
	if n < 4 {
		n = 4
	}
	return n
}

// pollScheduler replaces per-device-per-scan-group goroutines with a bounded worker pool.
// One scheduler goroutine maintains a min-heap of (device, scan-group, nextDue) items;
// N worker goroutines execute the actual poll calls. This keeps goroutine count flat as
// the number of devices grows — 10 K devices on one network still has only 4×GOMAXPROCS+1
// goroutines instead of 10 K+ goroutines blocked on individual tickers.
type pollScheduler struct {
	mu    sync.Mutex
	h     schedHeap
	byDev map[string][]*schedItem // device path → its scan jobs (for O(1) removal)

	wake  chan struct{} // nudges the scheduler goroutine when the heap changes
	jobCh chan func()   // work items drained by workers

	wg sync.WaitGroup
}

// schedItem is one (device, scan-rate-group) entry in the scheduler heap.
type schedItem struct {
	devicePath string
	poller     *devicePoller
	rate       time.Duration
	points     []*model.Point
	devCtx     context.Context // device-scoped context; item is discarded when cancelled
	nextDue    time.Time
	index      int // heap position; -1 when not in heap (e.g. in-flight or removed)
}

// ---- container/heap interface ----

type schedHeap []*schedItem

func (h schedHeap) Len() int            { return len(h) }
func (h schedHeap) Less(i, j int) bool { return h[i].nextDue.Before(h[j].nextDue) }
func (h schedHeap) Swap(i, j int) {
	h[i], h[j] = h[j], h[i]
	h[i].index = i
	h[j].index = j
}
func (h *schedHeap) Push(x any) {
	n := len(*h)
	it := x.(*schedItem)
	it.index = n
	*h = append(*h, it)
}
func (h *schedHeap) Pop() any {
	old := *h
	n := len(old)
	it := old[n-1]
	old[n-1] = nil
	it.index = -1
	*h = old[:n-1]
	return it
}

// newPollScheduler starts N worker goroutines and one scheduler goroutine under ctx.
// ctx is typically a network-scoped context derived from the engine context; cancelling
// it stops all goroutines cleanly.
func newPollScheduler(ctx context.Context) *pollScheduler {
	n := pollWorkerCount()
	s := &pollScheduler{
		byDev: make(map[string][]*schedItem),
		wake:  make(chan struct{}, 1),
		jobCh: make(chan func(), n*2),
	}
	for i := 0; i < n; i++ {
		s.wg.Add(1)
		go s.worker(ctx)
	}
	s.wg.Add(1)
	go s.runScheduler(ctx)
	return s
}

func (s *pollScheduler) worker(ctx context.Context) {
	defer s.wg.Done()
	for {
		select {
		case fn, ok := <-s.jobCh:
			if !ok {
				return
			}
			fn()
		case <-ctx.Done():
			return
		}
	}
}

func (s *pollScheduler) nudge() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func (s *pollScheduler) runScheduler(ctx context.Context) {
	defer s.wg.Done()
	var t *time.Timer
	defer func() {
		if t != nil {
			t.Stop()
		}
	}()

	for {
		s.mu.Lock()
		var delay time.Duration
		if len(s.h) == 0 {
			delay = time.Hour // nothing scheduled; park until nudged
		} else {
			delay = time.Until(s.h[0].nextDue)
		}
		s.mu.Unlock()

		if delay <= 0 {
			if s.dispatchDue(ctx) {
				// Pool was saturated; wait for a worker to finish and nudge rather
				// than busy-looping.
				select {
				case <-s.wake:
				case <-ctx.Done():
					return
				}
			}
			continue
		}

		if t == nil {
			t = time.NewTimer(delay)
		} else {
			if !t.Stop() {
				select {
				case <-t.C:
				default:
				}
			}
			t.Reset(delay)
		}

		select {
		case <-t.C:
			s.dispatchDue(ctx)
		case <-s.wake:
			// Heap changed — recalculate delay.
		case <-ctx.Done():
			return
		}
	}
}

// dispatchDue pops all items whose nextDue ≤ now and submits them to the worker pool.
// Returns true if the pool was saturated (jobCh full), signalling the caller to wait.
func (s *pollScheduler) dispatchDue(ctx context.Context) (saturated bool) {
	now := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()

	for len(s.h) > 0 && !s.h[0].nextDue.After(now) {
		item := heap.Pop(&s.h).(*schedItem)
		if item.devCtx.Err() != nil {
			continue // device was removed; discard
		}
		it := item
		fn := func() {
			safeguard.Try("engine.scheduler.poll", func() {
				it.poller.pollAndPublish(it.devCtx, it.points)
			})
			// Re-schedule after poll completes (whether successful or faulted).
			s.mu.Lock()
			if it.devCtx.Err() == nil {
				it.nextDue = time.Now().Add(it.rate)
				heap.Push(&s.h, it)
			}
			s.mu.Unlock()
			s.nudge()
		}
		select {
		case s.jobCh <- fn:
		default:
			// Pool saturated — re-push and signal caller to back off.
			item.nextDue = now
			heap.Push(&s.h, item)
			saturated = true
			return
		}
	}
	return
}

// addDevice registers a device's scan groups with the scheduler for immediate polling.
// Replaces stale entries if the device was previously registered (restart scenario).
func (s *pollScheduler) addDevice(path string, poller *devicePoller, devCtx context.Context) {
	s.mu.Lock()
	defer s.mu.Unlock()
	// Remove any stale items.
	for _, old := range s.byDev[path] {
		if old.index >= 0 {
			heap.Remove(&s.h, old.index)
		}
	}
	items := make([]*schedItem, 0, len(poller.scanGroups))
	for rate, pts := range poller.scanGroups {
		it := &schedItem{
			devicePath: path,
			poller:     poller,
			rate:       rate,
			points:     pts,
			devCtx:     devCtx,
			nextDue:    time.Now(), // poll immediately on first add
			index:      -1,
		}
		heap.Push(&s.h, it)
		items = append(items, it)
	}
	s.byDev[path] = items
	s.nudge()
}

// removeDevice pulls all scan jobs for path out of the heap immediately.
// In-flight items (already popped and executing) are handled by the devCtx check
// in the worker closure, so they are not double-scheduled after completion.
func (s *pollScheduler) removeDevice(path string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, it := range s.byDev[path] {
		if it.index >= 0 {
			heap.Remove(&s.h, it.index)
		}
	}
	delete(s.byDev, path)
}

// stop waits for all scheduler and worker goroutines to exit.
// The context passed to newPollScheduler must be cancelled before calling stop.
func (s *pollScheduler) stop() {
	s.wg.Wait()
}
