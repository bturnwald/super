package nodes

import (
	"bas-supervisor/internal/dataflow"
	"math"
)

// ---- base helper ----

type baseNode struct {
	id       string
	nodeType string
}

func (b baseNode) ID() string             { return b.id }
func (b baseNode) Type() string           { return b.nodeType }
func (b baseNode) Config() map[string]any { return nil }

func toF64(v any) float64 {
	switch val := v.(type) {
	case float64:
		return val
	case float32:
		return float64(val)
	case int64:
		return float64(val)
	case int:
		return float64(val)
	case bool:
		if val {
			return 1
		}
		return 0
	}
	return 0
}

// ---- Add ----

type addNode struct{ baseNode }

func (n *addNode) InputDefs() []dataflow.SlotDef {
	return []dataflow.SlotDef{
		{Name: "in_a", Type: dataflow.SlotFloat, Default: float64(0)},
		{Name: "in_b", Type: dataflow.SlotFloat, Default: float64(0)},
	}
}
func (n *addNode) OutputDefs() []dataflow.SlotDef {
	return []dataflow.SlotDef{{Name: "out", Type: dataflow.SlotFloat, Default: float64(0)}}
}
func (n *addNode) Execute(in map[string]any) map[string]any {
	return map[string]any{"out": toF64(in["in_a"]) + toF64(in["in_b"])}
}

// ---- Subtract ----

type subtractNode struct{ baseNode }

func (n *subtractNode) InputDefs() []dataflow.SlotDef {
	return []dataflow.SlotDef{
		{Name: "in_a", Type: dataflow.SlotFloat, Default: float64(0)},
		{Name: "in_b", Type: dataflow.SlotFloat, Default: float64(0)},
	}
}
func (n *subtractNode) OutputDefs() []dataflow.SlotDef {
	return []dataflow.SlotDef{{Name: "out", Type: dataflow.SlotFloat, Default: float64(0)}}
}
func (n *subtractNode) Execute(in map[string]any) map[string]any {
	return map[string]any{"out": toF64(in["in_a"]) - toF64(in["in_b"])}
}

// ---- Multiply ----

type multiplyNode struct{ baseNode }

func (n *multiplyNode) InputDefs() []dataflow.SlotDef {
	return []dataflow.SlotDef{
		{Name: "in_a", Type: dataflow.SlotFloat, Default: float64(0)},
		{Name: "in_b", Type: dataflow.SlotFloat, Default: float64(1)},
	}
}
func (n *multiplyNode) OutputDefs() []dataflow.SlotDef {
	return []dataflow.SlotDef{{Name: "out", Type: dataflow.SlotFloat, Default: float64(0)}}
}
func (n *multiplyNode) Execute(in map[string]any) map[string]any {
	return map[string]any{"out": toF64(in["in_a"]) * toF64(in["in_b"])}
}

// ---- Divide ----

type divideNode struct{ baseNode }

func (n *divideNode) InputDefs() []dataflow.SlotDef {
	return []dataflow.SlotDef{
		{Name: "in_a", Type: dataflow.SlotFloat, Default: float64(0)},
		{Name: "in_b", Type: dataflow.SlotFloat, Default: float64(1)},
	}
}
func (n *divideNode) OutputDefs() []dataflow.SlotDef {
	return []dataflow.SlotDef{{Name: "out", Type: dataflow.SlotFloat, Default: float64(0)}}
}
func (n *divideNode) Execute(in map[string]any) map[string]any {
	b := toF64(in["in_b"])
	if b == 0 {
		return map[string]any{"out": float64(0)}
	}
	return map[string]any{"out": toF64(in["in_a"]) / b}
}

// ---- Clamp ----

type clampNode struct{ baseNode }

func (n *clampNode) InputDefs() []dataflow.SlotDef {
	return []dataflow.SlotDef{
		{Name: "in",  Type: dataflow.SlotFloat, Default: float64(0)},
		{Name: "min", Type: dataflow.SlotFloat, Default: float64(0)},
		{Name: "max", Type: dataflow.SlotFloat, Default: float64(100)},
	}
}
func (n *clampNode) OutputDefs() []dataflow.SlotDef {
	return []dataflow.SlotDef{{Name: "out", Type: dataflow.SlotFloat, Default: float64(0)}}
}
func (n *clampNode) Execute(in map[string]any) map[string]any {
	v := toF64(in["in"])
	lo := toF64(in["min"])
	hi := toF64(in["max"])
	return map[string]any{"out": math.Max(lo, math.Min(hi, v))}
}

// ---- Abs ----

type absNode struct{ baseNode }

func (n *absNode) InputDefs() []dataflow.SlotDef {
	return []dataflow.SlotDef{{Name: "in", Type: dataflow.SlotFloat, Default: float64(0)}}
}
func (n *absNode) OutputDefs() []dataflow.SlotDef {
	return []dataflow.SlotDef{{Name: "out", Type: dataflow.SlotFloat, Default: float64(0)}}
}
func (n *absNode) Execute(in map[string]any) map[string]any {
	return map[string]any{"out": math.Abs(toF64(in["in"]))}
}

// ---- Negate ----

type negateNode struct{ baseNode }

func (n *negateNode) InputDefs() []dataflow.SlotDef {
	return []dataflow.SlotDef{{Name: "in", Type: dataflow.SlotFloat, Default: float64(0)}}
}
func (n *negateNode) OutputDefs() []dataflow.SlotDef {
	return []dataflow.SlotDef{{Name: "out", Type: dataflow.SlotFloat, Default: float64(0)}}
}
func (n *negateNode) Execute(in map[string]any) map[string]any {
	return map[string]any{"out": -toF64(in["in"])}
}

// ---- Registration ----

func registerMathNodes(r *Registry) {
	r.Register("add",      func(id string, _ map[string]any) (dataflow.Node, error) { return &addNode{baseNode{id, "add"}}, nil })
	r.Register("subtract", func(id string, _ map[string]any) (dataflow.Node, error) { return &subtractNode{baseNode{id, "subtract"}}, nil })
	r.Register("multiply", func(id string, _ map[string]any) (dataflow.Node, error) { return &multiplyNode{baseNode{id, "multiply"}}, nil })
	r.Register("divide",   func(id string, _ map[string]any) (dataflow.Node, error) { return &divideNode{baseNode{id, "divide"}}, nil })
	r.Register("clamp",    func(id string, _ map[string]any) (dataflow.Node, error) { return &clampNode{baseNode{id, "clamp"}}, nil })
	r.Register("abs",      func(id string, _ map[string]any) (dataflow.Node, error) { return &absNode{baseNode{id, "abs"}}, nil })
	r.Register("negate",   func(id string, _ map[string]any) (dataflow.Node, error) { return &negateNode{baseNode{id, "negate"}}, nil })
}
