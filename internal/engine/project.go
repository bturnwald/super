package engine

import (
	"bas-supervisor/internal/model"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"
)

// Project is the runtime representation of a loaded project.
type Project struct {
	Name       string
	Networks   []*model.Network
	Devices    []*model.Device
	Points     []*model.Point
	SheetPaths []string
}

// ---- JSON config types ----

type projectConfig struct {
	Name     string          `json:"name"`
	Networks []networkConfig `json:"networks"`
	Sheets   []string        `json:"sheets"`
}

type networkConfig struct {
	ID       string         `json:"id,omitempty"`
	Path     string         `json:"path"`
	Name     string         `json:"name"`
	Desc     string         `json:"desc,omitempty"`
	Protocol string         `json:"protocol"`
	Props    map[string]any `json:"props,omitempty"`
	Devices  []deviceConfig `json:"devices,omitempty"`
}

type deviceConfig struct {
	ID     string         `json:"id,omitempty"`
	Path   string         `json:"path"`
	Name   string         `json:"name"`
	Desc   string         `json:"desc,omitempty"`
	Props  map[string]any `json:"props,omitempty"`
	Points []pointConfig  `json:"points,omitempty"`
}

type pointConfig struct {
	ID         string         `json:"id,omitempty"`
	Path       string         `json:"path"`
	Name       string         `json:"name"`
	Desc       string         `json:"desc,omitempty"`
	ValueType  string         `json:"value_type"` // "float" | "bool" | "enum" | "string"
	Direction  string         `json:"direction"`  // "in" | "out" | "inout"
	Units      string         `json:"units,omitempty"`
	EnumSet    []string       `json:"enum_set,omitempty"`
	ScanRateMs int64          `json:"scan_rate_ms"`
	Props      map[string]any `json:"props,omitempty"`
}

// idFromPath extracts the last slash-separated segment as a fallback ID.
func idFromPath(path string) string {
	if path == "" {
		return model.NewID()
	}
	parts := strings.Split(strings.Trim(path, "/"), "/")
	return parts[len(parts)-1]
}

// ---- Loaders ----

func LoadProject(path string) (*Project, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("engine: read project file: %w", err)
	}
	return ProjectFromJSON(data)
}

func ProjectFromJSON(data []byte) (*Project, error) {
	var cfg projectConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("engine: parse project JSON: %w", err)
	}
	return projectFromConfig(cfg)
}

func projectFromConfig(cfg projectConfig) (*Project, error) {
	p := &Project{
		Name:       cfg.Name,
		SheetPaths: cfg.Sheets,
	}

	for _, nc := range cfg.Networks {
		if nc.Path == "" {
			return nil, fmt.Errorf("engine: network %q has no path", nc.Name)
		}
		if nc.Protocol == "" {
			return nil, fmt.Errorf("engine: network %q has no protocol", nc.Path)
		}

		netID := nc.ID
		if netID == "" {
			netID = idFromPath(nc.Path)
		}
		net := &model.Network{
			Node:     model.Node{ID: netID, Path: nc.Path, Name: nc.Name, Desc: nc.Desc, Props: nc.Props},
			Protocol: nc.Protocol,
		}
		if net.Props == nil {
			net.Props = make(map[string]any)
		}
		p.Networks = append(p.Networks, net)

		for _, dc := range nc.Devices {
			if dc.Path == "" {
				return nil, fmt.Errorf("engine: device %q in network %q has no path", dc.Name, nc.Path)
			}
			devID := dc.ID
			if devID == "" {
				devID = idFromPath(dc.Path)
			}
			dev := &model.Device{
				Node:        model.Node{ID: devID, Path: dc.Path, Name: dc.Name, Desc: dc.Desc, Props: dc.Props},
				NetworkPath: nc.Path,
			}
			if dev.Props == nil {
				dev.Props = make(map[string]any)
			}
			p.Devices = append(p.Devices, dev)

			for _, pc := range dc.Points {
				if pc.Path == "" {
					return nil, fmt.Errorf("engine: point %q in device %q has no path", pc.Name, dc.Path)
				}
				ptID := pc.ID
				if ptID == "" {
					ptID = idFromPath(pc.Path)
				}
				pt := &model.Point{
					Node:       model.Node{ID: ptID, Path: pc.Path, Name: pc.Name, Desc: pc.Desc, Props: pc.Props},
					DevicePath: dc.Path,
					ValueType:  model.ValueType(pc.ValueType),
					Direction:  model.Direction(pc.Direction),
					Units:      pc.Units,
					EnumSet:    pc.EnumSet,
					ScanRate:   time.Duration(pc.ScanRateMs) * time.Millisecond,
					Enabled:    true,
				}
				if pt.Props == nil {
					pt.Props = make(map[string]any)
				}
				p.Points = append(p.Points, pt)
			}
		}
	}

	return p, nil
}
