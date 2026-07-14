package nodes

import (
	"bas-supervisor/internal/dataflow"
	"fmt"
)

// Factory creates a Node instance from an id and a config map.
type Factory func(id string, config map[string]any) (dataflow.Node, error)

// Registry maps type name strings to Factory functions.
type Registry struct {
	factories map[string]Factory
}

func NewRegistry() *Registry {
	return &Registry{factories: make(map[string]Factory)}
}

// Register adds a factory for the given type name. Panics on duplicate registration.
func (r *Registry) Register(typeName string, f Factory) {
	if _, exists := r.factories[typeName]; exists {
		panic("dataflow/nodes: duplicate registration for type " + typeName)
	}
	r.factories[typeName] = f
}

// Create instantiates a node by type name.
func (r *Registry) Create(id, typeName string, config map[string]any) (dataflow.Node, error) {
	f, ok := r.factories[typeName]
	if !ok {
		return nil, fmt.Errorf("dataflow/nodes: unknown node type %q", typeName)
	}
	return f(id, config)
}

// Default is the package-level registry. All built-in node types are registered
// here via init() in their respective files.
var Default = NewRegistry()

// init registers all built-in node types and sets dataflow.DefaultRegistry.
func init() {
	registerMathNodes(Default)
	registerLogicNodes(Default)
	registerIONodes(Default)
	registerGenNodes(Default)
	registerPointNodes(Default)
	dataflow.DefaultRegistry = Default
}
