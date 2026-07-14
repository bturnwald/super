# BAS Supervisor

Open-source building automation supervisor — BACnet/IP polling, REST + WebSocket API, React dashboard.

## Requirements

- Go 1.23+
- Node.js 18+

## Run

**Backend** (API on `:8080`, SQLite in `./data`)
```powershell
go run ./cmd/supervisor -data ./data
```

**BACnet device simulator** (binds UDP `:47809`, useful for local testing)
```powershell
go run ./cmd/bacnet-sim
```

**Frontend dev server** (proxies `/api` to `:8080`)
```powershell
cd web
npm install
npm run dev
```

Open [http://localhost:5173](http://localhost:5173).

## Build

```powershell
# Go binary
go build -o supervisor.exe ./cmd/supervisor

# Production frontend bundle → web/dist/
cd web
npm run build
```

The supervisor serves `web/dist/` as static files when built; no separate frontend process needed in production.

## Seed data

On first boot with an empty database the app shows a setup wizard. To pre-seed from a JSON project file instead:

```powershell
go run ./cmd/supervisor -data ./data -project ./project.json
```

## Documentation

- [docs/bacnet.md](docs/bacnet.md) — BACnet/IP driver: wire protocol, services, concurrency model
- [docs/engine.md](docs/engine.md) — runtime orchestrator: registry, driver/poller lifecycle, bus, sheet executors
- [docs/api.md](docs/api.md) — REST API and WebSocket layer
- [docs/dataflow.md](docs/dataflow.md) — wire sheet graph engine: nodes, executor, built-in node types
- [docs/backlog.md](docs/backlog.md) — prioritized list of known gaps and planned work
