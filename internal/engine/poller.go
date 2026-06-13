package engine

import (
	"bas-supervisor/internal/bus"
	"bas-supervisor/internal/model"
	"bas-supervisor/internal/protocol"
	"context"
	"sync"
	"time"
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
	p.pollAndPublish(ctx, points)

	ticker := time.NewTicker(rate)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			p.pollAndPublish(ctx, points)
		case <-ctx.Done():
			return
		}
	}
}

func (p *devicePoller) pollAndPublish(ctx context.Context, points []*model.Point) {
	values, err := p.driver.ReadPoints(ctx, points)
	if err != nil {
		for _, pt := range points {
			fv := model.FaultValue()
			if pt.Current.Status != model.StatusFault {
				pt.Update(fv)
				p.bus.PublishAll(pt.Path, fv)
			}
		}
		return
	}

	for i, pt := range points {
		v := values[i]
		if valuesEqual(pt.Current, v) {
			continue
		}
		pt.Update(v)
		p.bus.PublishAll(pt.Path, v)
	}
}

func (p *devicePoller) forwardCOV(ctx context.Context, point *model.Point, ch <-chan model.Value) {
	for {
		select {
		case v := <-ch:
			if valuesEqual(point.Current, v) {
				continue
			}
			point.Update(v)
			p.bus.PublishAll(point.Path, v)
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
