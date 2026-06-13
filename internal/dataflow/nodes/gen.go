package nodes

import (
	"bas-supervisor/internal/dataflow"
	"context"
	"math"
	"time"
)

// ---- SineWave ----
// Self-firing node: emits amplitude*sin(2π*t/period)+offset on every tick.

type sineWaveNode struct {
	baseNode
	periodMs  float64
	amplitude float64
	offset    float64
}

func (n *sineWaveNode) InputDefs() []dataflow.SlotDef  { return nil }
func (n *sineWaveNode) OutputDefs() []dataflow.SlotDef {
	return []dataflow.SlotDef{{Name: "out", Type: dataflow.SlotFloat, Default: float64(0)}}
}
func (n *sineWaveNode) Execute(_ map[string]any) map[string]any { return nil }
func (n *sineWaveNode) Config() map[string]any {
	return map[string]any{
		"period_ms": n.periodMs,
		"amplitude": n.amplitude,
		"offset":    n.offset,
	}
}

func (n *sineWaveNode) Start(ctx context.Context, sc dataflow.StartContext) error {
	periodSec := n.periodMs / 1000.0
	if periodSec <= 0 {
		periodSec = 10
	}
	// Tick ~20 times per period, clamped between 50ms and 500ms.
	tickMs := n.periodMs / 20
	if tickMs < 50 {
		tickMs = 50
	}
	if tickMs > 500 {
		tickMs = 500
	}
	ticker := time.NewTicker(time.Duration(tickMs) * time.Millisecond)
	start := time.Now()
	go func() {
		defer ticker.Stop()
		for {
			select {
			case t := <-ticker.C:
				elapsed := t.Sub(start).Seconds()
				v := n.amplitude*math.Sin(2*math.Pi*elapsed/periodSec) + n.offset
				sc.Inject("out", v)
			case <-ctx.Done():
				return
			}
		}
	}()
	return nil
}

func (n *sineWaveNode) Stop() {}

// ---- BoolToggle ----
// Flips a boolean output every period_ms/2 milliseconds.

type boolToggleNode struct {
	baseNode
	periodMs float64
}

func (n *boolToggleNode) InputDefs() []dataflow.SlotDef  { return nil }
func (n *boolToggleNode) OutputDefs() []dataflow.SlotDef {
	return []dataflow.SlotDef{{Name: "out", Type: dataflow.SlotBool, Default: false}}
}
func (n *boolToggleNode) Execute(_ map[string]any) map[string]any { return nil }
func (n *boolToggleNode) Config() map[string]any {
	return map[string]any{"period_ms": n.periodMs}
}

func (n *boolToggleNode) Start(ctx context.Context, sc dataflow.StartContext) error {
	halfPeriod := time.Duration(n.periodMs/2) * time.Millisecond
	if halfPeriod < 100*time.Millisecond {
		halfPeriod = 100 * time.Millisecond
	}
	ticker := time.NewTicker(halfPeriod)
	state := false
	go func() {
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				state = !state
				sc.Inject("out", state)
			case <-ctx.Done():
				return
			}
		}
	}()
	return nil
}

func (n *boolToggleNode) Stop() {}

// ---- Registration ----

func registerGenNodes(r *Registry) {
	r.Register("sine_wave", func(id string, cfg map[string]any) (dataflow.Node, error) {
		periodMs := 10000.0
		amplitude := 1.0
		offset := 0.0
		if cfg != nil {
			if v, ok := cfg["period_ms"].(float64); ok && v > 0 {
				periodMs = v
			}
			if v, ok := cfg["amplitude"].(float64); ok {
				amplitude = v
			}
			if v, ok := cfg["offset"].(float64); ok {
				offset = v
			}
		}
		return &sineWaveNode{baseNode{id, "sine_wave"}, periodMs, amplitude, offset}, nil
	})

	r.Register("bool_toggle", func(id string, cfg map[string]any) (dataflow.Node, error) {
		periodMs := 2000.0
		if cfg != nil {
			if v, ok := cfg["period_ms"].(float64); ok && v > 0 {
				periodMs = v
			}
		}
		return &boolToggleNode{baseNode{id, "bool_toggle"}, periodMs}, nil
	})
}
