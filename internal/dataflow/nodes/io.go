package nodes

import (
	"bas-supervisor/internal/dataflow"
	"bas-supervisor/internal/model"
	"context"
)

// ---- PointRead ----
// Subscribes to the bus for a point path and injects live values into the graph.

type pointReadNode struct {
	baseNode
	path   string
	stopFn func()
}

func (n *pointReadNode) InputDefs() []dataflow.SlotDef  { return nil }
func (n *pointReadNode) OutputDefs() []dataflow.SlotDef {
	return []dataflow.SlotDef{{Name: "out", Type: dataflow.SlotAny, Default: nil}}
}
func (n *pointReadNode) Execute(_ map[string]any) map[string]any { return nil }
func (n *pointReadNode) Config() map[string]any {
	return map[string]any{"path": n.path}
}

func (n *pointReadNode) Start(ctx context.Context, sc dataflow.StartContext) error {
	if sc.Bus == nil {
		return nil
	}
	ch, unsub := sc.Bus.Subscribe(n.path)
	n.stopFn = unsub

	// Seed the output with the current value so the node never starts stuck at nil.
	if sc.CurrentValue != nil {
		if raw, ok := sc.CurrentValue(n.path); ok {
			sc.Inject("out", rawToSlotValue(raw))
		}
	}

	go func() {
		defer unsub()
		for {
			select {
			case event := <-ch:
				sc.Inject("out", rawToSlotValue(event.Value.Raw))
			case <-ctx.Done():
				return
			}
		}
	}()
	return nil
}

func (n *pointReadNode) Stop() {
	if n.stopFn != nil {
		n.stopFn()
	}
}

// ---- PointWrite ----
// Writes its input value to a device point whenever the value changes.

type pointWriteNode struct {
	baseNode
	path   string
	writer dataflow.PointWriter
	ctx    context.Context
}

func (n *pointWriteNode) InputDefs() []dataflow.SlotDef {
	return []dataflow.SlotDef{{Name: "in", Type: dataflow.SlotAny, Default: nil}}
}
func (n *pointWriteNode) OutputDefs() []dataflow.SlotDef { return nil }
func (n *pointWriteNode) Config() map[string]any {
	return map[string]any{"path": n.path}
}

// Execute writes the input value to the device point.
// writer and ctx are set during Start.
func (n *pointWriteNode) Execute(in map[string]any) map[string]any {
	if n.writer == nil || in["in"] == nil {
		return nil
	}
	_ = n.writer.WritePoint(n.ctx, n.path, model.NewValue(in["in"]))
	return nil
}

func (n *pointWriteNode) Start(ctx context.Context, sc dataflow.StartContext) error {
	n.writer = sc.Writer
	n.ctx = ctx
	return nil
}

func (n *pointWriteNode) Stop() {}

// ---- Registration ----

func registerIONodes(r *Registry) {
	r.Register("point_read", func(id string, cfg map[string]any) (dataflow.Node, error) {
		path, _ := cfg["path"].(string)
		return &pointReadNode{baseNode: baseNode{id, "point_read"}, path: path}, nil
	})
	r.Register("point_write", func(id string, cfg map[string]any) (dataflow.Node, error) {
		path, _ := cfg["path"].(string)
		return &pointWriteNode{baseNode: baseNode{id, "point_write"}, path: path}, nil
	})
}

// rawToSlotValue coerces a model value into the float64/bool/string types the executor uses.
func rawToSlotValue(raw any) any {
	switch v := raw.(type) {
	case float32:
		return float64(v)
	case float64:
		return v
	case bool:
		return v
	case uint32:
		return float64(v)
	case int32:
		return float64(v)
	case int:
		return float64(v)
	case string:
		return v
	default:
		return raw
	}
}
