# Backlog

## BACnet — Basic
- [x] Object name read-back — `FetchObjectName` called in `makeAddPoint`; reads `ObjectName` from device when name is blank
- [x] Better error surfacing — `pointResponse` already includes `status`/`detail`; poller faults flow through

## BACnet — Production
- [x] COV subscription renewal robustness — `renewLoop` now backs off exponentially on failure, logs after 3 consecutive failures, and uses a `done` channel so `Unsubscribe` waits for cleanup
- [x] COV lifetime configurable — `cov_lifetime` network prop (default 3600 s)
- [x] Offline device backoff — exponential retry (2 s → 5 min) already in `poller.go`
- [x] Per-request timeouts — 30 s per poll cycle; 10 s for WebSocket writes
- [x] MaxAPDU race fixed — `AddDevice` tries a synchronous 3 s fetch before falling back to background goroutine
- [x] RPM chunk heuristic — 20 → 12 bytes/property estimate (more conservative)
- [x] Segmented transfer reassembly — `Request()` defer now nils `p.segs` immediately on exit
- [x] BVLC length validation — `ParsePacket` rejects packets where BVLC header length ≠ UDP payload length
- [ ] COV-increment per point — per-point threshold for what counts as a change
- [ ] Segmented request send-side — for writing large values or RPM with many properties

## History
- [x] History retention — `TrimHistory` now called hourly from `flushLoop`; default 90-day retention
- [ ] Fully vet the history pipeline end-to-end — `recordHistory` was found
      recording every sample under `point_path = "*"` instead of the real
      path (root cause: internal/bus PublishAll's wildcard delivery clobbered
      Event.Path; fixed, see internal/bus/bus_test.go) but this went
      unnoticed because nothing ever queried it. Before considering this
      feature done: confirm the fix holds up under real load, add the
      missing frontend (History/Trend chart — backend store + GET /history
      already exist).

## QoL / UI
- [ ] Dashboard page — summary of all networks/devices/point values
- [ ] Point search/filter in device detail panel
- [ ] Toast notifications for save/error feedback (currently silent failures in some flows)

## Wire Sheet / Dataflow
- [ ] More node types: PID, deadband, ramp, moving average
- [ ] Node palette UI improvements (search, categories)
- [ ] Wire sheet import/export
- [ ] Drag-and-drop reordering in the sheet folder tree — v1 shipped with a
      menu-based "Move to…" picker instead; drag-and-drop (drop indicators,
      nested drop targets, preventing a folder from being dropped into its
      own descendant) is the natural fast-follow now that the tree UI exists

## Graphics
The Graphics nav item is currently a placeholder. Design direction settled
(not yet implemented):

- **Goal**: Distech Designer-style output (equipment symbols that visually
  react to live data — fans spin, dampers show open %, valves/coils
  color-shade by value) without the learning curve of a general-purpose
  vector drawing tool.
- **Approach**: a curated palette of pre-built, animated equipment symbols
  (AHU, fan, damper, valve/coil, room/zone tile, duct/pipe connector — ~6-8
  types for v1) that users drag onto a canvas and bind to points, the same
  interaction model as the wire sheet node palette.
- **Build on `@xyflow/react` (React Flow)** rather than a new diagramming
  library — already a dependency, already powers the wire sheet editor.
  Equipment symbols are custom nodes (same pattern as `SheetNode.tsx`);
  ducts/pipes are custom edges, reusing the exact mechanism already proven
  by `DeletableEdge` in `SheetEditor.tsx` (animated flow indication is a
  styling variant of that same pattern). Point binding reuses the existing
  point-picker UI.
- **Animation layer**: Framer Motion (`framer-motion`, new dependency) for
  declarative value-driven SVG animation (rotation, fill, color), rather
  than hand-rolled CSS keyframes.
- **No off-the-shelf animated BAS symbol library exists** to lean on
  (Niagara/Distech symbol sets are proprietary) — the initial 6-8 symbols
  need to be hand-built as SVG + React components. That component library
  is the actual product here, not a shortcut-able dependency.
- **Explicitly scoped out for now**: three.js / 3D. Every real BAS graphics
  tool is 2D for good reason — 3D buys novelty at the cost of authoring
  complexity (sourcing/building 3D models, a much heavier placement/camera
  UI), which fights the low-learning-curve goal. Worth revisiting later as
  a separate, complementary "3D site/floor overview" view, not as the
  foundation for per-AHU/per-zone schematic graphics.

Next step when picked up: data model for a graphic (background + symbol
instances + point bindings, persisted like sheets — `id`/`name`/`payload`)
and the v1 symbol list, then implementation.

## HTTP / External Services Network (tabled — needs design)
The `virtual` protocol is misnamed. It is intended as an adapter for third-party HTTP/REST
services, not an in-memory soft-point container. Full refactor needed:
- [ ] Rename protocol `virtual` → `http` (or `external`)
- [ ] Fix config page — show base URL + auth header instead of BACnet transport settings
- [ ] Devices represent individual APIs/services; points are polled fields
- [ ] Consider a top-level "Services" section long-term (MQTT, OPC-UA, etc.)

## Future Scaling
Phase A of the scaling plan is implemented (worker pool, flat registry, bulk history INSERT,
bus copy-before-send). The remaining items below are tracked here with rationale so the
work can be picked up without re-deriving the design.

### A.5 — Raise BACnet network concurrency ceiling
- [ ] Increase `maxConcurrentRequestsPerNetwork` in `internal/protocol/bacnet/client.go`
      from 200 to 500 — the 256 invoke-ID space only limits per-connection concurrency;
      the semaphore is a policy choice. With RPM batching, 500 in-flight requests covers
      tens of thousands of points per round.
- [ ] Expose `max_concurrent` as a per-device prop so high-capacity controllers (JCI FX,
      Distech EC-BOS) can use more concurrency while lightweight VAVs stay at 1.
- **Why deferred:** A.1–A.4 unblock the goroutine and lock contention ceilings; A.5
  is additive throughput that matters once those bottlenecks are gone and real site load
  testing can validate the new ceiling safely.

### B.1 — Multi-network auto-port
- [ ] Add `"auto_port"` network prop that assigns a UDP bind port from a pool starting at
      47808 + offset (in `internal/protocol/bacnet/driver.go` `Connect`). Large sites
      partition controllers across one BACnet/IP network per subnet; each network is
      already a separate `Driver` with its own UDP socket — this just removes the manual
      port-assignment friction.
- **Why deferred:** Requires site-level testing to validate port assignment strategy;
  no architectural change needed, purely a config ergonomics improvement.

### B.2 — History ring buffer + decimation
- [ ] Replace the unbounded `buf []historyRow` in `internal/store/store.go` with a
      ring buffer of fixed capacity (e.g. 1 M rows) — drop oldest on overflow and expose
      a `DroppedHistoryRows uint64` counter at `GET /api/v1/diagnostics/status` so
      operators can see if they need to increase the flush rate or reduce poll rates.
- [ ] Add a `history_sample_divisor` network prop: write 1 of every N samples
      (decimation). Niagara does this automatically on large stations. Relevant above
      ~50 K points at sub-minute poll rates.
- **Why deferred:** OOM risk only materialises at 50 K+ points with a slow storage
  backend; the bulk-INSERT improvement in A.3 pushes that ceiling out significantly.
  Design the ring buffer after measuring real throughput with A.3 in production.

### B.3 — Per-network history DB shards
- [ ] Separate `history.db` into one file per network shard under `data/` so WAL
      writers run in parallel: `history_net1.db`, `history_net2.db`, etc.
      `QueryHistory` fans out and merges. Config stays in the single `config.db`.
- **Why deferred:** SQLite WAL saturates at ~200 K rows/sec on one file. With A.3's
  bulk INSERT, a single file is sufficient up to ~100 K points at 5 s poll rates;
  sharding is only needed at Niagara-scale (500 K+ points) and adds query complexity.

### B.4 — ScanGroup concept (network-level poll batching)
- [ ] Promote `ScanGroup` to a first-class engine concept: all points on a network in
      the same scan group are batched into one RPM sweep before the scheduler fires
      individual device jobs. This mirrors Niagara's "polling groups" and reduces total
      BACnet round-trips proportionally.
- **Why deferred:** Requires changes to the engine/driver interface contract and the
  BACnet RPM chunking logic. High-value for 500+ device networks but adds complexity
  to the scheduler's dispatch logic that is better tackled after B.1 validates the
  multi-network architecture under real load.

### C.1 — Multi-process with aggregator API
- [ ] Run N supervisor processes, each owning a partition of networks. All processes
      read from the same `config.db`; each has its own in-memory registry and history
      shard. A thin aggregator API process unifies the `/api/v1` surface. Mirrors
      Niagara's Supervisor-over-JACE model but all communication is the existing
      REST/WS API with no proprietary protocol.
- **Why deferred:** Only needed above ~500 K points on a single host. The single-binary
  scaling path (Phases A + B) should reach that ceiling first. Multi-process adds
  operational complexity (process supervision, aggregator failover) that must be
  justified by actual scale requirements.

### C.2 — Pluggable HistorySink interface
- [ ] Define `type HistorySink interface { RecordBatch(rows []HistoryRow) error }` in
      `internal/store/`. Default: SQLite (current). Optional: flat-file NDJSON,
      InfluxDB line protocol, TimescaleDB. Lets large sites offload time-series writes
      to a purpose-built store without changing the engine layer.
- **Why deferred:** SQLite with WAL and bulk INSERT is sufficient for ~500 K points/day
  of history at decimated rates. The interface boundary is valuable but premature until
  a concrete external sink is needed by a real deployment.

## Platform
- [ ] Alarms system — threshold detection, acknowledgement, history
- [ ] Schedules — weekly schedule with exception days
- [ ] Authentication — basic user/password for the web UI
- [ ] Project persistence improvements — currently in-memory only on restart unless saved to file
- [ ] Embed frontend in supervisor binary for production packaging — `go:embed` `web/dist`, serve as catch-all SPA route in `internal/api/server.go`, so the Windows service (`kardianos/service`, already wired in `cmd/supervisor/main.go`) is a single `.exe` with no separate Node process to keep alive. Requires `npm run build` before `go build` in the release pipeline.

## Versioning & Auto-Update
Goal: avoid the Niagara experience — manual, technician-driven, all-or-nothing
upgrades with no automatic rollback, where backward-incompatible changes
routinely break station files and third-party drivers across versions.
Design direction settled (not yet implemented):

- **Existing footholds to build on**: the supervisor already runs as a real
  Windows service (`kardianos/service`) with OS-level crash recovery wired
  through the Service Control Manager (`internal/sysrestart` — auto-restart
  on crash, toggleable from Settings). That's the exact stop/start plumbing
  a self-updater needs, no new mechanism required. SQLite persistence means
  backup/restore is a plain file copy, not an opaque proprietary export. And
  every schema change so far (`folder_id`, `enabled`, etc.) has already
  followed an additive-only, best-effort `ALTER TABLE ADD COLUMN ... DEFAULT
  ...` discipline — formalizing that is most of the compatibility story.
- **Explicit semver contract**: patch = bug fixes only, zero schema/behavior
  change. Minor = additive only — new tables/columns/node types, but every
  existing project file and DB row must still load. Major = the only place
  breaking changes are allowed, with a defined migration path.
- **Versioned migration runner** — formalize the ad hoc idempotent-ALTER
  pattern into a `schema_version` row in the existing `meta` table plus a
  list of named migration functions applied in order at startup, so it
  scales past a handful of changes.
- **Self-update mechanism**: background check against a version manifest (a
  JSON file under our control — no vendor SaaS needed) with current version
  + download URL + checksum/signature; download to a staging path, verify,
  atomic swap, restart via the same SCM plumbing `sysrestart` already
  drives.
- **Automatic rollback — the biggest gap vs. Niagara**: keep the previous
  binary on disk, snapshot the SQLite files immediately before swapping,
  and health-check after restart (API responds, engine started, no
  immediate crash-loop). If the new version doesn't come up clean,
  automatically swap back to the old binary and restore the DB snapshot.
  This is what makes unattended auto-update survivable.
- **Staged rollout / channels**: the manifest can serve different versions
  per ring (canary/beta/stable) so a regression surfaces on a handful of
  opted-in sites before reaching the fleet. Per-site channel could live next
  to the existing auto-restart toggle.
- **Forward-compat at the data layer, not just the DB schema**: wire sheets
  already have a seam for this (`DefaultRegistry.Create` in
  `internal/dataflow/sheet.go` errors today on an unrecognized node type).
  Decide deliberately when this is built: hard-fail the whole sheet on an
  unknown node, or skip just that node with a visible warning? Same
  question will apply to point props as drivers grow new keys.

Recommended sequencing: get to the single embedded binary first (the
"Embed frontend" item above — no point designing an updater for a
two-process deployment), formalize the migration runner next (nearly free
given the existing discipline), and only then build the actual self-update
+ rollback machinery, since it's the highest-risk piece and benefits from
the first two being solid.
