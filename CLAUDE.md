# BAS Supervisor — Claude Context

## What this project is
A Building Automation System (BAS) supervisor runtime. It polls BACnet/IP field devices, stores point values, exposes a REST + WebSocket API, and serves a React dashboard. The long-term goal is a Niagara-style open-source supervisor that runs on Windows as a service.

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
  store/          # SQLite persistence via modernc.org/sqlite (no CGo)
  bus/            # internal pub/sub event bus for point value updates
  dataflow/       # wire sheet node graph executor
web/              # React 18 + Vite + TypeScript + Tailwind + TanStack Query
```

## Running locally
```powershell
# Backend (API on :8080, data in ./data)
go run ./cmd/supervisor -data ./data

# BACnet device simulator (binds UDP :47809, exposes AI/AO/AV/BI/BO objects)
go run ./cmd/bacnet-sim

# Frontend dev server (proxies /api to :8080)
cd web; npm run dev
```

## Building
```powershell
go build ./...          # compile all Go packages
cd web; npm run build   # production frontend bundle → web/dist/
```

## Key conventions

### Go
- Module name: `bas-supervisor`
- Go 1.26+
- No CGo — SQLite via `modernc.org/sqlite`
- `internal/protocol/driver.go` defines the `Driver`, `Discoverer`, `ObjectBrowser`, and `PriorityController` interfaces. All protocol drivers implement these.
- Engine holds a `Registry` (networks/devices/points in memory) and one driver instance per network.
- API handlers are thin: validate input → call engine → JSON response. No business logic in handlers.
- Errors from protocol drivers propagate as `model.FaultValue()` (status ≠ 0); they are never fatal to the polling loop.

### TypeScript / React
- TanStack Query for all data fetching. Query keys: `['networks']`, `['devices']`, `['device', path]`, `['priority', pointPath]`, etc.
- All API hooks live in `web/src/api/network.ts`.
- API client in `web/src/api/client.ts` — base URL is `/api/v1`.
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
GET    /health
GET    /project

GET    /networks
POST   /networks
GET    /networks/*
PUT    /networks/*
DELETE /networks/*

GET    /devices
POST   /devices
GET    /devices/objects?path=    # browse BACnet object list
POST   /devices/points?path=     # add point to device
GET    /devices/*
DELETE /devices/*

GET    /points/priority?path=           # read priority array
POST   /points/override?path=           # write at priority {value, priority}
DELETE /points/override?path=&priority= # release priority slot
GET    /points/*
PUT    /points/*                        # write point value
DELETE /points/*

GET    /sheets
POST   /sheets
GET    /sheets/{id}
PUT    /sheets/{id}
DELETE /sheets/{id}

GET    /discover?network=   # BACnet Who-Is scan
GET    /history?point=&start=&end=&limit=

WebSocket: /ws
```

## Data persistence
SQLite in `%APPDATA%\bas-supervisor\` by default (overridden with `-data` flag).
Tables: networks, devices, points, point_values (latest value per point), history (time-series), sheets.

On first boot with an empty store, seed from a project JSON file via `-project ./project.json`.

## Backlog (priority order)
See `docs/backlog.md` for the full list. Current active focus:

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
