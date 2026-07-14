# Wire Sheet / Dataflow Engine

`internal/dataflow` implements the wire sheet graph engine behind the
Wire Sheets editor — a Niagara-style visual programming surface where
function-block nodes are wired together via typed input/output slots, with
live values flowing through the graph as connected points change.

## Architecture

```
Sheet            — persistable: a Graph + node positions + name/ID
  Graph            — nodes + directed Links between slots, cycle-checked
    Node (interface) — one function block; pure Execute(inputs) → outputs
    Starter (interface, optional) — nodes needing goroutines/subscriptions
Executor         — runs one Sheet's Graph: event-driven wave propagation
nodes/Registry   — type-name → Factory map, used to deserialize sheets
```

A `dataflow.Sheet` is data (graph + layout); a `dataflow.Executor` is the
runtime that brings one sheet to life. `internal/engine` owns one `Executor`
per active sheet (see [docs/engine.md](engine.md#sheet-executors)).

## Node interface (`node.go`)

```go
type Node interface {
    ID() string
    Type() string
    InputDefs() []SlotDef
    OutputDefs() []SlotDef
    Execute(inputs map[string]any) map[string]any
    Config() map[string]any
}
```

`Execute` **must be a pure function** of its current input values — no I/O,
no side effects, no reading external state. This is what makes the
executor's wave-based propagation correct: a node's outputs are only
recomputed when its inputs actually changed, and `Execute` may be called
zero, one, or multiple times per wave depending on graph shape, so anything
side-effecting (writing a device point, subscribing to the bus) belongs in
the optional `Starter` interface instead:

```go
type Starter interface {
    Start(ctx context.Context, sc StartContext) error
    Stop()
}
```

`StartContext` is how a `Starter` node reaches the outside world without
`internal/dataflow` importing `internal/engine` (which would create an
import cycle, since the engine imports dataflow): `Inject` pushes a new
output value into the executor from a goroutine, `Bus`/`CurrentValue` let a
node subscribe to live point values, `Writer` lets a node write back to a
device point, `Registrar` lets the "point" node create/find its dedicated
backing point (see `EnsurePoint` in docs/engine.md).

### `SlotDef` / `SlotType`

Each input/output slot declares a `SlotType` (`SlotFloat`, `SlotBool`,
`SlotInt`, `SlotString`, `SlotAny`) and a `Default` value used whenever no
link feeds that input — slots are never "unset," they always hold at least
the type's zero-ish default (e.g. `add`'s `in_a`/`in_b` default to `0.0`, so
an unwired add node just outputs whatever the wired side contributes).
`SlotType` is currently descriptive/UI-facing only — the executor itself
does no runtime type checking, it just passes `any` values through; a
node's `Execute` is responsible for coercing inputs (see `toF64`/`toBool`
helpers in `internal/dataflow/nodes`).

## Graph (`graph.go`)

A `Graph` is nodes plus directed `Link`s (`FromNode.FromSlot → ToNode.ToSlot`),
with derived adjacency (`downstream`/`upstream` maps) rebuilt on every
mutation (`rebuildAdjacency`). Two invariants are enforced at link-creation
time:

- **One incoming link per input slot** — `AddLink` rejects a link if the
  target slot already has one (a slot is fed by at most one wire; fan-in
  isn't supported, only fan-out).
- **No cycles** — `AddLink` speculatively adds the link, runs a DFS cycle
  check (`hasCycle`), and rolls back if it would create one. This is the
  only thing standing between this engine and infinite execution loops,
  since `Execute` has no built-in recursion/iteration limit.

`TopoSort(startIDs)` is the core scheduling primitive: given a set of
"dirty" node IDs, it BFS-walks downstream to find every node reachable from
them, then runs Kahn's algorithm restricted to that reachable subgraph,
returning execution order. Restricting in-degree counting to the reachable
subgraph (rather than the whole graph) is what lets the executor cheaply
re-run only the portion of the graph actually affected by a given wave,
without needing a full-graph topological order recomputed from scratch.

## Sheet serialization (`sheet.go`)

`Sheet` implements `json.Marshaler`/`Unmarshaler` directly — `MarshalJSON`
flattens the graph into `{id, name, nodes: [{id, type, config, x, y}], links}`;
`UnmarshalJSON` rebuilds it by calling `dataflow.DefaultRegistry.Create(id,
type, config)` for each node and `Graph.AddLink` for each link (so a
corrupt/edited sheet JSON with a cycle or duplicate input link fails to load
with a clear error rather than silently producing a broken graph).

`DefaultRegistry` starts out as a `panicRegistry` that errors loudly if used
before `internal/dataflow/nodes` has been imported — that package's `init()`
(see below) is what actually populates it. This is a deliberate
"fail loud, not silent" guard against forgetting the import (which would
otherwise manifest as a confusing nil-pointer-shaped failure much later).

`SaveToFile`/`LoadSheetFromFile` exist for file-based workflows; the API
layer uses `LoadSheetFromJSON`/direct `json.Unmarshal` against the same
`Sheet` type for the `POST/PUT /sheets` request bodies — one serialization
format, two entry points.

## Executor (`executor.go`)

Event-driven wave propagation, not a fixed-rate scan cycle:

1. An external value arrives via `InjectOutput` (e.g. a `point_read` node's
   bus subscription callback, or a `sine_wave` generator's ticker).
2. The run loop (`run`) drains *every* currently-pending update into one
   batch before processing — this is the "settling" step: if two generator
   nodes both feed the same downstream node and both fire in the same
   instant, that node executes once with both new inputs, not twice with
   stale intermediate state.
3. `processWave` applies each update to slot state, propagates it along
   outgoing links to dirty the downstream input slots, computes a
   `TopoSort` over the dirtied nodes, and executes each one in dependency
   order — a node's own `Execute` output, if changed, can dirty further
   downstream nodes *within the same pass* (note the comment in
   `processWave`: nodes dirtied mid-pass are still in `order` since
   `TopoSort` was computed from the full downstream-reachable set, not just
   the initially-dirty nodes).
4. `setState` is the single point of change-detection (`valuesEqual`) — a
   slot whose new value equals its old value (by type-specific comparison,
   not just `==`, since `any` interface equality on different dynamic types
   would never match) does not propagate further, which is what keeps quiet
   parts of the graph quiet instead of re-executing every node on every
   wave.
5. If a sheet has an `OnWave` callback registered (the engine always sets
   one, wiring it to the WebSocket hub's `PushSheetSlots`), it fires once per
   wave with a full slot-state snapshot — this is the only mechanism that
   pushes live values to the wire sheet editor; there is no polling
   endpoint for slot state.

A node's `Execute` call is wrapped in `safeguard.Try` individually (keyed
`"dataflow.node.Execute:" + nodeID`) — a panicking node (bad type assertion,
whatever) is treated as "no output this tick" rather than aborting the wave
for every other node in it.

`AllSlotValues()` returns a deep copy of the full state map (used by
`GET /sheets/{id}` to show last-known values even for a freshly-loaded sheet
before any wave has run, and by `subscribeSheet`'s initial push).

## Built-in node types (`internal/dataflow/nodes`)

The package `init()` registers every built-in type into the package-level
`Default` registry and sets it as `dataflow.DefaultRegistry`:

| File | Types | Notes |
|---|---|---|
| `math.go` | `add`, `subtract`, `multiply`, `divide`, `clamp`, `abs`, `negate` | Pure arithmetic; `divide` returns `0` rather than `+Inf`/`NaN` on divide-by-zero |
| `logic.go` | `and`, `or`, `not`, `compare` (configurable op: `gt`/`gte`/`lt`/`lte`/`eq`/`neq`), `switch` | `switch` passes through `if_true`/`if_false` (any type) based on `condition` |
| `gen.go` | `sine_wave`, `bool_toggle` | `Starter`s — self-firing on a `time.Ticker`, no inputs; tick rate is derived from configured period (sine: ~20 ticks/period, clamped 50–500ms; toggle: half-period, floored at 100ms) |
| `io.go` | `point_read`, `point_write` | `Starter`s bridging to an *existing* device point by path — `point_read` subscribes via `StartContext.Bus` and seeds its initial output from `CurrentValue`; `point_write` calls `StartContext.Writer.WritePoint` whenever its input changes |
| `point.go` | `point` | A `Starter` that owns a *dedicated, internally-created* commandable point (see `Engine.EnsurePoint`) — unlike `point_write`, this isn't wired to a pre-existing device point; one gets created per node instance, with a full 16-level BACnet-style priority array, so its computed value can be manually overridden via the priority-override API and later released back to automatic |

All node types share a `baseNode{id, nodeType}` embedded struct providing
`ID()`/`Type()`/a default nil `Config()`, overridden by nodes that need to
serialize extra fields (e.g. `compareNode.op`, `pointNode`'s name/value-type/
priority).

### `point` vs `point_write` — which to use

`point_write` targets a point that already exists elsewhere (a real BACnet
point, say) — the wire sheet is just one more writer to it, at the default
("auto") priority. `point` *creates* a new soft point that exists only for
that node — useful for setpoints, calculated values, or anything that should
itself be independently writable/overridable from the UI without already
being backed by a physical device. See `internal/protocol/virtual` (the
driver behind every `point`-node-created point) and
[docs/engine.md](engine.md#the-hidden-internal-network-ensurepoint).

## Known gaps

Tracked in `docs/backlog.md` under "Wire Sheet / Dataflow": more node types
(PID, deadband, ramp, moving average), node palette UI improvements, and
sheet import/export.
