package engine

import (
	"bas-supervisor/internal/bus"
	"bas-supervisor/internal/model"
	"bas-supervisor/internal/protocol"
	"bas-supervisor/internal/safeguard"
	"context"
	"log"
	"sync"
	"time"
)

// backoffBase is the initial delay before retrying a device after a failed
// poll; each consecutive failure doubles the delay up to backoffMax.
const (
	backoffBase = 2 * time.Second
	backoffMax  = 5 * time.Minute
)

// devicePoller manages the read loop for one device.
// Points are split into scan-rate groups (batched via ReadPropertyMultiple)
// and COV points (subscribed and forwarded as they arrive).
type devicePoller struct {
	driver     protocol.Driver
	devicePath string
	bus        *bus.Bus
	scanGroups map[time.Duration][]*model.Point
	covPoints  []*model.Point

	// backoff state is shared across all of this device's scan-rate-group
	// goroutines, since they all poll the same physical device and should
	// back off together rather than independently.
	backoffMu        sync.Mutex
	consecutiveFails int
	nextEligible     time.Time
	inBackoff        bool
}

func newDevicePoller(driver protocol.Driver, devicePath string, points []*model.Point, b *bus.Bus) *devicePoller {
	p := &devicePoller{
		driver:     driver,
		devicePath: devicePath,
		bus:        b,
		scanGroups: make(map[time.Duration][]*model.Point),
	}
	for _, pt := range points {
		if pt.ScanRate == 0 {
			p.covPoints = append(p.covPoints, pt)
		} else {
			p.scanGroups[pt.ScanRate] = append(p.scanGroups[pt.ScanRate], pt)
		}
	}
	return p
}

// run starts all polling goroutines and COV subscriptions, then blocks until ctx is done.
func (p *devicePoller) run(ctx context.Context) {
	var wg sync.WaitGroup

	for rate, points := range p.scanGroups {
		wg.Add(1)
		go func(rate time.Duration, pts []*model.Point) {
			defer wg.Done()
			p.pollGroup(ctx, rate, pts)
		}(rate, points)
	}

	for _, pt := range p.covPoints {
		ch := make(chan model.Value, 16)
		if err := p.driver.Subscribe(ctx, pt, ch); err == nil {
			wg.Add(1)
			go func(point *model.Point) {
				defer wg.Done()
				p.forwardCOV(ctx, point, ch)
			}(pt)
		}
	}

	wg.Wait()
}

func (p *devicePoller) pollGroup(ctx context.Context, rate time.Duration, points []*model.Point) {
	safeguard.Try("engine.pollGroup.tick", func() { p.pollAndPublish(ctx, points) })

	ticker := time.NewTicker(rate)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			safeguard.Try("engine.pollGroup.tick", func() { p.pollAndPublish(ctx, points) })
		case <-ctx.Done():
			return
		}
	}
}

// pollTimeout caps how long a single poll round may block waiting for
// device responses. This prevents a slow or hung controller from starving
// other scan-rate groups sharing the same goroutine budget.
const pollTimeout = 30 * time.Second

func (p *devicePoller) pollAndPublish(ctx context.Context, points []*model.Point) {
	p.backoffMu.Lock()
	skip := p.inBackoff && time.Now().Before(p.nextEligible)
	p.backoffMu.Unlock()
	if skip {
		return
	}

	// Disabled points are skipped entirely — their last known value/status
	// stays frozen rather than being touched, faulted, or counted toward
	// backoff. Protocol-agnostic by construction: no driver changes needed.
	active := points[:0:0]
	for _, pt := range points {
		if pt.Enabled {
			active = append(active, pt)
		}
	}
	if len(active) == 0 {
		return
	}

	pollCtx, cancel := context.WithTimeout(ctx, pollTimeout)
	defer cancel()

	values, err := p.driver.ReadPoints(pollCtx, active)
	if err != nil {
		for _, pt := range active {
			fv := model.FaultValue()
			if pt.Current.Status != model.StatusFault {
				pt.Update(fv)
				p.bus.PublishAll(pt.Path, fv)
			}
		}
		p.recordFailure()
		return
	}

	// The BACnet driver's serial fallback swallows individual ReadProperty
	// errors into per-point FaultValue() and always returns a nil top-level
	// error, so an unreachable device never surfaces as err != nil above.
	// Treat "every point in this group came back faulted" as a device-level
	// failure for backoff purposes; a partial fault (e.g. one bad point
	// address) doesn't penalize the whole device.
	allFaulted := len(values) > 0
	for i, pt := range active {
		v := values[i]
		if v.Status != model.StatusFault {
			allFaulted = false
		}
		if valuesEqual(pt.Current, v) {
			continue
		}
		pt.Update(v)
		p.bus.PublishAll(pt.Path, v)
	}
	if allFaulted {
		p.recordFailure()
	} else {
		p.recordSuccess()
	}
}

// recordFailure increments the consecutive-failure streak and schedules the
// next eligible poll time using exponential backoff capped at backoffMax.
func (p *devicePoller) recordFailure() {
	p.backoffMu.Lock()
	defer p.backoffMu.Unlock()
	p.consecutiveFails++
	delay := backoffBase << uint(p.consecutiveFails-1)
	if delay > backoffMax || delay <= 0 {
		delay = backoffMax
	}
	p.nextEligible = time.Now().Add(delay)
	if !p.inBackoff {
		p.inBackoff = true
		log.Printf("engine: device %q unreachable, backing off (retry in %s)", p.devicePath, delay)
	}
}

// recordSuccess clears any active backoff state.
func (p *devicePoller) recordSuccess() {
	p.backoffMu.Lock()
	defer p.backoffMu.Unlock()
	wasInBackoff := p.inBackoff
	p.consecutiveFails = 0
	p.nextEligible = time.Time{}
	p.inBackoff = false
	if wasInBackoff {
		log.Printf("engine: device %q responding again, resuming normal polling", p.devicePath)
	}
}

func (p *devicePoller) forwardCOV(ctx context.Context, point *model.Point, ch <-chan model.Value) {
	for {
		select {
		case v := <-ch:
			safeguard.Try("engine.forwardCOV.event", func() {
				if !point.Enabled {
					return
				}
				if valuesEqual(point.Current, v) {
					return
				}
				point.Update(v)
				p.bus.PublishAll(point.Path, v)
			})
		case <-ctx.Done():
			return
		}
	}
}

func valuesEqual(a, b model.Value) bool {
	if a.Status != b.Status {
		return false
	}
	switch av := a.Raw.(type) {
	case float64:
		bv, ok := b.Raw.(float64)
		return ok && av == bv
	case float32:
		bv, ok := b.Raw.(float32)
		return ok && av == bv
	case bool:
		bv, ok := b.Raw.(bool)
		return ok && av == bv
	case uint32:
		bv, ok := b.Raw.(uint32)
		return ok && av == bv
	case int32:
		bv, ok := b.Raw.(int32)
		return ok && av == bv
	case string:
		bv, ok := b.Raw.(string)
		return ok && av == bv
	case nil:
		return b.Raw == nil
	default:
		return false
	}
}
