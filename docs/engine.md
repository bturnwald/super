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
  ├─ networkStates map   — networkPath → {driver protocol.Driver}
  ├─ deviceStates  map   — devicePath  → {cancel, wg}  (one devicePoller goroutine tree per device)
  ├─ sheets/executors    — dataflow.Sheet + dataflow.Executor per wire sheet
  └─ bus *bus.Bus        — pub/sub fan-out for point value changes
```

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

## Poller (`poller.go`)

One `devicePoller` is constructed per device (`newDevicePoller`), holding
that device's points partitioned by `ScanRate`:

- Points with `ScanRate > 0` are grouped by exact rate into `scanGroups` —
  one goroutine per distinct rate (`pollGroup`), each running its own
  `time.Ticker` and calling `pollAndPublish` immediately on start (not
  waiting for the first tick) and then on every tick.
- Points with `ScanRate == 0` are treated as COV/push-only: `Driver.Subscribe`
  is called once per point and a dedicated goroutine (`forwardCOV`) blocks on
  the returned channel, publishing whenever a new value arrives.

`pollAndPublish` calls `driver.ReadPoints` once for the whole scan-rate
group (one batched request where the driver supports it — see the BACnet
RPM chunking in [docs/bacnet.md](bacnet.md)), then only updates/publishes
points whose value actually changed (`valuesEqual`) to avoid spamming the bus
on every tick for unchanging values. It also drives the offline-device
backoff state machine — see "Offline backoff" in docs/bacnet.md for why this
treats "every point in the group came back faulted" as a failure signal in
addition to a returned error, and how `devicePoller` skips polling entirely
while a device is in backoff.

Every tick and COV-forward callback runs inside `safeguard.Try` so a panic in
one point's value decoding (or anywhere else in the call chain) can't take
down the poller goroutine or the process — it's logged and the next tick
proceeds normally.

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
