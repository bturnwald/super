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
- [x] Authentication — cloud accounts plus local accounts held on the
      supervisor. See `docs/specs/stratum-auth-spec.md`.
- [ ] Project persistence improvements — currently in-memory only on restart unless saved to file
- [x] Embed frontend in supervisor binary for production packaging — split on the
      `release` build tag (`cmd/supervisor/embed_dev.go` / `embed_release.go`).
      `build.ps1 -Release` builds `web/`, stages it into `cmd/supervisor/dist`,
      validates it is not a placeholder, and compiles with `-tags release`. A
      release build without a staged frontend fails to compile.
- [x] Schema migration runner — `internal/store/migrate.go`. `schema_version` in
      `meta`, ordered idempotent migrations in a transaction at `Open`, refuses a
      database from a newer build. The old best-effort `ALTER TABLE` calls are
      folded into migration 1.
- [x] Install path for testers — `scripts/install.ps1` / `uninstall.ps1`,
      `docs/install.md` runbook, `build.ps1 -Release -Package` produces a zip
      containing binary + installer + runbook + `version.json`.
- [x] Version reporting — `license.PlatformVersion()` surfaced at
      `GET /api/v1/health` and `/diagnostics/status`, shown in the sidebar. It
      previously read `v0.1.0` hardcoded in `Layout.tsx` while the build injected
      something else, so every tester bug report named the wrong build.

## Offline Login — Done

Resolved by the local account tier. `POST /api/v1/auth/login` now checks the
local user table first and only proxies to the cloud for addresses it does not
own, so a WAN outage no longer locks everyone out of a building controller.
Full design in `docs/specs/stratum-auth-spec.md`.

- [x] **Local accounts** (`internal/localuser`) — argon2id, per-instance RS256
      signing key, `viewer`/`technician`/`owner`, revocation by token version.
- [x] **Break-glass account** collected during activation. Always owner, cannot
      be deleted/disabled/demoted, exempt from the cloud's local-accounts
      policy, every use logged as `break_glass_login` and reported to the
      console.
- [x] **Fleet visibility** — roster and sign-in audit trail shipped on each
      heartbeat, so local accounts are governable rather than the quiet rot they
      are on Niagara. Owners can switch local accounts off per instance from the
      console.
- [x] **Degraded state surfaced** — `internal/cloudlink` feeds `/api/v1/health`;
      the login page, the app shell, and the sidebar all say when the cloud is
      unreachable or the session is local.
- Rejected: caching a hash of the last successful cloud login. It only helps
  someone who has already signed in at that site, does nothing for a new
  operator, and adds a second credential lifecycle for less coverage than a real
  local account.

### Remaining auth work
- [ ] **Offline licensing.** Activation still requires the cloud exactly once,
      which remains a blocker for genuinely air-gapped sites. Needs a license
      file downloadable from the console and droppable on the box, plus a wizard
      path that accepts it instead of an OTP. This is the last hard cloud
      dependency in the product.
- [x] **Cloud console UI for local accounts.** `InstanceDetail` has a read-only
      roster (with `reported_at`, so nobody mistakes a mirror for live state),
      the sign-in audit trail, and the local-accounts policy — state visible to
      everyone with access, the switch offered only to owners. The `Instances`
      list has a Local accounts column that distinguishes never-reported, none,
      blocked, and accounts-without-a-break-glass, which is what makes it a
      fleet view rather than forty page visits.
- [ ] **Stale local account nagging.** Now that `last_login_at` is reported,
      the console can flag accounts unused for 90+ days and break-glass accounts
      whose password has never been rotated. This is the part that actually
      fights the rot; the roster alone only makes it visible. The list column
      already surfaces the missing-break-glass case; staleness is the next one.
- [ ] **Service accounts / API keys.** Long-lived non-interactive credentials
      for third-party dashboards and scripts, so integrations stop borrowing a
      human's password. Should reuse the local signing key with a distinct scope
      rather than `scope: "runtime"`.
- [ ] **`internal/api/activate.NewServer` is dead code.** Nothing calls it; the
      main API server mounts the activation routes instead. It has already
      drifted (no local-owner step). Delete it, or wire it up and keep it in
      sync.
- [ ] **SAML / OIDC federation** — belongs in the *cloud* tier so an integrator
      can federate their own org's SSO. Never in the runtime, which must stay
      able to authenticate with nothing but itself. Enterprise customers will
      ask; every BAS competitor has AD integration.

## TLS — Cloud-Issued Certificates

Phase 1 is **done**: `internal/tlscert` generates a self-signed certificate on
first boot, persists it to the config dir, and both HTTP servers serve HTTPS by
default (`-tls=false` opts out). That encrypts the wire but does not prove
identity, so every browser shows an interstitial on first connect.

The remaining work removes that warning. Niagara stops at the self-signed
default and hands the operator a CSR to sign with their own enterprise CA — in
practice most sites never do it and everyone clicks through the warning. We have
a cloud every supervisor already heartbeats to, so we can do better.

- [ ] **DNS-01 issuance from the cloud.** Give each instance a public DNS name
      (`{instance-id}.rt.stratum.ecologik.io`) whose A record points at its
      *private* LAN IP — legal, and how Plex and UniFi solve the same problem.
      The cloud performs the DNS-01 challenge (the supervisor can't do HTTP-01
      from behind NAT) and returns a real CA-signed certificate.
- [ ] **Delivery and renewal over the existing heartbeat.** `HeartbeatLoop`
      already runs every 60s with a license-scoped token — extend that response
      to carry a renewed certificate. Validate before writing, the way the
      license refresh was designed to (see `storeRefreshedLicense` in git
      history), so a bad certificate can't take the API offline.
- [ ] **Register the LAN IP and track changes.** Certificate and DNS record both
      key off the current address; `tlscert.uncoveredAddrs` already detects a
      DHCP move and could trigger re-issuance.
- [ ] **Keep self-signed as the offline fallback.** Air-gapped sites and any
      supervisor that can't reach the cloud must keep serving TLS, so the
      generated certificate stays as the default path, not a temporary one.
- [ ] **HSTS — only after this lands.** HSTS plus a self-signed certificate
      produces a non-overridable interstitial in Chrome and would lock operators
      out of their own supervisor. Do not add the header until the chain is real.
- [ ] **Certificate visibility in Settings.** Show the active certificate, its
      SHA-256 fingerprint (`tlscert.Fingerprint`), SANs, and expiry, with a
      download link so an IT admin can push the self-signed cert to engineering
      laptops by GPO at sites that stay offline.

## Pending Cloud Deploy — Local Accounts

The runtime already reports its local-account roster and sign-in audit trail on
every heartbeat, and reads `local_accounts_enabled` off the access sync. Both
degrade safely against the currently deployed backend (unknown request fields
are ignored; an absent policy field leaves the setting alone), so the runtime
can ship first. Deploy `cloud/backend` to actually store any of it:

- `cloud/backend/src/shared/db.py` — `replace_local_accounts`, `put_auth_events`,
  `list_auth_events`, `set_local_accounts_enabled`, `local_accounts_enabled`
- `cloud/backend/src/handlers/instances.py` — heartbeat now stores the roster and
  audit events; `/access` returns `local_accounts_enabled`; three new console
  endpoints

The console UI is already built against these, so until the deploy lands the
Local accounts sections show their not-reported-yet states rather than failing.

No CDK change is needed — the audit rows reuse the existing `expires_ttl` TTL
attribute already configured on the table.

## Cloud Console — Instance Telemetry — Done

- [x] Heartbeat — `license.HeartbeatLoop`, every 60 s while licensed, carrying
      platform version plus the local-account roster and sign-in audit trail.
- [x] Platform version tracking — option 1 as recommended. `build.ps1` injects
      `license.platformVersion`; the heartbeat reports the *running* binary, not
      the value frozen into the license at provisioning time.
- [x] Version at `GET /api/v1/health`.

Not done: the heartbeat payload has no `uptime_seconds`. It is available locally
at `/diagnostics/status`; add it to the beat if the console ever wants to show
"up for N days" rather than just last-seen.

## Release Distribution

- [x] **Publish pipeline.** `build.ps1 -Release -Publish` uploads a versioned
      package to a private S3 bucket (`StratumReleases` stack) under immutable
      `releases/<version>/` keys, with SHA-256 alongside and a per-channel
      `manifests/<channel>.json` pointer. Republishing a version is refused
      without `-Force`. See `docs/releasing.md`.
- [x] **`supervisor.exe -version`** prints version, schema version, cloud URL,
      Go version and platform as JSON. It is the single source of truth for the
      release manifest and the first thing to ask a tester for.
- [ ] **`GET /downloads/installer/latest`** (licensing spec). The API Lambda
      already has bucket read access and `RELEASES_BUCKET` in its environment,
      so this is a handler: read `manifests/<channel>.json`, check the caller's
      subscription, return a presigned URL. Until it exists, distribution is
      `aws s3 presign` by hand.
- [ ] **Console Downloads page.** Nothing in `cloud/frontend` surfaces builds.
      Needs the endpoint above first.
- [ ] **Signing.** The zip is unsigned and the exe is unsigned, so Windows
      SmartScreen will warn every tester on first run. A code-signing
      certificate is the fix; the manifest's `sha256` is only a transport-
      integrity check, not proof of origin.
- [ ] **CI.** Everything runs from a developer machine today. Moving to GitHub
      Actions needs an OIDC role scoped to the releases bucket (never long-lived
      keys) and the version taken from a git tag. Worth it once building on a
      laptop is the bottleneck — see the end of `docs/releasing.md`.

## Before Testers — Remaining

Ship-blockers cleared: release build, migration runner, install path, version
reporting. What is left before handing binaries to people:

- [ ] **Deploy `cloud/backend`.** Local-account roster, audit and policy
      endpoints plus the console UI are written but not live. See "Pending Cloud
      Deploy" above.
- [ ] **Persistent log file.** `log.SetOutput(io.MultiWriter(os.Stderr, diagBuf))`
      in `cmd/supervisor/main.go` — under the SCM stderr is discarded and
      `diagBuf` is in memory, so a service restart destroys the only copy of the
      evidence. `/diagnostics/logs` shows the current process only. Needs a
      rotating file in the data dir. **This is the difference between "send me
      the log" and "please reproduce it."**
- [ ] **Backup command.** `docs/install.md` documents the stop/copy/start dance,
      which is enough for a pilot, but a `-backup <dir>` flag that snapshots both
      databases safely (SQLite online backup API, no service stop) would remove
      the biggest footgun before upgrades.
- [ ] **`defaultDataDir()` is a trap on Windows service installs.** It resolves
      via `os.UserConfigDir()` → `%APPDATA%`, which for LocalSystem is inside
      `C:\Windows\System32\config\systemprofile`. `scripts/install.ps1` passes
      `-data` explicitly so the shipped path is correct, but anyone installing by
      hand gets databases somewhere they will never find or back up. Consider
      defaulting to `%ProgramData%\ecoLogik\Stratum\data` on Windows — note
      that changing it would orphan existing dev databases under `%APPDATA%`, so
      it needs a migration or at least a loud startup warning.
- [ ] **Local break-glass recovery.** No way back in if the break-glass password
      is lost while the cloud is also unreachable. A `-reset-local-owner` flag
      would close it and gives away nothing — anyone who can run it already has
      filesystem access to the box.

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
  drives. **The manifest now exists** — `manifests/<channel>.json` in the
  releases bucket, written by `build.ps1 -Publish`, carrying version, key,
  `sha256`, and `schema_version`. The channel field is the staged-rollout seam.
  `schema_version` is there so an updater can tell that an upgrade crosses a
  schema change and snapshot the databases first.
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
