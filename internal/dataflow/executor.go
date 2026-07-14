package dataflow

import (
	"bas-supervisor/internal/safeguard"
	"context"
	"sync"
)

// outputUpdate is an event posted when a node's output slot value changes externally
// (e.g. PointRead receives a bus event, or a test injects a value).
type outputUpdate struct {
	nodeID   string
	slotName string
	value    any
}

// Executor runs the dataflow graph event-driven.
//
// Execution model:
//  1. An external value arrives via InjectOutput (e.g. from a PointRead subscription).
//  2. All pending updates are drained into a single "wave" before execution begins.
//     This is the settling step: if A and B both feed C and both change simultaneously,
//     C executes exactly once after both inputs are updated.
//  3. The wave is topologically sorted; each affected node executes in dependency order.
//  4. Changed outputs are propagated to downstream input slots, which may dirty further
//     nodes — those are also in the topo order and execute in the same pass.
type Executor struct {
	graph  *Graph
	sc     StartContext
	mu     sync.Mutex
	state  map[string]map[string]any // nodeID → slotName → current value

	onWave  func(map[string]map[string]any) // called after each wave settles; may be nil
	pending chan outputUpdate
	done    chan struct{}
	wg      sync.WaitGroup
}

// NewExecutor creates an Executor for the given graph.
// sc provides the bus, point writer, and inject callback factory used by I/O nodes.
func NewExecutor(g *Graph, sc StartContext) *Executor {
	return &Executor{
		graph:   g,
		sc:      sc,
		state:   make(map[string]map[string]any),
		pending: make(chan outputUpdate, 256),
		done:    make(chan struct{}),
	}
}

// Start initialises slot state from node defaults, starts I/O node goroutines,
// and launches the execution loop. Returns when the context is cancelled.
func (e *Executor) Start(ctx context.Context) error {
	e.initState()

	// Start any nodes that need subscriptions or goroutines.
	for _, n := range e.graph.Nodes() {
		if s, ok := n.(Starter); ok {
			nodeID := n.ID()
			sc := StartContext{
				Inject: func(slotName string, value any) {
					e.InjectOutput(nodeID, slotName, value)
				},
				Bus:          e.sc.Bus,
				Writer:       e.sc.Writer,
				CurrentValue: e.sc.CurrentValue,
				Registrar:    e.sc.Registrar,
				SheetID:      e.sc.SheetID,
			}
			if err := s.Start(ctx, sc); err != nil {
				return err
			}
		}
	}

	e.wg.Add(1)
	go e.run(ctx)
	return nil
}

// SetOnWave registers a callback invoked after every wave settles.
// The callback receives the full slot state snapshot and may be called from any goroutine.
func (e *Executor) SetOnWave(fn func(map[string]map[string]any)) {
	e.onWave = fn
}

// Stop waits for the execution loop to exit.
func (e *Executor) Stop() {
	close(e.done)
	e.wg.Wait()

	for _, n := range e.graph.Nodes() {
		if s, ok := n.(Starter); ok {
			s.Stop()
		}
	}
}

// InjectOutput posts an external output-slot update into the execution queue.
// Safe to call from any goroutine (e.g. PointRead subscription callbacks).
func (e *Executor) InjectOutput(nodeID, slotName string, value any) {
	select {
	case e.pending <- outputUpdate{nodeID, slotName, value}:
	case <-e.done:
	}
}

// SlotValue returns the current value of any slot (input or output) for inspection.
func (e *Executor) SlotValue(nodeID, slotName string) (any, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	slots, ok := e.state[nodeID]
	if !ok {
		return nil, false
	}
	v, ok := slots[slotName]
	return v, ok
}

// AllSlotValues returns a deep copy of the full slot state — used by the API to
// show live values on the wire sheet editor.
func (e *Executor) AllSlotValues() map[string]map[string]any {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make(map[string]map[string]any, len(e.state))
	for nodeID, slots := range e.state {
		cp := make(map[string]any, len(slots))
		for k, v := range slots {
			cp[k] = v
		}
		out[nodeID] = cp
	}
	return out
}

// ---- Internal ----

func (e *Executor) initState() {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, n := range e.graph.Nodes() {
		slots := make(map[string]any)
		for _, def := range n.InputDefs() {
			slots[def.Name] = def.Default
		}
		for _, def := range n.OutputDefs() {
			slots[def.Name] = def.Default
		}
		e.state[n.ID()] = slots
	}
}

func (e *Executor) run(ctx context.Context) {
	defer e.wg.Done()
	for {
		select {
		case upd := <-e.pending:
			// Drain the channel to collect all simultaneous changes into one wave.
			updates := []outputUpdate{upd}
		drain:
			for {
				select {
				case u := <-e.pending:
					updates = append(updates, u)
				default:
					break drain
				}
			}
			safeguard.Try("dataflow.executor.processWave", func() { e.processWave(updates) })
			if e.onWave != nil {
				safeguard.Try("dataflow.executor.onWave", func() { e.onWave(e.AllSlotValues()) })
			}

		case <-ctx.Done():
			return
		case <-e.done:
			return
		}
	}
}

// processWave applies a batch of output updates and propagates them through the graph.
func (e *Executor) processWave(updates []outputUpdate) {
	e.mu.Lock()
	defer e.mu.Unlock()

	// Step 1: Apply each output update and propagate values to connected input slots.
	// Track which nodes have had at least one input slot dirtied.
	dirtyNodes := make(map[string]bool)

	for _, u := range updates {
		if !e.setState(u.nodeID, u.slotName, u.value) {
			continue // value unchanged, skip
		}
		// Propagate this output to all connected input slots.
		for _, link := range e.graph.LinksFrom(u.nodeID, u.slotName) {
			e.setState(link.ToNode, link.ToSlot, u.value)
			dirtyNodes[link.ToNode] = true
		}
	}

	if len(dirtyNodes) == 0 {
		return
	}

	// Step 2: Topological sort of all affected nodes.
	starts := make([]string, 0, len(dirtyNodes))
	for id := range dirtyNodes {
		starts = append(starts, id)
	}
	order := e.graph.TopoSort(starts)

	// Step 3: Execute each node in order.
	// A node only runs if it is in dirtyNodes or became dirty during this pass.
	for _, nodeID := range order {
		if !dirtyNodes[nodeID] {
			continue
		}

		n, ok := e.graph.Node(nodeID)
		if !ok {
			continue
		}

		// Gather current input values.
		inputs := make(map[string]any, len(n.InputDefs()))
		for _, def := range n.InputDefs() {
			if v, ok := e.state[nodeID][def.Name]; ok {
				inputs[def.Name] = v
			} else {
				inputs[def.Name] = def.Default
			}
		}

		// A panicking node (bad type assertion, divide-by-zero on an integer
		// type, etc.) must not abort the whole wave — recover and treat it as
		// "no output this tick" so the rest of the graph keeps running.
		var outputs map[string]any
		safeguard.Try("dataflow.node.Execute:"+nodeID, func() {
			outputs = n.Execute(inputs)
		})

		// Apply outputs and propagate changes to downstream input slots.
		for slotName, newVal := range outputs {
			if !e.setState(nodeID, slotName, newVal) {
				continue // no change, nothing to propagate
			}
			for _, link := range e.graph.LinksFrom(nodeID, slotName) {
				e.setState(link.ToNode, link.ToSlot, newVal)
				dirtyNodes[link.ToNode] = true // may dirty nodes later in the order
			}
		}
	}
}

// setState updates a slot value, returning true if the value actually changed.
// Must be called with e.mu held.
func (e *Executor) setState(nodeID, slotName string, value any) bool {
	slots, ok := e.state[nodeID]
	if !ok {
		slots = make(map[string]any)
		e.state[nodeID] = slots
	}
	old := slots[slotName]
	if valuesEqual(old, value) {
		return false
	}
	slots[slotName] = value
	return true
}

func valuesEqual(a, b any) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	// Direct interface comparison works for all our value types
	// (float64, bool, int64, string). For unknown types, always re-execute.
	switch av := a.(type) {
	case float64:
		bv, ok := b.(float64)
		return ok && av == bv
	case bool:
		bv, ok := b.(bool)
		return ok && av == bv
	case int64:
		bv, ok := b.(int64)
		return ok && av == bv
	case string:
		bv, ok := b.(string)
		return ok && av == bv
	default:
		return false
	}
}
