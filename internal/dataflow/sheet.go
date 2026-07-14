package dataflow

import (
	"encoding/json"
	"fmt"
	"os"
)

// NodeFactory creates a Node from an id and config map.
type NodeFactory interface {
	Create(id, typeName string, config map[string]any) (Node, error)
}

// DefaultRegistry is used by UnmarshalJSON to instantiate nodes.
// Set this to your node registry before loading sheets.
// The nodes sub-package sets it automatically via its init().
var DefaultRegistry NodeFactory = &panicRegistry{}

// Sheet is a named, persistable wire sheet — a Graph plus metadata.
type Sheet struct {
	ID            string
	Name          string
	FolderID      string // "" = root; pure UI organizational metadata, like NodePositions
	Graph         *Graph
	NodePositions map[string][2]float64 // node id → [x, y]
}

// NewSheet creates an empty sheet.
func NewSheet(id, name string) *Sheet {
	return &Sheet{ID: id, Name: name, Graph: NewGraph()}
}

// ---- Serialisation ----

type sheetJSON struct {
	ID       string     `json:"id"`
	Name     string     `json:"name"`
	FolderID string     `json:"folder_id,omitempty"`
	Nodes    []nodeJSON `json:"nodes"`
	Links    []Link     `json:"links"`
}

type nodeJSON struct {
	ID     string         `json:"id"`
	Type   string         `json:"type"`
	Config map[string]any `json:"config"`
	X      float64        `json:"x,omitempty"`
	Y      float64        `json:"y,omitempty"`
}

// MarshalJSON implements json.Marshaler.
func (s *Sheet) MarshalJSON() ([]byte, error) {
	nodes := s.Graph.Nodes()
	nj := make([]nodeJSON, len(nodes))
	for i, n := range nodes {
		nj[i] = nodeJSON{ID: n.ID(), Type: n.Type(), Config: n.Config()}
		if s.NodePositions != nil {
			if pos, ok := s.NodePositions[n.ID()]; ok {
				nj[i].X = pos[0]
				nj[i].Y = pos[1]
			}
		}
	}
	return json.Marshal(sheetJSON{
		ID:       s.ID,
		Name:     s.Name,
		FolderID: s.FolderID,
		Nodes:    nj,
		Links:    s.Graph.Links(),
	})
}

// UnmarshalJSON rebuilds the sheet from JSON using the global node registry.
func (s *Sheet) UnmarshalJSON(data []byte) error {
	var sj sheetJSON
	if err := json.Unmarshal(data, &sj); err != nil {
		return err
	}

	s.ID = sj.ID
	s.Name = sj.Name
	s.FolderID = sj.FolderID
	s.Graph = NewGraph()
	s.NodePositions = make(map[string][2]float64)

	for _, nj := range sj.Nodes {
		n, err := DefaultRegistry.Create(nj.ID, nj.Type, nj.Config)
		if err != nil {
			return fmt.Errorf("dataflow: sheet %q: %w", s.ID, err)
		}
		if err := s.Graph.AddNode(n); err != nil {
			return err
		}
		if nj.X != 0 || nj.Y != 0 {
			s.NodePositions[nj.ID] = [2]float64{nj.X, nj.Y}
		}
	}

	for _, l := range sj.Links {
		if err := s.Graph.AddLink(l); err != nil {
			return err
		}
	}

	return nil
}

// SaveToFile writes the sheet as JSON to a file.
func (s *Sheet) SaveToFile(path string) error {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return fmt.Errorf("dataflow: marshal sheet: %w", err)
	}
	return os.WriteFile(path, data, 0644)
}

// LoadSheetFromFile reads and parses a sheet JSON file.
func LoadSheetFromFile(path string) (*Sheet, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("dataflow: read sheet file: %w", err)
	}
	var s Sheet
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, fmt.Errorf("dataflow: parse sheet %q: %w", path, err)
	}
	return &s, nil
}

// LoadSheetFromJSON parses a sheet from raw JSON bytes.
func LoadSheetFromJSON(data []byte) (*Sheet, error) {
	var s Sheet
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, fmt.Errorf("dataflow: parse sheet JSON: %w", err)
	}
	return &s, nil
}

// panicRegistry is the default DefaultRegistry that panics if used before the
// nodes package is imported and sets a real registry.
type panicRegistry struct{}

func (p *panicRegistry) Create(id, typeName string, config map[string]any) (Node, error) {
	return nil, fmt.Errorf("dataflow: DefaultRegistry not set — import bas-supervisor/internal/dataflow/nodes")
}
