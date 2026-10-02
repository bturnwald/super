# BAS Supervisor — Claude Context

## What this project is
A Building Automation System (BAS) supervisor runtime. It polls BACnet/IP field devices, stores point values, exposes a REST + WebSocket API, and serves a React dashboard. The long-term goal is a Niagara-style open-source supervisor that runs on Windows as a service.

The project has **two deployable systems**:
- **Runtime** (`cmd/supervisor/`) — Go binary that runs on-site, serves the local dashboard
- **Cloud backend** (`cloud/`) — AWS Lambda + DynamoDB + API Gateway; handles accounts, licensing, and fleet management

## Repository layout
```
cmd/
  supervisor/     # main entrypoint — Go service (kardianos/service)
  bacnet-sim/     # BACnet/IP device simulator used for local dev/testing
internal/
  model/          # shared data types: Network, Device, Point, Value
  engine/         # runtime engine — manages drivers, polling loops, write queue
  protocol/       # driver interface + BACnet/IP implementation
    bacnet/       # full BACnet/IP stack (UDP, BVLC, NPDU, APDU, services)
  api/            # HTTP API (chi v5) + WebSocket hub
    activate/     # activation wizard HTTP handlers (exported: MakeGetInstance, MakeLogin, MakeOTP, MakeLocalOwner)
    auth/         # session JWT verification — Verifier, Authority, RequireRole
  localuser/      # accounts held on this supervisor: hashing, signing, CRUD, audit
  access/         # cached cloud member list (carries cloud revocations offline)
  cloudlink/      # whether the cloud is currently reachable
  store/          # SQLite persistence via modernc.org/sqlite (no CGo)
  bus/            # internal pub/sub event bus for point value updates
  dataflow/       # wire sheet node graph executor
  license/        # license JWT validation, LiveState, ProvisionState, HeartbeatLoop, AccessSyncLoop
web/              # React 18 + Vite + TypeScript + Tailwind + TanStack Query
  src/
    api/          # activation.ts, auth.ts, license.ts, network.ts, users.ts, client.ts
    pages/
      Users.tsx   # local account management
      activation/ # ActivationRouter.tsx, Login.tsx, LocalAdmin.tsx, OTPCode.tsx
scripts/          # install.ps1 / uninstall.ps1 — shipped in the release zip
cloud/
  backend/        # Python Lambda (aws-lambda-powertools), CDK infra
    src/
      handlers/   # auth.py, otp.py, instances.py
      shared/     # db.py, jwt_utils.py, auth.py
    stacks/       # api_stack.py, database_stack.py, releases_stack.py
    dev_reset.py  # resets DynamoDB instance/OTP records + local license.jwt for testing
  frontend/       # React cloud console (separate Vite app)
    src/pages/
      Instances.tsx      # fleet list — includes the local-accounts column
      InstanceDetail.tsx # members, local-account roster, sign-in audit, policy
private/          # dev RSA private key (dev-private.pem) — NOT committed; matches embedded public key
```

## Running locally (dev workflow)

Two terminals, always access the app through Vite at **http://localhost:5174**.
Never hit :8080 directly in dev — the embedded dist/ is a placeholder.

The backend serves **HTTPS** on :8080 using a self-signed certificate generated
on first boot (`internal/tlscert`, stored beside `license.jwt` in the config
dir). Vite proxies to `https://localhost:8080` with `secure: false`, so the
browser URL above is unchanged. Pass `-tls=false` for a plaintext backend — the
Vite proxy targets must then be switched back to `http`/`ws`.

```powershell
# Terminal 1 — Go backend (API on :8080, HTTPS)
.\build.ps1 -Run                 # default config dir (C:\ProgramData\ecoLogik\Stratum\config)
.\build.ps1 -Run -Data .\data   # local data dir

# Terminal 2 — Vite frontend (serves React app, proxies /api/* and /activate/* to :8080)
cd web; npm run dev              # http://localhost:5174

# Optional — BACnet device simulator
go run ./cmd/bacnet-sim

# Dev reset (clears DynamoDB instance record, local license.jwt, and local
# accounts, then re-enters provisioning). Stop the runtime first — config.db is
# locked while it runs. Pass --keep-local-users to leave local accounts alone.
python cloud/backend/dev_reset.py --profile ecologik
```

## Building

The supervisor binary **must** be built via `build.ps1` — it injects the cloud API
URL and version at compile time using Go ldflags. Never use a bare `go build`.

```powershell
.\build.ps1                          # DEV build — API only, no dashboard embedded
.\build.ps1 -Run                     # go run with same ldflags (dev)
.\build.ps1 -Run -Data .\data        # go run, local data dir
.\build.ps1 -Release                 # builds web/, embeds it — this is a distributable
.\build.ps1 -Release -Package        # ...and zips it with the installer → release/
.\build.ps1 -Release -Publish -Version 0.2.0   # ...and upload it to S3 (implies -Package)
.\build.ps1 -CloudURL https://...    # one-off URL override
.\build.ps1 -Version 1.0.0           # one-off version override

supervisor.exe -version              # what this binary is, as JSON
```

Publishing is documented in **`docs/releasing.md`**. Short version: builds go to
a private S3 bucket (`StratumReleases` CDK stack) under immutable
`releases/<version>/` keys, with a per-channel `manifests/<channel>.json`
pointer. Republishing an existing version is refused — a version that changes
meaning makes every bug report about it unreproducible.

Manifest fields come from running `supervisor.exe -version` on the binary just
built, never from restating the build parameters, so the published metadata and
the shipped exe cannot disagree. The packaging step fails if they do.

**Dev vs release is a Go build tag, not a runtime flag.** `cmd/supervisor/embed_dev.go`
(`!release`) returns a nil SPA filesystem; `embed_release.go` (`release`) embeds
`cmd/supervisor/dist`, which `-Release` stages from `web/dist` right before compiling.

There is deliberately no third state. A release binary that has not had the
frontend built **fails to compile** (`pattern all:dist: no matching files found`)
rather than shipping a working API with a blank page — which is exactly what the
old committed placeholder did. `Sync-EmbeddedDist` also rejects a staged
`index.html` that looks like a placeholder or is implausibly small.

Because `cmd/supervisor/dist/` is only referenced under the release tag, a plain
`go build ./...` and `go test ./...` work on a fresh clone with that directory absent.

**Four ldflags injected by build.ps1:**
- `bas-supervisor/internal/api.cloudAuthBaseURL` — runtime login proxy to cloud
- `bas-supervisor/internal/api/activate.cloudBaseURL` — activation wizard
- `bas-supervisor/internal/license.heartbeatCloudURL` — cloud heartbeat sender
- `bas-supervisor/internal/license.platformVersion` — reported to cloud (default: "alpha-0.1")

## License / Activation system

### How it works
1. On first boot, no `license.jwt` exists → runtime enters **provisioning mode**
2. Frontend shows the activation wizard (`/activate/*` routes)
3. Integrator logs in with their Stratum cloud account → cloud validates credentials
4. Integrator enters an OTP code → cloud provisions the instance, returns a signed `license.jwt`
5. `license.jwt` is saved to the config dir (`C:\ProgramData\ecoLogik\Stratum\config\`)
6. The break-glass local owner collected at wizard step 2 is written to the store
7. `onProvisioned` callback runs synchronously — validates the JWT, updates `license.LiveState`
8. Frontend refetches `/api/v1/health`, sees `mode: "licensed"`, navigates to `/`
9. After OTP success the integrator is also auto-logged into the runtime (credentials passed through the wizard)

Wizard order is **login → local admin → OTP**. The local owner is collected
before provisioning and held in memory on `ProvisionState`, written only once
the license lands. Asking afterwards would need an unauthenticated
"create the first owner" endpoint on the building LAN. See
`docs/specs/stratum-auth-spec.md`.

### Key files
| File | Role |
|---|---|
| `internal/license/license.go` | `LoadPublicKey`, `ValidateLicense`, `Claims` struct, `SaveLicense` |
| `internal/license/state.go` | `LiveState` — atomic license result, updated after OTP without restart |
| `internal/license/provision.go` | `ProvisionState` — in-memory session token during wizard flow |
| `internal/license/heartbeat.go` | `HeartbeatLoop` — pings cloud every 60s when licensed |
| `internal/license/instance.go` | `LoadOrCreateInstance` — generates/persists instance UUID |
| `internal/license/keys/dev-public.pem` | Embedded RSA public key; **must match** `private/dev-private.pem` |
| `internal/api/activate/handlers.go` | `MakeGetInstance`, `MakeGetStatus`, `MakeLogin`, `MakeOTP`, `MakeLocalOwner` |
| `internal/api/server.go` | Registers `/activate/*` routes outside `/api/v1`; wires `onProvisioned` |
| `web/src/pages/activation/` | `ActivationRouter.tsx`, `Login.tsx`, `LocalAdmin.tsx`, `OTPCode.tsx` |

### RSA key setup (dev)
- Cloud signs `license.jwt` with key stored in AWS Secrets Manager secret `stratum/jwt-private-key` (region: us-east-2)
- Runtime validates with `internal/license/keys/dev-public.pem` (embedded via `//go:embed`)
- `private/dev-private.pem` is a local copy of the Secrets Manager key — **must match**
- To update Secrets Manager: `aws secretsmanager put-secret-value --secret-id stratum/jwt-private-key --region us-east-2 --secret-string (Get-Content "private\dev-private.pem" -Raw)`
- To force Lambda cold start after key change: `aws lambda update-function-configuration --function-name stratum-api --region us-east-2 --description "refresh jwt key"`
- To regenerate `dev-public.pem` from `dev-private.pem`: `go run ./private/pubkey.go`

### `Claims` struct (license JWT payload)
```go
type Claims struct {
    IntegratorID string `json:"integrator_id"`
    InstanceID   string `json:"instance_id"`
    jwt.RegisteredClaims  // sub, iat only — no exp (permanent license)
}
```

## Authentication

Full design in **`docs/specs/stratum-auth-spec.md`**. The short version:

**Two authorities can mint a session for a supervisor**, and both produce the
same shape of RS256 token (`scope: "runtime"`, `instance_id`, `role`, `tv`), so
`RequireRole` and every downstream check work identically for either.

| | Cloud session | Local session |
|---|---|---|
| `iss` claim | absent (`auth.IssuerCloud`) | `stratum-local` |
| Signed with | cloud key (Secrets Manager) | per-instance key, `config/session-key.pem` |
| Revocation via | `internal/access.List` (5-min sync, fails **open** before first sync) | local user table (fails **closed**) |
| `source` in `/auth/me` | `cloud` | `local` |

`auth.Verifier` resolves `iss` to a key *inside* the JWT key function, so a
token cannot claim an issuer it was not signed by. `Source` is stamped after
verification from the authority that verified it — never read from the token.

**Login routing** (`POST /api/v1/auth/login`): if a local account exists for
that email it is the whole answer, success or failure, with no cloud call.
Everything else proxies to the cloud. Never fall through from a failed local
password to the cloud — it would let one email resolve to two identities.

**The break-glass account** is the first local account, created in the
activation wizard. Always owner; cannot be deleted, disabled, or demoted;
exempt from the cloud's local-accounts policy; every use logged as
`break_glass_login` and reported to the console. At most one per supervisor.

**Governance** is what keeps local accounts from rotting the way they do on
Niagara: the roster and every sign-in are reported to the cloud console on each
heartbeat, and an owner can switch local accounts off per instance from the
console (`local_accounts_enabled` on the access sync response).

### Rules when touching this code
- Local passwords are argon2id (`internal/localuser`), minimum 12 characters.
  Never bcrypt, never a bare hash, never a plaintext password past
  `PrepareAccount`.
- Password hashes never leave `internal/store` except inside
  `Service.Authenticate`. The cloud roster has no field for one.
- Anything that changes a credential or disables an account **must** bump
  `token_version` — that is the only mechanism that ends live sessions.
- New cloud-policy fields decoded from the access sync must be **pointers**, so
  a cloud that has not shipped them yet leaves the setting alone rather than
  reading absent as "off".
- Anything that puts an operator on a degraded path must say so in the UI. See
  `internal/cloudlink` and the banners in `Layout.tsx` / `RuntimeLogin.tsx`.

## Cloud backend

### Stack
- AWS Lambda (Python 3.12, `aws-lambda-powertools`)
- DynamoDB single-table (`stratum`), GSI1 (email lookup), GSI2 (user→instances)
- API Gateway HTTP API
- Secrets Manager: `stratum/jwt-private-key` (RSA PEM), `stratum/resend-api-key`
- CDK in `cloud/backend/stacks/`

### Deploy
```powershell
# Lambda code only (fast)
cd cloud/backend
python deploy.py   # or however the project deploys Lambda

# Full CDK (infra changes)
cdk deploy --profile ecologik

# Release bucket only — needed once before the first `build.ps1 -Publish`
cdk deploy StratumReleases --profile ecologik
```

Stacks: `StratumDatabase` (DynamoDB), `StratumApi` (Lambda + API Gateway),
`StratumReleases` (private S3 bucket for published builds). The API stack takes
the releases bucket and already has read access plus `RELEASES_BUCKET` in its
environment, so the installer-download endpoint from the licensing spec is a
handler change with no infrastructure work behind it.

### Key endpoints (cloud, prefix `/v1`)
```
POST /auth/login          # email+password → JWT (scope: "runtime" for runtime login)
POST /auth/register
POST /integrators/me/otp  # generate OTP code (integrator only)
POST /instances/provision  # OTP + instance_id → license_token
POST /instances/{id}/heartbeat  # runtime pings with license JWT; carries local roster + audit events
GET  /instances/{id}/access     # runtime polls; members + local_accounts_enabled
GET  /integrators/me/instances
GET  /instances/{id}
GET  /instances/{id}/local-accounts          # console — read-only roster reported by the runtime
PUT  /instances/{id}/local-accounts-policy   # owner — {enabled: bool}
GET  /instances/{id}/auth-events             # console — reported sign-in audit trail
```

### Local-account reporting
The heartbeat handler stores the roster at `sk=LOCAL_ACCOUNTS` and audit rows at
`sk=AUTHEVENT:<ts>:<id>` (TTL one year via `expires_ttl`). It also denormalises
a summary — `local_account_count`, `local_account_enabled_count`,
`local_account_break_glass`, `local_accounts_reported_at` — onto the INSTANCE
record, so the fleet list can render its column without reading every roster.
`db.local_accounts_summary` returns None for an instance that has never
reported, which the console distinguishes from one reporting zero accounts.

### `db.py` date formats
- `provisioned_at`, `created_at`, `updated_at`, `invited_at`: Unix seconds (int)
- `last_heartbeat`: ISO 8601 string (e.g. `2026-08-20T17:22:49.123456+00:00`) — frontend expects string

### AWS profile for dev
Use `--profile ecologik` for all AWS CLI and boto3 calls in dev.

## Key conventions

### Go
- Module name: `bas-supervisor`
- Go 1.26+
- No CGo — SQLite via `modernc.org/sqlite`
- `internal/protocol/driver.go` defines the `Driver`, `Discoverer`, `ObjectBrowser`, and `PriorityController` interfaces. All protocol drivers implement these.
- Engine holds a `Registry` (networks/devices/points in memory) and one driver instance per network.
- API handlers are thin: validate input → call engine → JSON response. No business logic in handlers.
- Errors from protocol drivers propagate as `model.FaultValue()` (status ≠ 0); they are never fatal to the polling loop.
- Do NOT hardcode secrets, AWS ARNs, or cloud URLs in source — use ldflags (build.ps1) or env vars.

### TypeScript / React
- TanStack Query for all data fetching. Query keys: `['networks']`, `['devices']`, `['device', path]`, `['priority', pointPath]`, `['health']`, `['me']`, etc.
- All API hooks live in `web/src/api/network.ts` (BAS data) or `web/src/api/auth.ts` (session).
- API client in `web/src/api/client.ts` — base URL is `/api/v1`.
- Session JWT stored in `localStorage` under key `stratum:session`; sent as `Authorization: Bearer` header.
- Which authority issued the session comes from `useMe().source`, never from decoding the token client-side.
- `React.Fragment` with explicit `key` prop required when `.map()` returns multiple siblings.

## BACnet driver (`internal/protocol/bacnet/`)

### Files
| File | Role |
|---|---|
| `constants.go` | Object types, property IDs, BVLC/APDU/service codes, tag numbers |
| `encoding.go` | BACnet application-tag encode/decode (ReadTagValue, AppendReal, etc.) |
| `packet.go` | BVLC + NPDU builders; `UnicastPacket`, `UnicastPacketRouted`, `ParsePacket` |
| `client.go` | UDP socket, send/receive loop, invoke ID management, COV dispatch |
| `services.go` | High-level service methods: `ReadProperty`, `WriteProperty`, `ReadPropertyMultiple`, `SubscribeCOV`, `ReadObjectList` — all accept `*Routing` |
| `driver.go` | `Driver` struct — implements all protocol interfaces; device registry; polling helpers |

### What is implemented
- WhoIs / IAm discovery
- ReadProperty, ReadPropertyMultiple (chunked by MaxAPDU)
- WriteProperty with priority
- COV subscriptions with renewal loop
- BBMD foreign device registration with renewal
- Priority array read/write/release (property 87)
- Network-layer routing: NPDU DNET/DADR for devices behind a BACnet router (MS/TP, Ethernet, etc.)
- MaxAPDU auto-fetch on device add (background goroutine, atomic update)

### What is NOT implemented yet (known gaps)
- Segmented transfers (responses > maxAPDU bytes fail silently, fall back to serial reads)
- Exponential backoff for offline/unreachable devices (polls at full rate always)
- Segmented request send-side (writing large values)

### Device props (BACnet)
| Key | Type | Notes |
|---|---|---|
| `host` | string | required — IP address (or router IP for routed devices) |
| `port` | int | default 47808 |
| `device_instance` | int | BACnet device instance number |
| `max_apdu` | int | populated automatically from I-Am (discovery) or fetched on add |
| `bacnet_network` | int | DNET — required only for devices behind a router |
| `bacnet_mac` | string | DADR as hex, e.g. `"03"` for MS/TP node 3 |

### Point props (BACnet)
| Key | Type | Notes |
|---|---|---|
| `object_type` | int | BACnet object type (0=AI, 1=AO, 2=AV, 3=BI, 4=BO, 5=BV, etc.) |
| `object_instance` | int | BACnet object instance number |
| `property_id` | int | optional, defaults to PresentValue (85) |

### Network props (BACnet/IP)
| Key | Type | Notes |
|---|---|---|
| `port` | int | local UDP bind port, default 47808 |
| `bbmd` | string | optional — BBMD address `"host:port"` for foreign device registration |
| `fd_ttl` | int | foreign device TTL seconds, default 60 |

## API routes (`/api/v1`)
```
GET    /health                  # mode + cloud reachability + local_login_available
GET    /license                 # {"licensed":bool,"instance_id","integrator_id"}
POST   /auth/login              # local account first, else proxies to cloud → {token, source}
POST   /auth/logout
GET    /auth/me                 # includes "source":"local"|"cloud"
POST   /auth/password           # change your own password — local sessions only

GET    /users                   # owner — local accounts + policy + has_break_glass
POST   /users                   # owner
GET    /users/events            # owner — local sign-in audit trail
PATCH  /users/{id}              # owner — name / role / disabled
POST   /users/{id}/password     # owner — reset without the old password
DELETE /users/{id}              # owner

GET    /project
PUT    /project
POST   /project/reset

GET    /networks
POST   /networks
GET    /networks/*
PUT    /networks/*
DELETE /networks/*

GET    /devices
POST   /devices
GET    /devices/objects?path=
POST   /devices/points?path=
GET    /devices/*
DELETE /devices/*

GET    /points/priority?path=
POST   /points/override?path=
DELETE /points/override?path=&priority=
POST   /points/poll?path=
GET    /points/*
PUT    /points/*
PATCH  /points/*
DELETE /points/*

GET    /sheets/folders
POST   /sheets/folders
PUT    /sheets/folders/{id}
DELETE /sheets/folders/{id}
GET    /sheets
POST   /sheets
GET    /sheets/{id}
PUT    /sheets/{id}
PUT    /sheets/{id}/folder
DELETE /sheets/{id}

GET    /discover?network=
GET    /history?point=&start=&end=&limit=
GET    /diagnostics/logs
GET    /diagnostics/status
GET    /settings/auto-restart
PUT    /settings/auto-restart

WebSocket: /ws   # auth via ?token= query param
```

### Activation routes (outside /api/v1, no auth)
```
GET  /activate/instance    # {"instance_id":"..."}
GET  /activate/status      # {"step":"...","detail":"..."}
POST /activate/login       # proxies to cloud auth
POST /activate/local-owner # validates + hashes the break-glass account, held in memory
POST /activate/otp         # proxies to cloud provision, saves license.jwt, writes the local owner
```

## Data persistence
Config dir default: `C:\ProgramData\ecoLogik\Stratum\config\`
 — license.jwt, instance.json, tls-cert.pem, tls-key.pem, session-key.pem

Data dir default: `%APPDATA%\bas-supervisor\` — SQLite databases.

**The data dir default is a trap for service installs.** `defaultDataDir()` uses
`os.UserConfigDir()`, which under the LocalSystem service account resolves to
`C:\Windows\System32\config\systemprofile\AppData\Roaming` — nobody looks
there and nobody backs it up. `scripts/install.ps1` therefore passes `-data`
explicitly (`C:\ProgramData\ecoLogik\Stratum\data`). Any other install path
must do the same. See `docs/backlog.md`.

### Schema migrations
`internal/store/migrate.go` runs ordered, idempotent migrations at `Open`,
stamping `schema_version` in the `meta` table. Rules: append only, never edit a
shipped migration, and write every one to tolerate replay (use `addColumn`, not
bare DDL) — databases predating the runner are stamped 0 and replay the whole
list. A database at a **higher** version than the binary knows is refused at
startup rather than opened, because that is what a rolled-back upgrade looks
like and older code writing into a newer schema is unrecoverable.
`store.SchemaVersion()` is reported at `GET /api/v1/diagnostics/status`.
The history DB is deliberately unversioned — one append-only table.

Tables: networks, devices, points, point_values (latest value per point),
history (time-series), sheets, sheet_folders, meta, local_users, auth_events.

`local_users` and `auth_events` are **not** cleared by `ClearAll` — a project
reset must not delete the accounts needed to sign back in and finish the job.

## Backlog (priority order)
See `docs/backlog.md` for the full list. Current active focus:

**Pending cloud deploy**
- `cloud/backend/src/shared/db.py` — `update_heartbeat` now stores ISO string (was Unix int); deploy needed
- `cloud/backend/src/handlers/instances.py` — heartbeat endpoint already deployed

**Next up — BACnet**
- Segmented transfer support (receive side) — real 200+ point controllers hit this
- Offline backoff — exponential retry for unreachable devices
- Object name read-back — populate point name from `Object_Name` property on add

**QoL / UI**
- History/Trend chart UI (backend store exists, no frontend yet)
- Dashboard page
- Toast notifications for save/error feedback

**Tabled**
- Virtual/HTTP network refactor — `virtual` protocol is misnamed; intended for HTTP/REST service adapters, not in-memory points. Full design needed before implementing.
