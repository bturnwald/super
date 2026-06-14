package model

import "github.com/google/uuid"

// Node is the base for every entity in the supervisor namespace.
// Network, Device, and Point all embed Node.
type Node struct {
	ID    string         // UUID, auto-generated and immutable
	Path  string         // unique hierarchical path built from UUIDs: /net/{id} or /net/{id}/{id}
	Name  string         // user-editable display name
	Desc  string         // optional description
	Props map[string]any // protocol- or type-specific configuration
}

// NewID returns a new random UUID string.
func NewID() string {
	return uuid.New().String()
}