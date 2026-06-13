package nodes

import (
	"bas-supervisor/internal/dataflow"
	"fmt"
)

func toBool(v any) bool {
	switch val := v.(type) {
	case bool:
		return val
	case float64:
		return val != 0
	case int64:
		return val != 0
	}
	return false
}

// ---- And ----

type andNode struct{ baseNode }

func (n *andNode) InputDefs() []dataflow.SlotDef {
	return []dataflow.SlotDef{
		{Name: "in_a", Type: dataflow.SlotBool, Default: false},
		{Name: "in_b", Type: dataflow.SlotBool, Default: false},
	}
}
func (n *andNode) OutputDefs() []dataflow.SlotDef {
	return []dataflow.SlotDef{{Name: "out", Type: dataflow.SlotBool, Default: false}}
}
func (n *andNode) Execute(in map[string]any) map[string]any {
	return map[string]any{"out": toBool(in["in_a"]) && toBool(in["in_b"])}
}

// ---- Or ----

type orNode struct{ baseNode }

func (n *orNode) InputDefs() []dataflow.SlotDef {
	return []dataflow.SlotDef{
		{Name: "in_a", Type: dataflow.SlotBool, Default: false},
		{Name: "in_b", Type: dataflow.SlotBool, Default: false},
	}
}
func (n *orNode) OutputDefs() []dataflow.SlotDef {
	return []dataflow.SlotDef{{Name: "out", Type: dataflow.SlotBool, Default: false}}
}
func (n *orNode) Execute(in map[string]any) map[string]any {
	return map[string]any{"out": toBool(in["in_a"]) || toBool(in["in_b"])}
}

// ---- Not ----

type notNode struct{ baseNode }

func (n *notNode) InputDefs() []dataflow.SlotDef {
	return []dataflow.SlotDef{{Name: "in", Type: dataflow.SlotBool, Default: false}}
}
func (n *notNode) OutputDefs() []dataflow.SlotDef {
	return []dataflow.SlotDef{{Name: "out", Type: dataflow.SlotBool, Default: true}}
}
func (n *notNode) Execute(in map[string]any) map[string]any {
	return map[string]any{"out": !toBool(in["in"])}
}

// ---- Compare ----
// Ops: "gt", "gte", "lt", "lte", "eq", "neq"

type compareNode struct {
	baseNode
	op string
}

func (n *compareNode) InputDefs() []dataflow.SlotDef {
	return []dataflow.SlotDef{
		{Name: "in_a", Type: dataflow.SlotFloat, Default: float64(0)},
		{Name: "in_b", Type: dataflow.SlotFloat, Default: float64(0)},
	}
}
func (n *compareNode) OutputDefs() []dataflow.SlotDef {
	return []dataflow.SlotDef{{Name: "out", Type: dataflow.SlotBool, Default: false}}
}
func (n *compareNode) Config() map[string]any {
	return map[string]any{"op": n.op}
}
func (n *compareNode) Execute(in map[string]any) map[string]any {
	a, b := toF64(in["in_a"]), toF64(in["in_b"])
	var result bool
	switch n.op {
	case "gt":
		result = a > b
	case "gte":
		result = a >= b
	case "lt":
		result = a < b
	case "lte":
		result = a <= b
	case "eq":
		result = a == b
	case "neq":
		result = a != b
	}
	return map[string]any{"out": result}
}

// ---- Switch ----
// Passes if_true when condition is true, if_false otherwise.

type switchNode struct{ baseNode }

func (n *switchNode) InputDefs() []dataflow.SlotDef {
	return []dataflow.SlotDef{
		{Name: "condition", Type: dataflow.SlotBool,  Default: false},
		{Name: "if_true",   Type: dataflow.SlotAny,   Default: nil},
		{Name: "if_false",  Type: dataflow.SlotAny,   Default: nil},
	}
}
func (n *switchNode) OutputDefs() []dataflow.SlotDef {
	return []dataflow.SlotDef{{Name: "out", Type: dataflow.SlotAny, Default: nil}}
}
func (n *switchNode) Execute(in map[string]any) map[string]any {
	if toBool(in["condition"]) {
		return map[string]any{"out": in["if_true"]}
	}
	return map[string]any{"out": in["if_false"]}
}

// ---- Registration ----

func registerLogicNodes(r *Registry) {
	r.Register("and", func(id string, _ map[string]any) (dataflow.Node, error) {
		return &andNode{baseNode{id, "and"}}, nil
	})
	r.Register("or", func(id string, _ map[string]any) (dataflow.Node, error) {
		return &orNode{baseNode{id, "or"}}, nil
	})
	r.Register("not", func(id string, _ map[string]any) (dataflow.Node, error) {
		return &notNode{baseNode{id, "not"}}, nil
	})
	r.Register("compare", func(id string, cfg map[string]any) (dataflow.Node, error) {
		op := "gt"
		if cfg != nil {
			if v, ok := cfg["op"].(string); ok {
				op = v
			}
		}
		valid := map[string]bool{"gt": true, "gte": true, "lt": true, "lte": true, "eq": true, "neq": true}
		if !valid[op] {
			return nil, fmt.Errorf("dataflow/nodes: compare: unknown op %q", op)
		}
		return &compareNode{baseNode{id, "compare"}, op}, nil
	})
	r.Register("switch", func(id string, _ map[string]any) (dataflow.Node, error) {
		return &switchNode{baseNode{id, "switch"}}, nil
	})
}
