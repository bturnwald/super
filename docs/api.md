# API Layer

`internal/api` exposes the engine over HTTP (REST, chi v5) and WebSocket
(gorilla/websocket). Handlers are intentionally thin: decode request →
call the engine → persist via the store if needed → encode response. No
business logic lives here — see [docs/engine.md](engine.md) for what actually
happens when, say, a point is written.

## HTTP server (`server.go`)

`NewServer(Deps)` builds one `chi.Router`, wires every route, and wraps it in a
`*http.Server` (15s read/write timeouts, 60s idle). `Deps` is a struct rather
than a parameter list because the list had outgrown the point where the call
site was readable; see `internal/api/server.go` for the fields. Two of them are
nilable and change the shape of the router: `SPA` (nil in dev, where Vite
serves the frontend) and `LocalUsers` (nil disables local sign-in and unmounts
the `/users` routes entirely).

Middleware: `middleware.Recoverer` (chi's panic recovery, last line of defense
beneath `safeguard.Try`), `middleware.RealIP`, `corsHeaders` (allow-list driven
by the `ALLOWED_ORIGINS` env var; no header at all in production, where the SPA
is same-origin), and `maxBodySize` at 1 MiB.

`Start(ctx)` launches the WebSocket hub's `Run` loop in a goroutine, then
`ListenAndServe`s; a separate goroutine watches `ctx.Done()` and calls
`http.Server.Shutdown` with a 5s grace period. There's no separate `Stop`
method — cancel the context.

### Routes

All REST routes are mounted under `/api/v1`. Exact-path routes are registered
*before* wildcard (`/*`) routes of the same prefix so chi resolves e.g.
`/devices/objects` to its own handler rather than falling into the
`/devices/*` (get-by-path) handler.

Routes are grouped by the privilege they need. Everything except the public
group sits under `Verifier.Middleware()`; the operate and configure groups add
`auth.RequireRole(auth.RoleTechnician)` and `auth.RequireRole(auth.RoleOwner)`
respectively.

| Group | Routes |
|---|---|
| Public (no auth) | `GET /health`, `GET /license`, `POST /auth/login`, `POST /auth/logout` |
| Session | `GET /auth/me`, `POST /auth/password` (local sessions only) |
| Local accounts (owner) | `GET/POST /users`, `GET /users/events`, `PATCH/DELETE /users/{id}`, `POST /users/{id}/password` |
| Health/project | `GET /health`, `GET/PUT /project`, `POST /project/reset` |
| Settings | `GET/PUT /settings/auto-restart` |
| Diagnostics | `GET /diagnostics/logs`, `GET /diagnostics/status` |
| Networks | `GET/POST /networks`, `GET/PUT/DELETE /networks/*` |
| Devices | `GET/POST /devices`, `GET /devices/objects?path=`, `POST /devices/points?path=`, `GET/DELETE /devices/*` |
| Points | `GET /points`, `GET /points/priority?path=`, `POST/DELETE /points/override?path=`, `GET/PUT/DELETE /points/*` |
| Sheets | `GET/POST /sheets`, `GET/PUT/DELETE /sheets/{id}`, `PUT /sheets/{id}/folder` |
| Sheet folders | `GET/POST /sheets/folders`, `PUT/DELETE /sheets/folders/{id}` |
| Discovery/History | `GET /discover?network=`, `GET /history?point=&start=&end=&limit=` |
| WebSocket | `GET /ws` (mounted outside `/api/v1`) |

Wildcard routes (`/networks/*`, `/devices/*`, `/points/*`) reconstruct the
full path from the chi wildcard via `pathParam(r)` — every entity is
addressed by its full hierarchical path string (e.g.
`/net/<id>/<device-id>/<point-id>`), not a bare ID, because that path *is*
the entity's identity throughout the registry, bus, and store.

### Authentication

Two authorities may sign a session for a supervisor: the Stratum cloud, and —
when local accounts are enabled — the supervisor itself. `auth.Verifier` holds
one `Authority` per issuer and resolves the token's `iss` claim to a key
**inside** the JWT key function, so a token cannot claim an issuer it was not
signed by. Each authority brings its own `Revocations` implementation: the
cached cloud member list for cloud sessions, the local user table for local
ones.

`UserClaims.Source` is stamped after verification from the authority that
verified the token, never decoded from the token itself. Handlers read it via
`claims.IsLocal()`.

`POST /auth/login` routes on the email: a local account owns the answer for its
own address, everything else proxies to the cloud. A failed local password does
**not** fall through to the cloud.

`/ws` is the one route that accepts a token outside the `Authorization` header
(browsers cannot set headers on a WebSocket upgrade). `makeAuthenticatedWS`
promotes `?token=` into the header and runs the same middleware — the query
parameter is not accepted anywhere else, which `TestQueryParamTokenIsNotAccepted`
pins.

Full design: `docs/specs/stratum-auth-spec.md`.

### Response shapes

`networkResponse`/`deviceResponse`/`pointResponse` are hand-written DTOs
(not the raw `model.*` structs) so the wire format is stable independent of
internal model changes. Notably:
- `deviceResponse.Host` is pulled out of `Props["host"]` as a top-level
  convenience field for the frontend device list, even though the
  authoritative value lives in `Props`.
- `pointResponse` always includes the live `Value`/`Status`/`Timestamp` from
  `Point.Current` — there's no separate "get value" endpoint; getting a
  point's metadata and its current value are the same request.
- List endpoints (`makeListNetworks`/`makeListDevices`/`makeListPoints`)
  filter out anything under the engine's hidden internal network
  (`engine.IsInternalPath`) so wire-sheet-backed points never appear in the
  Network page.

### Persistence pattern

Every mutating handler follows the same shape: call the engine (which
applies the change to the live registry/driver), then — only if it
succeeded — best-effort persist via the store (`_ = st.SaveX(...)`, errors
logged inside the store layer, not surfaced to the HTTP caller). This means
a save failure doesn't roll back the in-memory change; the entity is live
but might not survive a restart. This is an accepted tradeoff, not an
oversight — see `internal/store`'s async batched-write design in
[docs/bacnet.md](bacnet.md#known-gaps) (point values/overrides) for the
related durability-vs-latency tradeoff.

`makeRemovePoint` deletes both the point row and its persisted value
(`DeletePoint` + `DeletePointValue`) so removing a point doesn't leave an
orphaned `point_values` row behind.

### Priority array endpoints

`POST /points/override?path=` (body `{value, priority}`) and
`DELETE /points/override?path=&priority=N` map directly onto
`Engine.WritePointAtPriority`/`Engine.ReleasePoint`, which in turn require
the network's driver to implement `protocol.PriorityController` — both
validate `priority` is in `1..16` before calling the engine, returning
`400` rather than letting an out-of-range priority reach the driver.

### Discovery response shaping

`makeDiscover` defaults to the first `bacnet-ip` network in the registry if
no `?network=` is given (convenience for the common single-network case),
then reshapes each discovered `*model.Device`'s `Props` map into a flat
`discoveredResp` struct — discovery results are *candidates* the frontend
shows for the user to pick from, not yet-registered devices, so they're
shaped differently from `deviceResponse`.

### Sheet folders

Wire sheets can be organized into an arbitrarily nested folder tree (the
Sheets page's collapsible nav tree). Folders are pure organizational
metadata with no runtime/execution behavior — they live in `internal/store`
only and `makeListSheetFolders`/`makeAddSheetFolder`/`makeUpdateSheetFolder`
talk to the store directly, with no `*engine.Engine` involvement (the same
reasoning as `makeGetHistory` querying the store directly rather than
through the engine). `makeDeleteSheetFolder` is the one exception — deleting
a folder cascades to every descendant folder and every sheet inside any of
them, so it must call `eng.RemoveSheet` for each doomed sheet (stopping its
executor) in addition to the store deletes.

A sheet's folder placement (`dataflow.Sheet.FolderID`) is serialized
alongside the graph itself — same pattern as `NodePositions`, pure UI
metadata the dataflow engine itself never inspects (see
[docs/dataflow.md](dataflow.md)). This means `makeUpdateSheet` (the editor's
full-graph save) has to actively *preserve* the sheet's current `FolderID`
before re-adding it, since the editor's save payload never includes
folder placement — moving a sheet between folders is exclusively done via
the lightweight `PUT /sheets/{id}/folder` endpoint
(`makeMoveSheet`), which mutates the engine's live `*dataflow.Sheet` in
place rather than going through `RemoveSheet`/`AddSheet`, since changing a
folder never touches the graph or its running executor.

`makeUpdateSheetFolder` (rename and move-folder share one endpoint, since
both are just "update name/parent_id") and `makeDeleteSheetFolder` both walk
the flat folder list to compute a descendant-ID set
(`sheetFolderDescendants`) — for cascade-delete, and for rejecting a
reparent that would move a folder into its own descendant (which would
otherwise silently create a cycle the tree-building code can't terminate
on).

## WebSocket (`internal/api/ws`)

### Hub (`hub.go`)

One `Hub` per server, holding all connected `*Client`s and three subscription
indexes: `pathSubs` (point path → clients), `allSubs` (clients subscribed to
every point), `sheetSubs` (sheet ID → clients). `Hub.Run` subscribes once to
the bus's wildcard channel (`bus.SubscribeAll`) and fans every event out via
`broadcast` — there is exactly one bus subscription regardless of how many
WebSocket clients are connected; per-client filtering happens in `broadcast`
by checking each event's path against `pathSubs`/`allSubs`.

`sendToClient` is non-blocking: if a client's outbound buffer (256 messages)
is full, the client is disconnected (`removeClient`) rather than blocking
the broadcast loop — one slow browser tab can't stall delivery to everyone
else.

Subscribing (`subscribe(c, path)`) immediately pushes the current cached
value from the registry, so a newly-subscribed client doesn't have to wait
for the next change to see where a point currently stands. The same pattern
applies to `subscribeSheet` (pushes the executor's current slot snapshot via
`Executor.AllSlotValues`).

`PushSheetSlots` is the callback the engine invokes after every wire sheet
executor wave settles (wired via `Engine.SetSlotPusher` at server startup) —
it's the only way slot values reach connected clients; there's no polling
endpoint for sheet state.

### Client (`client.go`)

Each connection runs two goroutines:
- **`readPump`** — reads JSON `ClientMessage`s and dispatches by `action`
  (see below); enforces a 1024-byte max message size and a 60s read deadline
  refreshed by pong frames (standard gorilla/websocket keepalive pattern).
  Message handling runs inside `safeguard.Try` so a malformed/malicious
  client message can't panic the read loop.
- **`writePump`** — drains the client's outbound channel to the socket and
  sends a ping every 54s (`9/10` of the 60s pong wait) to keep intermediary
  proxies/load balancers from closing the connection.

#### Client actions

| `action` | Effect |
|---|---|
| `subscribe` (path) | Subscribe to value changes for one point |
| `unsubscribe` (path) | Unsubscribe from one point |
| `subscribe_all` | Subscribe to every point's value changes (used by the Admin page's Activity Feed) |
| `subscribe_sheet` (path = sheet ID) | Subscribe to live slot values for one wire sheet |
| `unsubscribe_sheet` | Unsubscribe from a sheet |
| `write` (path, value) | Write a point value directly over the socket (calls `Engine.WritePoint`) — an alternative to the REST `PUT /points/*` for clients that already hold the socket open |

Unknown actions and malformed messages get an `ErrorMessage` reply rather
than silently failing, so the frontend can surface API misuse during
development.

### Message types

```ts
// server → client
{ type: "value", path, value, status, ts }
{ type: "sheet_slots", sheet_id, slots: { [nodeId]: { [slotName]: value } } }
{ type: "error", message }

// client → server
{ action: "subscribe" | "unsubscribe" | "subscribe_all" | "subscribe_sheet" | "unsubscribe_sheet" | "write", path?, value? }
```

These are hand-maintained on both sides — `web/src/api/ws.ts`'s
`PointEvent`/`SlotValues` types and the `useAllPointEvents`/`useSheetSlots`
hooks mirror this shape exactly; if you change one, change the other.

## Testing

Automated coverage is deliberately narrow and concentrated on the parts where a
mistake is a security hole rather than a bug:

- `internal/api/server_test.go` builds the real router through `NewServer`, so
  it exercises the actual route wiring rather than a stand-in. It pins that the
  activation routes close once licensed, that public routes are unaffected by
  that gate, and that protected routes reject an unauthenticated request.
- `internal/api/auth/middleware_test.go` covers signature, scope, instance pin,
  role ranking, revocation by token version, that a token in the query string is
  refused outside `/ws`, and that the issuer claim binds to the key that signed
  it (all four cloud/local key-and-issuer combinations).
- `internal/localuser` covers hashing, the password policy, lockout, revocation
  on password change, the break-glass protections, and the cloud policy.

Everything else is still manual: `curl`/`Invoke-RestMethod` against a scratch
`cmd/supervisor` instance — see the "Testing" section of
[docs/bacnet.md](bacnet.md) for the process-hygiene practice used when doing
this alongside another running dev instance.
