# Engine

`internal/engine` is the runtime orchestrator: it owns the in-memory registry
of every network/device/point, starts and stops protocol drivers and
per-device pollers, routes reads/writes/discovery to the right driver, and
runs the wire sheet executors. The API layer (`internal/api`) and the
WebSocket hub never talk to drivers directly — everything goes through
`*engine.Engine`.

## Architecture

```
Engine
  ├─ Registry            — in-memory networks/devices/points, indexed by path
  ├─ networkStates map   — networkPath → {driver, scheduler, cancel}
  │     scheduler = pollScheduler  (1 per network)
  │       ├─ 1 scheduler goroutine  (min-heap, fires jobs when due)
  │       └─ N worker goroutines    (N = 4 × GOMAXPROCS, execute polls)
  ├─ deviceStates  map   — devicePath → {cancel, wg}
  │     cancel = device-scoped context cancel (kills COV forwarders + in-flight polls)
  │     wg     = waits for COV forwarder goroutines only
  ├─ sheets/executors    — dataflow.Sheet + dataflow.Executor per wire sheet
  └─ bus *bus.Bus        — pub/sub fan-out for point value changes
```

**Goroutine budget** (post Phase-A refactor):

| Goroutine type | Count | Notes |
|---|---|---|
| Scheduler (1/network) | = # networks | Manages the min-heap, never does I/O |
| Workers (N/network) | 4 × GOMAXPROCS × # networks | Execute `ReadPoints`; bounded regardless of device count |
| COV forwarders | ≤ # COV-subscribed points | Event-driven; one goroutine per COV subscription |
| Sheet executors | = # active wire sheets | Managed separately by the dataflow engine |

Previously the engine spawned one goroutine per (device × scan-rate-group). At 10 K devices × 2 scan rates that was 20 K+ goroutines blocked on `time.Ticker` — all sleeping but consuming stack memory and scheduler overhead. The current design keeps goroutine count flat as device count grows.

One `Engine` instance backs the whole supervisor process. It does not persist
anything itself — `internal/store` is wired in via `SetStore` purely so the
engine can durably create the hidden "internal" network/device/points used by
wire sheet point nodes (see below); all other persistence (saving on
add/update/remove) is the API handler's job, not the engine's.

## Registry (`registry.go`)

A thread-safe (`sync.RWMutex`) in-memory store of every `*model.Network`,
`*model.Device`, `*model.Point`, keyed by their path strings, plus reverse
indexes (`networkDevices`, `devicePoints`, `pointDevice`) so "all devices on
this network" / "all points on this device" / "which device owns this point"
are O(1) map lookups rather than scans. `networkOrder` is tracked separately
because Go map iteration order is randomized and the network list must not
reorder itself between API calls.

The registry holds live `*model.Point` objects — `Point.Current` (a
`model.Value`) is mutated in place by the poller and read directly by API
handlers and the WebSocket hub's `subscribe` (for the initial value push).
There is no separate "current value store"; the registry entry *is* the
live value.

## Lifecycle

```
New(bus) → Load(project) → Start(ctx) → ... running ... → Stop()
```

- **`Load`** registers every network/device/point from a `*Project` (loaded
  from the store on boot) into the registry, but starts nothing.
- **`Start`** connects every network's driver (`connectNetwork`), then starts
  one `devicePoller` per device (`registerAndPollDevice` →
  `startDevicePoller`), then starts every wire sheet's executor. If any step
  fails, everything already started is torn down via `Stop()` before
  returning the error.
- **`Stop`** cancels every device poller's context and waits for its
  goroutines to exit (`deviceState.wg.Wait()`) *before* closing any driver —
  this ordering matters because a driver `Close()` (e.g. closing the BACnet
  UDP socket) while a poller goroutine is still mid-request would surface as
  a spurious error rather than a clean shutdown. Sheet executors are stopped
  last.

### Runtime add/update/remove

All of `AddNetwork`/`UpdateNetwork`/`RemoveNetwork` and
`AddDevice`/`RemoveDevice`/`AddPoint`/`RemovePoint` work at runtime (called
directly from API handlers, no restart required):

- **`UpdateNetwork`** is the most involved: it stops every device poller on
  that network, closes the old driver, re-registers the network with new
  config, reconnects a fresh driver, then re-adds every device to the new
  driver and restarts its poller. This is necessary because driver instances
  hold connection-specific state (e.g. the BACnet `Client`'s UDP socket) that
  can't be reconfigured in place.
- **`AddPoint`/`RemovePoint`** both call `restartDevicePoller`, which fully
  stops and re-creates that device's `devicePoller` — the scan-rate groupings
  in `devicePoller` are computed once at construction time from the point
  list, so adding/removing a point requires rebuilding them rather than
  mutating a running poller.
- All of these acquire `e.mu` only around the `networkStates`/`deviceStates`
  map mutations themselves, not around the (potentially slow) driver
  `Connect`/`Close` calls — so one device's restart doesn't block unrelated
  registry reads.

### Driver selection (`newDriver`)

```go
switch proto {
case "bacnet-ip": return bacnet.NewDriver(), nil
case "virtual":   return virtual.NewDriver(persist), nil  // persist = engine's store, or nil
case "http":      return httpsvc.NewDriver(), nil
}
```

This is a method (not a free function) specifically so the `virtual` driver
can be handed the engine's `*store.Store` for priority-override persistence
— see [docs/bacnet.md](bacnet.md) for the BACnet driver and `internal/protocol/virtual`
for the in-memory soft-point driver used by wire sheet point nodes.

## Point I/O

`Engine.WritePoint` writes through the owning network's driver, then
**immediately** updates the registry's in-memory value and publishes it on
the bus — it does not wait for the next poll tick to reflect the write. The
poller's own change-detection (`valuesEqual`) means the next scheduled poll
of that point is a no-op if the value hasn't changed again in the meantime,
so there's no duplicate-publish race, just a redundant read.

`Engine.ReadPriorityArray`/`WritePointAtPriority`/`ReleasePoint` and
`Engine.Discover`/`BrowseObjects` are thin passthroughs that type-assert the
network's driver to `protocol.PriorityController`/`protocol.Discoverer`/
`protocol.ObjectBrowser` — these are optional capabilities (see
`internal/protocol/driver.go`), so calling them against a driver that
doesn't implement the interface (e.g. priority arrays against an `http`
network) returns a clean error rather than panicking.

## The hidden internal network (`EnsurePoint`)

Wire sheet "point" nodes (`internal/dataflow/nodes/point.go`) need a real,
fully-functional `model.Point` — with bus publish, COV-style subscription,
and a full BACnet-style 16-level priority array — without the user having to
manually create a network/device for every wire sheet. `Engine.EnsurePoint`
solves this by lazily creating one hidden network (`/net/internal`) and one
hidden device (`/net/internal/points`) backed by the `virtual` protocol on
first use, then creating one point under it per distinct node identity
(`sheetID:nodeID`, sanitized into a path segment). Re-calling `EnsurePoint`
with the same key is idempotent — it returns the existing point's path
(updating its display name if changed) rather than creating a duplicate.

`engine.IsInternalPath(path)` lets the API layer filter this network/device/
points out of every listing/discovery endpoint, so it never clutters the
Network page — it's purely plumbing for the wire sheet engine.

## Poller and Scheduler (`poller.go`, `scheduler.go`)

One `devicePoller` is constructed per device (`newDevicePoller`), holding
that device's points partitioned by `ScanRate`:

- Points with `ScanRate > 0` are grouped by exact rate into `scanGroups`.
  These are registered with the network's `pollScheduler` (see below); the
  scheduler dispatches poll jobs to the worker pool when each group is due.
- Points with `ScanRate == 0` are treated as COV/push-only: `Driver.Subscribe`
  is called once per point and a dedicated goroutine (`forwardCOV`) blocks on
  the returned channel, publishing whenever a new value arrives. These are
  the only per-point goroutines that remain after the scheduler refactor.

`pollAndPublish` calls `driver.ReadPoints` once for the whole scan-rate
group (one batched RPM request — see the BACnet RPM chunking in
[docs/bacnet.md](bacnet.md)), then only updates/publishes points whose value
actually changed (`valuesEqual`). It also drives the offline-device backoff
state machine — see "Offline backoff" in docs/bacnet.md.

Every poll call runs inside `safeguard.Try` so a panic anywhere in the call
chain can't take down a worker goroutine.

### `pollScheduler` (`scheduler.go`)

Each connected network has one `pollScheduler`. It replaces the old
per-device per-scan-group ticker goroutines with:

1. **A min-heap** of `schedItem` entries — one per (device, scan-rate-group).
   Each item records `nextDue time.Time`. The heap is ordered by earliest due.
2. **One scheduler goroutine** that sleeps until the top of the heap is due,
   pops all due items, and submits each as a `func()` to the worker pool. If
   the pool is saturated (channel full), the item is re-queued with
   `nextDue = now` and the scheduler waits for a worker nudge before retrying —
   no busy-loop.
3. **N worker goroutines** (`N = 4 × GOMAXPROCS`) that drain the job channel
   and execute `pollAndPublish`. After each poll they push the item back into
   the heap with `nextDue = now + rate` and nudge the scheduler.

When a device is added at runtime, its scan groups are inserted into the heap
with `nextDue = now` (first poll fires immediately). When a device is removed,
its items are pulled from the heap; any item already in-flight is allowed to
complete — the worker's re-schedule check (`devCtx.Err() != nil`) discards it
cleanly.

## Polling throughput and rate expectations

Understanding what limits the practical poll interval matters for sizing
deployments and setting expectations vs. Niagara.

### Theoretical ceiling

On a single BACnet/IP network at 200 concurrent in-flight requests:

- 100 K points across 1 000 devices, ~100 pts each
- RPM batches ~50 pts/request → ~2 requests/device → 2 000 total requests
- 2 000 ÷ 200 concurrent = 10 sequential waves
- LAN round-trip: ~10–20 ms → **150–200 ms total** in an ideal environment

That theoretical minimum is rarely achieved because of BACnet controller
characteristics.

### Real-world constraints

**1. BACnet controllers are embedded systems, not servers.**
A Siemens, JCI, or Distech AHU controller runs a real-time OS on ARM Cortex
or similar hardware. Under load, RPM response times of **200 ms – 1 s** are
typical. Some VAV boxes hit 2 s. At 500 ms average: 10 waves × 500 ms = **5 s**,
and the slowest devices stretch this further.

**2. MS/TP segments run at 9 600 – 76 800 bps.**
Devices behind a BACnet router on an MS/TP bus compete for a shared serial
medium. A single RPM to an MS/TP device easily takes **500 ms – 2 s**
end-to-end. A building with 20 MS/TP trunks at 30 devices each will dominate
the total poll time regardless of how fast the IP backbone is.

**3. Devices that don't support RPM fall back to serial ReadProperty.**
Older controllers (some pre-2004 Siemens PXC, some legacy JCI) respond to
RPM with an error. The driver falls back to one `ReadProperty` per point.
200 points × 300 ms each = **60 s for one device**, partially parallelized
by the network semaphore but still a significant drag.

**4. Per-device concurrent request limits.**
The 200-request semaphore is network-wide, but individual devices often cap
at 1–4 concurrent requests (common in simple VAV boxes). 100 points on such
a device = 100 serial requests × 300 ms = **30 s just for that one device**.

### Practical estimates

| Site type | Devices | Poll interval expected |
|---|---|---|
| All modern IP controllers, RPM-capable | 1 000 | **5 – 10 s** |
| Mixed IP + MS/TP, RPM-capable | 1 000 | **10 – 30 s** |
| Mixed with legacy (no RPM) | 1 000 | **30 – 60 s** |
| 100 K points, mixed real-world fleet | 1 000+ | **~30 s** |

The **30-second figure** cited in the backlog is a practical baseline for
large mixed-fleet sites — it matches Niagara's own field guidance for
stations above ~50 K points and is dominated by the slowest devices on the
slowest segments, not by the supervisor's throughput ceiling. A fully
modern BACnet/IP-native deployment (no MS/TP, all controllers RPM-capable)
should achieve **5 – 15 s intervals** at 100 K points with the current
Phase-A implementation.

**Comparison with Niagara:** Niagara's 30-second baseline applies to
comparable hardware (50–100 K points, mixed fleet) running on a Windows
server. The key advantage of this supervisor is startup time and memory:
~50 MB at rest vs. Niagara's ~600 MB JVM footprint, and sub-1-second
restart vs. 30–120 seconds for a Niagara station. The poll-rate story
is approximately equivalent at scale — the wins are elsewhere (see
docs/backlog.md "Future Scaling" and the competitive advantages table in
the scaling plan).

## Bus integration

`internal/bus.Bus` is a simple path-keyed pub/sub: `Publish(path, v)` fans
out to subscribers of that exact path, `PublishAll` additionally publishes to
the wildcard (`"*"`) subscription used by the WebSocket hub's "subscribe to
everything" mode and the history recorder. Subscriber channels are buffered
(64) and sends are non-blocking — a slow subscriber drops events rather than
backpressuring the publisher (the poller or a write handler), which matters
because the poller must never stall waiting on a slow WebSocket client.

## Sheet executors

`Engine.AddSheet`/`RemoveSheet` start/stop a `dataflow.Executor` for that
sheet (see [docs/dataflow.md](dataflow.md)) and register it in `executors`.
`SetSlotPusher` is called once by the WebSocket hub at server startup,
wiring `hub.PushSheetSlots` as the callback every executor invokes after a
wave settles — this is how the wire sheet editor gets live slot values
without polling.

## Testing

No dedicated engine package tests exist yet. The BACnet driver's unit tests
(`internal/protocol/bacnet/*_test.go`) and the store's async-flush test
(`internal/store/store_test.go`) cover the pieces the poller and engine
depend on; engine-level behavior (start/stop ordering, restart semantics) is
currently verified manually via `cmd/supervisor` + `cmd/bacnet-sim` — see the
"Testing" section of docs/bacnet.md for that workflow.
