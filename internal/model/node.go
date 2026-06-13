package model

// Node is the base for every entity in the supervisor namespace.
// Network, Device, and Point all embed Node.
type Node struct {
	Path  string         // unique hierarchical path: /site/floor1/ahu
	Name  string         // display name
	Desc  string         // optional description
	Props map[string]any // protocol- or type-specific configuration
}