# Stratum — Remote Access Tunnel Infrastructure Spec

## Overview

The Stratum tunnel provides secure, zero-configuration remote access to onsite runtime instances. The onsite runtime establishes a persistent outbound WebSocket connection to the Stratum cloud relay on startup. Integrators access their sites through the cloud console, which proxies traffic through the relay to the runtime. No inbound firewall rules, port forwarding, VPN, or static IP is required at the site.

---

## Design Principles

- **Outbound only from the runtime** — the runtime never listens for inbound connections from the internet
- **Port 443 / TLS only** — looks like normal HTTPS traffic to any firewall or IT department
- **Permanent license, optional tunnel** — the runtime operates fully without the tunnel; tunnel loss never affects local BAS operation
- **End-to-end encrypted** — the relay stitches connections but does not decrypt application payload
- **Auto-reconnecting** — tunnel drops are transient; runtime reconnects automatically
- **No IT negotiation required** — the integration story is "outbound port 443, which you already have"

---

## Architecture

```
┌─────────────────────────────┐         ┌──────────────────────────┐         ┌─────────────────────┐
│     Onsite Runtime          │         │   Stratum Cloud Relay    │         │  Integrator Browser │
│                             │         │                          │         │                     │
│  ┌─────────────────────┐   │  wss://  │  ┌────────────────────┐ │  HTTPS  │  ┌───────────────┐  │
│  │  Tunnel Client      │───┼──────────┼─►│  Relay Server      │◄┼─────────┼──│  Console UI   │  │
│  │  (outbound WS)      │◄──┼──────────┼──│  (proxy + registry)│─┼─────────┼─►│               │  │
│  └─────────────────────┘   │         │  └────────────────────┘ │         │  └───────────────┘  │
│                             │         │                          │         │                     │
│  BAS Runtime (local only)   │         │  tunnel.stratum.io       │         │  console.stratum.io │
└─────────────────────────────┘         └──────────────────────────┘         └─────────────────────┘
```

### Components

**Tunnel Client (Go — onsite runtime)**
- Runs as a goroutine inside the existing runtime process
- Establishes outbound WSS connection to relay on startup
- Authenticates with instance credentials
- Proxies HTTP requests from relay to local runtime HTTP server
- Reconnects automatically on disconnect

**Relay Server (Go — cloud)**
- Accepts and authenticates inbound tunnel connections from runtimes
- Maintains registry of online instances (instance_id → tunnel socket)
- Accepts inbound HTTPS requests from console/browser
- Routes requests to the correct runtime tunnel connection
- Handles connection lifecycle, heartbeats, and cleanup

**Console Integration**
- Cloud console checks relay registry for instance online status
- Remote access button proxies browser traffic through relay
- Shows last-seen timestamp when instance is offline

---

## Tunnel Client (Runtime Side)

### Startup Behavior

```
Runtime starts
  └─► License validates successfully
        └─► Tunnel client goroutine starts
              └─► Connect to wss://tunnel.stratum.io/connect
                    └─► Send auth handshake (instance_id + signed token)
                          └─► Relay registers instance as online
                                └─► Hold connection open, process proxied requests
```

### Authentication Handshake

On WebSocket connect, the runtime sends a JSON auth frame:

```json
{
  "type": "auth",
  "instance_id": "uuid-v4",
  "token": "signed JWT from license file",
  "platform_version": "semver",
  "timestamp": "ISO-8601"
}
```

Relay responds:

```json
{
  "type": "auth_ok",
  "session_id": "uuid-v4"
}
```

Or on failure:

```json
{
  "type": "auth_error",
  "reason": "invalid_token | instance_not_registered | subscription_inactive"
}
```

On `auth_error`, tunnel client logs the error and does not reconnect until next runtime restart. The BAS runtime continues operating normally.

### Request Proxying Protocol

The relay forwards HTTP requests to the runtime over the tunnel WebSocket using a simple framing protocol:

**Relay → Runtime (request frame):**
```json
{
  "type": "request",
  "request_id": "uuid-v4",
  "method": "GET | POST | PUT | DELETE | PATCH",
  "path": "/api/v1/points",
  "headers": { "Authorization": "Bearer ...", "Content-Type": "application/json" },
  "body": "base64-encoded body or empty string"
}
```

**Runtime → Relay (response frame):**
```json
{
  "type": "response",
  "request_id": "uuid-v4",
  "status": 200,
  "headers": { "Content-Type": "application/json" },
  "body": "base64-encoded response body"
}
```

`request_id` is used to match responses to requests, allowing concurrent in-flight requests over a single WebSocket connection.

### WebSocket Heartbeat

- Runtime sends a ping frame every **30 seconds**
- Relay must respond with pong within **10 seconds**
- If pong not received, runtime closes and reconnects
- Relay marks instance offline if no ping received within **60 seconds**

### Reconnection Strategy

On disconnect (any reason except `auth_error`):

```
attempt 1:  wait 2s
attempt 2:  wait 4s
attempt 3:  wait 8s
attempt 4:  wait 16s
attempt 5+: wait 30s (cap)
```

Jitter of ±20% applied to each wait to prevent thundering herd on relay restart.

Maximum reconnect attempts: unlimited. Keep trying indefinitely.

Log each reconnect attempt at INFO level. Log successful reconnect at INFO level.

### Tunnel Client Interface (Go)

```go
type TunnelClient struct {
    InstanceID  string
    LicenseToken string
    RelayURL    string        // wss://tunnel.stratum.io/connect
    LocalAddr   string        // http://localhost:4000 (local runtime HTTP)
    OnStatus    func(TunnelStatus)
}

type TunnelStatus struct {
    Connected   bool
    SessionID   string
    ConnectedAt time.Time
    LastPingAt  time.Time
}

func NewTunnelClient(cfg TunnelConfig) *TunnelClient
func (t *TunnelClient) Start(ctx context.Context) error  // blocking, reconnects automatically
func (t *TunnelClient) Stop()
func (t *TunnelClient) Status() TunnelStatus
```

---

## Relay Server (Cloud Side)

### Endpoints

**Runtime connection endpoint:**
`GET wss://tunnel.stratum.io/connect`
- Upgraded to WebSocket
- Authenticated via handshake frame (see above)
- Long-lived connection held open

**Console proxy endpoint:**
`ALL https://tunnel.stratum.io/proxy/{instance_id}/{path...}`
- Auth: integrator session cookie or Bearer token
- Relay looks up instance_id in registry
- If online: forwards request through tunnel, returns response
- If offline: returns `503 Instance Offline`

**Instance status endpoint:**
`GET https://tunnel.stratum.io/status/{instance_id}`
- Auth: integrator session
- Returns:
```json
{
  "instance_id": "uuid-v4",
  "online": true,
  "session_id": "uuid-v4",
  "connected_at": "ISO-8601",
  "last_ping_at": "ISO-8601",
  "platform_version": "semver"
}
```

**Admin status endpoint:**
`GET https://tunnel.stratum.io/admin/connections`
- Auth: platform super-admin
- Returns summary of all active tunnel connections
- Used for operational monitoring

### Instance Registry (In-Memory + Redis)

The relay maintains an in-memory registry of active tunnel connections:

```
registry: map[instance_id] → TunnelSession{
    session_id:       uuid
    websocket_conn:   *websocket.Conn
    integrator_id:    uuid
    connected_at:     time.Time
    last_ping_at:     time.Time
    platform_version: string
}
```

Redis is used for:
- Cross-relay-instance registry (if running multiple relay nodes)
- Persistent last-seen timestamps (survives relay restart)
- Online/offline pub-sub for console real-time status updates

Redis keys:
```
tunnel:instance:{instance_id}:status    → "online" | "offline"
tunnel:instance:{instance_id}:last_seen → ISO-8601 timestamp
tunnel:instance:{instance_id}:version   → semver string
tunnel:instance:{instance_id}:relay     → relay node ID (for multi-node routing)
```

TTL on status key: 90 seconds (refreshed by heartbeat). Expiry = instance went offline.

### Request Routing (Multi-Node)

When running multiple relay nodes behind a load balancer:

- Runtime connects to any relay node
- That node owns the WebSocket connection and records its node ID in Redis
- Incoming proxy request hits any node via load balancer
- Node checks Redis: which relay node owns this instance?
- If this node: handle directly
- If another node: forward internally to owning node via internal HTTP

Internal relay-to-relay forwarding:
`POST http://relay-node-{id}.internal/internal/proxy/{instance_id}`

This keeps the external API simple while supporting horizontal scaling.

### Connection Validation

On each incoming proxy request, relay validates:
1. Integrator session is valid
2. Integrator owns (or has access to) the requested instance_id
3. Instance is currently online in registry

Ownership check calls the main platform API:
`GET https://api.stratum.io/internal/instances/{instance_id}/owner`

Response cached for 60 seconds to avoid hammering the API on every request.

### Concurrency

- Each tunnel WebSocket connection handled in its own goroutine
- Pending requests tracked in a map: `request_id → response_channel`
- Timeout per proxied request: **30 seconds** (configurable)
- Max concurrent in-flight requests per tunnel: **50**
- If max exceeded, relay returns `429 Too Many Requests` to browser

---

## Console UI Integration

### Instance Status Indicator

Each instance in the console dashboard shows a status indicator:

| State | Indicator | Detail |
|-------|-----------|--------|
| Online | Green dot | "Connected · v1.2.3" |
| Reconnecting | Yellow dot | "Reconnecting... (last seen 2 min ago)" |
| Offline | Grey dot | "Offline · last seen June 12, 2026 3:42 PM" |
| Never connected | Grey dot | "Never connected" |

Status is polled from `GET /status/{instance_id}` every **30 seconds** while the console is open. WebSocket push from relay is a post-MVP enhancement.

### Remote Access

When integrator clicks "Access Remotely" on an online instance:

1. Console opens a new browser tab
2. Tab loads `https://console.stratum.io/remote/{instance_id}`
3. All requests from this tab are proxied through `tunnel.stratum.io/proxy/{instance_id}/`
4. The tab renders the runtime's own local web UI, served through the tunnel
5. Integrator sees and interacts with the instance UI exactly as if they were on the local network

The remote access tab shows a persistent banner:
`🔒 Remote session · Instance {nickname} · via Stratum Tunnel`

### Offline Handling

If instance goes offline during an active remote session:
- Banner updates: `⚠️ Connection lost · Attempting to reconnect...`
- Requests queue briefly (up to 10 seconds)
- If reconnected: session resumes transparently
- If not reconnected after 10 seconds: show "Instance offline" overlay with retry button

---

## Security Model

### Authentication Layers

| Layer | Mechanism |
|-------|-----------|
| Runtime → Relay | Signed JWT from permanent license token |
| Browser → Relay | Integrator session token (same auth as console) |
| Relay → Platform API | Internal service-to-service key |
| Relay nodes (internal) | mTLS between relay nodes |

### Access Control

- Integrators can only proxy to instances they own in the platform database
- Ownership check happens on every proxy request (cached 60s)
- Super-admins can access any instance for support purposes (logged)
- All proxy access is logged: `{ integrator_id, instance_id, timestamp, method, path, response_status }`

### TLS

- All external connections use TLS 1.3 minimum
- `tunnel.stratum.io` certificate managed via Let's Encrypt / cert-manager
- WebSocket connection: `wss://` (TLS-wrapped WebSocket)
- Internal relay-to-relay: mTLS with internally-issued certificates

### Payload Encryption (Post-MVP)

For highest security deployments, add end-to-end encryption of the proxied payload:
- Runtime and browser negotiate a session key via ECDH at tunnel establishment
- Relay cannot read application payload, only routes frames
- Not required for MVP — TLS transport encryption is sufficient initially

### Rate Limiting

- Max tunnel connections per integrator account: **100** (covers large portfolios)
- Max proxy requests per instance per minute: **300**
- Max proxy request body size: **10MB**
- Rate limit headers returned on all proxy responses

---

## Operational Considerations

### Health Checks

Relay exposes:
- `GET /health` → `200 OK` with `{ status: "ok", connections: N }`
- `GET /metrics` → Prometheus metrics endpoint

Key metrics:
- `tunnel_active_connections` — gauge of current live tunnels
- `tunnel_auth_failures_total` — counter
- `tunnel_proxy_requests_total` — counter by status code
- `tunnel_proxy_latency_seconds` — histogram
- `tunnel_reconnects_total` — counter

### Deployment

- Run relay as a stateless Go binary in Docker
- Deploy behind a TLS-terminating load balancer (AWS ALB / Cloudflare)
- Minimum 2 instances for HA, scale horizontally as connection count grows
- Redis (ElastiCache or equivalent) for shared state
- Health check on `/health` for load balancer

### Capacity Planning

Each active tunnel connection is a persistent WebSocket — lightweight but non-zero:
- ~50KB memory per idle tunnel connection
- 1,000 active instances ≈ 50MB RAM (trivial)
- 10,000 active instances ≈ 500MB RAM (still manageable on a single node)
- Horizontal scaling via multi-node routing handles growth beyond that

### Logging

All tunnel events logged as structured JSON:

```json
{
  "time": "ISO-8601",
  "level": "info",
  "event": "tunnel_connected | tunnel_disconnected | tunnel_auth_failed | proxy_request",
  "instance_id": "uuid",
  "integrator_id": "uuid",
  "session_id": "uuid",
  "relay_node": "node-id",
  "detail": "optional string"
}
```

Retain logs 90 days. Index by instance_id and integrator_id for support queries.

---

## Failure Modes & Handling

| Failure | Runtime Behavior | Console Behavior |
|---------|-----------------|-----------------|
| Relay unreachable | Reconnect with backoff, BAS continues normally | Instance shows offline |
| Auth rejected | Log error, stop reconnecting, BAS continues | Instance shows offline with auth error hint |
| Relay node crash | Runtime reconnects to another node via load balancer | Brief offline, auto-recovers |
| Redis unavailable | Relay serves existing in-memory connections, no new cross-node routing | Degraded but functional |
| Proxy request timeout | Relay returns 504 to browser | Browser shows error, integrator retries |
| Internet outage at site | Tunnel drops, local BAS unaffected | Instance shows offline |

---

## IT One-Pager (For Integrators to Share)

> **Stratum Remote Access — How It Works**
>
> Stratum uses an outbound-only connection model. The onsite controller software opens a single outbound HTTPS connection (port 443) to tunnel.stratum.io on startup, the same way a browser opens a connection to a website.
>
> **What we need from your network:**
> - Outbound TCP port 443 to tunnel.stratum.io (already open on virtually all networks)
>
> **What we do NOT need:**
> - No inbound firewall rules
> - No port forwarding
> - No VPN
> - No static IP address
>
> **Security:**
> - All traffic is TLS 1.3 encrypted
> - Access requires authenticated integrator credentials
> - Connection logs are available on request

---

## Out of Scope (Post-MVP)

- End-to-end payload encryption (E2EE) beyond TLS
- WebSocket push for real-time console status updates (polling is sufficient for MVP)
- Per-instance bandwidth quotas
- Tunnel access audit export (CSV/PDF for compliance)
- Building owner direct tunnel access (integrator-mediated access only for MVP)
- P2P tunnel fallback (WebRTC direct connect when both peers on same network)
