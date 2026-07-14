package nodes

import (
	"bas-supervisor/internal/dataflow"
	"bas-supervisor/internal/model"
	"context"
)

// ---- Point ----
// A dedicated, fully-internal commandable point (Numeric/Boolean/Enum/Text) —
// one per node instance, never shared across sheets or nodes. Its identity is
// derived from the sheet+node id, while "name" is purely a display label. The
// node's continuously-computed value is written at a configurable BACnet
// priority (default 16, "auto"), so it can still be manually overridden at a
// higher priority via the /points/override API and later released.

type pointNode struct {
	baseNode
	name      string
	valueType model.ValueType
	enumSet   []string
	units     string
	priority  uint8 // BACnet priority (1-16) the "in" link writes at; default 16

	path   string
	writer dataflow.PointWriter
	ctx    context.Context
	stopFn func()
}

func (n *pointNode) InputDefs() []dataflow.SlotDef {
	return []dataflow.SlotDef{{Name: "in", Type: dataflow.SlotAny, Default: nil}}
}
func (n *pointNode) OutputDefs() []dataflow.SlotDef {
	return []dataflow.SlotDef{{Name: "out", Type: dataflow.SlotAny, Default: nil}}
}

func (n *pointNode) Execute(in map[string]any) map[string]any {
	if n.writer == nil || n.path == "" || in["in"] == nil {
		return nil
	}
	_ = n.writer.WritePointAtPriority(n.ctx, n.path, model.NewValue(in["in"]), n.priority)
	return nil
}

func (n *pointNode) Config() map[string]any {
	return map[string]any{
		"name":       n.name,
		"value_type": string(n.valueType),
		"enum_set":   n.enumSet,
		"units":      n.units,
		"priority":   int(n.priority),
		"path":       n.path,
	}
}

func (n *pointNode) Start(ctx context.Context, sc dataflow.StartContext) error {
	n.writer = sc.Writer
	n.ctx = ctx
	if sc.Registrar == nil {
		return nil
	}

	identity := sc.SheetID + ":" + n.ID()
	path, err := sc.Registrar.EnsurePoint(identity, n.name, n.valueType, n.enumSet, n.units)
	if err != nil {
		return err
	}
	n.path = path

	if sc.Bus == nil {
		return nil
	}
	ch, unsub := sc.Bus.Subscribe(path)
	n.stopFn = unsub

	// Seed the output with the current value so the node never starts stuck at nil.
	if sc.CurrentValue != nil {
		if raw, ok := sc.CurrentValue(path); ok {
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

func (n *pointNode) Stop() {
	if n.stopFn != nil {
		n.stopFn()
	}
}

// ---- Registration ----

func registerPointNodes(r *Registry) {
	r.Register("point", func(id string, cfg map[string]any) (dataflow.Node, error) {
		name, _ := cfg["name"].(string)

		valueType := model.TypeFloat
		if vt, ok := cfg["value_type"].(string); ok && vt != "" {
			valueType = model.ValueType(vt)
		}

		var enumSet []string
		if raw, ok := cfg["enum_set"].([]any); ok {
			for _, v := range raw {
				if s, ok := v.(string); ok {
					enumSet = append(enumSet, s)
				}
			}
		}

		units, _ := cfg["units"].(string)

		priority := 16
		if raw, ok := cfg["priority"].(float64); ok && raw >= 1 && raw <= 16 {
			priority = int(raw)
		}

		return &pointNode{
			baseNode:  baseNode{id, "point"},
			name:      name,
			valueType: valueType,
			enumSet:   enumSet,
			units:     units,
			priority:  uint8(priority),
		}, nil
	})
}
