package dataflow

import (
	"fmt"
	"sync"
)

// Link is a directed wire from one node's output slot to another node's input slot.
type Link struct {
	FromNode string `json:"from_node"`
	FromSlot string `json:"from_slot"`
	ToNode   string `json:"to_node"`
	ToSlot   string `json:"to_slot"`
}

// Graph is the wire sheet adjacency structure.
// All mutations are guarded by a mutex; reads use RLock.
type Graph struct {
	mu         sync.RWMutex
	nodes      map[string]Node
	links      []Link
	downstream map[string][]string // nodeID → []downstream nodeIDs (deduped)
	upstream   map[string][]string // nodeID → []upstream nodeIDs (deduped)
}

func NewGraph() *Graph {
	return &Graph{
		nodes:      make(map[string]Node),
		downstream: make(map[string][]string),
		upstream:   make(map[string][]string),
	}
}

// AddNode registers a node. Returns an error if the ID already exists.
func (g *Graph) AddNode(n Node) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if _, exists := g.nodes[n.ID()]; exists {
		return fmt.Errorf("dataflow: node %q already exists", n.ID())
	}
	g.nodes[n.ID()] = n
	return nil
}

// RemoveNode removes a node and all links involving it.
func (g *Graph) RemoveNode(id string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	delete(g.nodes, id)
	filtered := g.links[:0]
	for _, l := range g.links {
		if l.FromNode != id && l.ToNode != id {
			filtered = append(filtered, l)
		}
	}
	g.links = filtered
	g.rebuildAdjacency()
}

// AddLink creates a directed link between two slots.
// Each input slot may only have one incoming link.
// Returns an error if the link would create a cycle.
func (g *Graph) AddLink(l Link) error {
	g.mu.Lock()
	defer g.mu.Unlock()

	if _, ok := g.nodes[l.FromNode]; !ok {
		return fmt.Errorf("dataflow: source node %q not found", l.FromNode)
	}
	if _, ok := g.nodes[l.ToNode]; !ok {
		return fmt.Errorf("dataflow: destination node %q not found", l.ToNode)
	}
	for _, existing := range g.links {
		if existing.ToNode == l.ToNode && existing.ToSlot == l.ToSlot {
			return fmt.Errorf("dataflow: input slot %q.%q already has an incoming link", l.ToNode, l.ToSlot)
		}
	}

	g.links = append(g.links, l)
	g.rebuildAdjacency()

	if g.hasCycle() {
		g.links = g.links[:len(g.links)-1]
		g.rebuildAdjacency()
		return fmt.Errorf("dataflow: link %q→%q would create a cycle", l.FromNode, l.ToNode)
	}
	return nil
}

// RemoveLink removes the link feeding into toNode.toSlot.
func (g *Graph) RemoveLink(toNode, toSlot string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	filtered := g.links[:0]
	for _, l := range g.links {
		if l.ToNode != toNode || l.ToSlot != toSlot {
			filtered = append(filtered, l)
		}
	}
	g.links = filtered
	g.rebuildAdjacency()
}

// Node returns a node by ID.
func (g *Graph) Node(id string) (Node, bool) {
	g.mu.RLock()
	n, ok := g.nodes[id]
	g.mu.RUnlock()
	return n, ok
}

// Nodes returns a snapshot of all nodes.
func (g *Graph) Nodes() []Node {
	g.mu.RLock()
	defer g.mu.RUnlock()
	out := make([]Node, 0, len(g.nodes))
	for _, n := range g.nodes {
		out = append(out, n)
	}
	return out
}

// Links returns a snapshot of all links.
func (g *Graph) Links() []Link {
	g.mu.RLock()
	defer g.mu.RUnlock()
	out := make([]Link, len(g.links))
	copy(out, g.links)
	return out
}

// LinksFrom returns all links originating from nodeID.fromSlot.
func (g *Graph) LinksFrom(nodeID, fromSlot string) []Link {
	g.mu.RLock()
	defer g.mu.RUnlock()
	var out []Link
	for _, l := range g.links {
		if l.FromNode == nodeID && l.FromSlot == fromSlot {
			out = append(out, l)
		}
	}
	return out
}

// LinksInto returns all links whose destination is nodeID.
func (g *Graph) LinksInto(nodeID string) []Link {
	g.mu.RLock()
	defer g.mu.RUnlock()
	var out []Link
	for _, l := range g.links {
		if l.ToNode == nodeID {
			out = append(out, l)
		}
	}
	return out
}

// TopoSort returns nodes in topological execution order starting from startIDs.
// Includes startIDs themselves plus all nodes reachable downstream.
// Only includes nodes that are actually in the graph.
func (g *Graph) TopoSort(startIDs []string) []string {
	g.mu.RLock()
	defer g.mu.RUnlock()

	// BFS to find all reachable nodes from startIDs.
	reachable := make(map[string]bool)
	queue := make([]string, 0, len(startIDs))
	for _, id := range startIDs {
		if _, ok := g.nodes[id]; ok {
			queue = append(queue, id)
		}
	}
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		if reachable[id] {
			continue
		}
		reachable[id] = true
		queue = append(queue, g.downstream[id]...)
	}

	// Kahn's algorithm on the reachable subgraph.
	// In-degree counts only edges from within the reachable set.
	inDegree := make(map[string]int, len(reachable))
	for id := range reachable {
		inDegree[id] = 0
	}
	for id := range reachable {
		for _, ds := range g.downstream[id] {
			if reachable[ds] {
				inDegree[ds]++
			}
		}
	}

	ready := make([]string, 0)
	for id := range reachable {
		if inDegree[id] == 0 {
			ready = append(ready, id)
		}
	}

	order := make([]string, 0, len(reachable))
	for len(ready) > 0 {
		id := ready[0]
		ready = ready[1:]
		order = append(order, id)
		for _, ds := range g.downstream[id] {
			if !reachable[ds] {
				continue
			}
			inDegree[ds]--
			if inDegree[ds] == 0 {
				ready = append(ready, ds)
			}
		}
	}

	return order
}

// ---- Internal ----

func (g *Graph) rebuildAdjacency() {
	g.downstream = make(map[string][]string, len(g.nodes))
	g.upstream = make(map[string][]string, len(g.nodes))
	for id := range g.nodes {
		g.downstream[id] = nil
		g.upstream[id] = nil
	}

	// Deduplicate edges (multiple links between same pair of nodes).
	type edge struct{ from, to string }
	seen := make(map[edge]bool)
	for _, l := range g.links {
		e := edge{l.FromNode, l.ToNode}
		if seen[e] {
			continue
		}
		seen[e] = true
		g.downstream[l.FromNode] = append(g.downstream[l.FromNode], l.ToNode)
		g.upstream[l.ToNode] = append(g.upstream[l.ToNode], l.FromNode)
	}
}

// hasCycle uses DFS to detect cycles. Must be called with mu held (or lock-free context).
func (g *Graph) hasCycle() bool {
	visited := make(map[string]uint8) // 0=unvisited, 1=in-stack, 2=done

	var dfs func(id string) bool
	dfs = func(id string) bool {
		visited[id] = 1
		for _, ds := range g.downstream[id] {
			switch visited[ds] {
			case 0:
				if dfs(ds) {
					return true
				}
			case 1:
				return true // back edge → cycle
			}
		}
		visited[id] = 2
		return false
	}

	for id := range g.nodes {
		if visited[id] == 0 {
			if dfs(id) {
				return true
			}
		}
	}
	return false
}
