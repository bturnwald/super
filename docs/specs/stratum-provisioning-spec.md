# Stratum — Instance Provisioning Flow Spec

## Overview

Provisioning is the process by which a newly installed Stratum runtime registers itself with the Stratum cloud, receives a permanent signed license token, and enters licensed operating mode. It happens exactly once per instance, on first boot. All subsequent boots validate the license locally with no network requirement.

Provisioning is the first experience a new integrator has with the platform. It must be fast, clear, and handle errors gracefully.

---

## Core Principles

- **Provisioning happens once** — after a valid license token is saved, it is never re-provisioned
- **BAS engine does not start until licensed** — the runtime operates in a locked provisioning mode on first boot
- **Tunnel does not connect until licensed** — no cloud connection attempted before a valid token exists
- **Permanent token, no renewal** — the signed JWT has no expiry; once issued it is valid forever
- **Subscription is checked at provision time only** — not on subsequent boots
- **Local validation only after provisioning** — all subsequent startups validate the JWT signature locally, no network call

---

## Runtime Startup State Machine

Every boot follows this decision tree:

```
Runtime process starts
  │
  ├─► Load config/instance.json
  │     ├─► Not found → generate instance_id (UUID v4), save file, continue
  │     └─► Found → load instance_id
  │
  ├─► Load config/license.jwt
  │     ├─► Not found → enter PROVISIONING MODE (see below)
  │     └─► Found → validate JWT
  │             ├─► Invalid signature → enter PROVISIONING MODE (corrupted/tampered)
  │             ├─► instance_id mismatch → enter PROVISIONING MODE (wrong token)
  │             └─► Valid → enter LICENSED MODE (see below)
  │
  └─► [branch to mode below]

PROVISIONING MODE
  └─► Start minimal HTTP server on localhost:4000
  └─► Serve activation wizard UI
  └─► Open browser to http://localhost:4000/activate
  └─► Wait for provisioning to complete
  └─► On success → save license.jwt → restart into LICENSED MODE

LICENSED MODE
  └─► Start BAS engine (wire sheet execution, BACnet, schedules, alarms)
  └─► Start local HTTP server on localhost:4000 (full runtime UI)
  └─► Start tunnel client goroutine (non-blocking, BAS unaffected by tunnel status)
  └─► Runtime is fully operational
```

---

## Instance ID Generation

- Generated as **UUID v4** on first boot if `config/instance.json` does not exist
- Stored immediately to `config/instance.json`:

```json
{
  "instance_id": "550e8400-e29b-41d4-a716-446655440000",
  "generated_at": "2026-06-12T10:00:00Z"
}
```

- Never regenerated after first creation
- **Do not use hardware fingerprinting** — integrators clone VMs and hardware-bound IDs cause support problems
- If `instance.json` is deleted accidentally, a new UUID is generated on next boot and re-provisioning is required

---

## Activation Wizard (Browser UI)

Served by the runtime's minimal local HTTP server at `http://localhost:4000/activate`. A simple, clean single-page UI — not the full runtime UI.

### Step 1 — Welcome

```
┌─────────────────────────────────────────────┐
│                                             │
│           [Stratum Logo]                    │
│                                             │
│      Activate This Instance                 │
│                                             │
│  Instance ID: 550e8400-e29b-41d4-a716...    │
│                                             │
│  To activate, log in with your Stratum      │
│  account or enter a provisioning code.      │
│                                             │
│  [Log in with credentials]                  │
│  [Enter provisioning code]                  │
│                                             │
└─────────────────────────────────────────────┘
```

Display the truncated instance ID — integrators may need to reference it.

### Step 2A — Credential Login

```
┌─────────────────────────────────────────────┐
│                                             │
│  Log in to your Stratum account             │
│                                             │
│  Email:    [________________________]       │
│  Password: [________________________]       │
│                                             │
│  [Log In]          [Use a code instead]     │
│                                             │
│  (error message displayed here if any)      │
│                                             │
└─────────────────────────────────────────────┘
```

On submit:
- Runtime calls `POST /activate/login` (local endpoint)
- Runtime forwards to cloud: `POST https://api.stratum.io/v1/auth/login`
- On success: short-lived session token stored in runtime memory (never written to disk)
- On failure: display error inline, allow retry

### Step 2B — Provisioning Code (OTP)

```
┌─────────────────────────────────────────────┐
│                                             │
│  Enter Provisioning Code                    │
│                                             │
│  Generate a code in your Stratum console    │
│  at console.stratum.io                      │
│                                             │
│  Code: [________________________]           │
│                                             │
│  [Activate]       [Log in instead]          │
│                                             │
│  (error message displayed here if any)      │
│                                             │
└─────────────────────────────────────────────┘
```

On submit:
- Runtime calls `POST /activate/otp` (local endpoint)
- Runtime forwards to cloud with instance_id + code
- On success: license token returned directly (no separate session needed)
- Skip to Step 4 (naming) if OTP path used

### Step 3 — Instance Naming

```
┌─────────────────────────────────────────────┐
│                                             │
│  Name This Instance                         │
│                                             │
│  Give this instance a name so you can       │
│  identify it in your console.               │
│                                             │
│  Name:    [Acme Office Building - HVAC ]    │
│  Address: [123 Main St, Columbus OH   ]     │
│           (optional)                        │
│                                             │
│  [Continue]                                 │
│                                             │
└─────────────────────────────────────────────┘
```

- Name is required, max 100 characters
- Address is optional, stored in cloud console for reference
- Stored locally in `config/instance.json` and registered in cloud

### Step 4 — Provisioning (Automated)

Show a progress screen while the runtime completes provisioning:

```
┌─────────────────────────────────────────────┐
│                                             │
│  Activating...                              │
│                                             │
│  ✓ Contacting Stratum servers               │
│  ✓ Verifying subscription                   │
│  ◌ Registering instance                     │
│  ◌ Generating license                       │
│                                             │
└─────────────────────────────────────────────┘
```

Each step updates in real time. Runtime polls a local status endpoint to drive UI updates.

### Step 5 — Success

```
┌─────────────────────────────────────────────┐
│                                             │
│  ✓ Instance Activated                       │
│                                             │
│  Acme Office Building - HVAC                │
│  Instance ID: 550e8400...                   │
│                                             │
│  Your instance is now licensed and          │
│  connected to Stratum Cloud.                │
│                                             │
│  [Open Stratum]                             │
│                                             │
└─────────────────────────────────────────────┘
```

Clicking "Open Stratum" navigates to `http://localhost:4000` (full runtime UI).
Runtime has already restarted into licensed mode by this point.

---

## Local Provisioning API (Runtime HTTP Server)

These endpoints are served by the runtime during provisioning mode only. They are not available in licensed mode.

**POST /activate/login**
```
Request:  { email: string, password: string }
Response: { ok: true } | { ok: false, error: string }
```
Forwards credentials to cloud auth endpoint. Stores session token in memory on success.

**POST /activate/otp**
```
Request:  { code: string }
Response: { ok: true } | { ok: false, error: string }
```
Forwards OTP + instance_id to cloud. On success, triggers provisioning completion directly.

**POST /activate/provision**
```
Request:  { nickname: string, address?: string }
Response: { ok: true } | { ok: false, error: string }
```
Called after successful login (Step 2A path). Uses stored session token to call cloud provisioning endpoint.

**GET /activate/status**
```
Response: {
  step: "idle | logging_in | provisioning | complete | error",
  detail: string
}
```
Polled by the wizard UI (every 500ms) to drive real-time progress updates.

---

## Cloud API Endpoints (Called by Runtime)

### Login (credential path)

**POST https://api.stratum.io/v1/auth/login**

Request:
```json
{
  "email": "integrator@example.com",
  "password": "••••••••",
  "scope": "provisioning"
}
```

Response (success):
```json
{
  "session_token": "short-lived-token",
  "expires_at": "ISO-8601 (15 minutes from now)",
  "integrator_id": "uuid-v4"
}
```

Response (error):
```json
{
  "error": "invalid_credentials | account_not_found | account_suspended",
  "message": "Human readable message"
}
```

The `scope: "provisioning"` field limits this token — it can only be used for instance provisioning, not full API access.

### Provision (credential path)

**POST https://api.stratum.io/v1/instances/provision**

Request:
```json
{
  "instance_id": "uuid-v4",
  "session_token": "from login step",
  "nickname": "Acme Office Building - HVAC",
  "address": "123 Main St, Columbus OH",
  "platform_version": "1.0.0"
}
```

Response (success):
```json
{
  "license_token": "signed JWT (permanent)",
  "instance_id": "uuid-v4",
  "integrator_id": "uuid-v4",
  "provisioned_at": "ISO-8601"
}
```

Response (error):
```json
{
  "error": "subscription_inactive | instance_already_registered | session_expired | session_invalid",
  "message": "Human readable message"
}
```

### Provision (OTP path)

**POST https://api.stratum.io/v1/instances/provision/otp**

Request:
```json
{
  "instance_id": "uuid-v4",
  "otp_code": "ABC123",
  "nickname": "Acme Office Building - HVAC",
  "address": "123 Main St, Columbus OH",
  "platform_version": "1.0.0"
}
```

Response (success): same as credential path
Response (error):
```json
{
  "error": "otp_invalid | otp_expired | otp_already_used | subscription_inactive | instance_already_registered",
  "message": "Human readable message"
}
```

### Server-Side Provisioning Logic

On receiving a valid provision request the server must:

```
1. Validate session token OR OTP code
2. Identify integrator from token/OTP
3. Check integrator subscription is active
4. Check instance_id not already registered to any integrator
5. Insert instance record into database:
     { instance_id, integrator_id, nickname, address, platform_version, provisioned_at, status: active }
6. Sign JWT:
     Header: { alg: RS256, typ: JWT }
     Payload: { integrator_id, instance_id, provisioned_at, platform_version }
     Sign with platform private key
7. If OTP path: mark OTP as used
8. Return signed JWT to runtime
```

---

## License Token (JWT)

### Structure

```
Header:
{
  "alg": "RS256",
  "typ": "JWT"
}

Payload:
{
  "integrator_id": "uuid-v4",
  "instance_id":   "uuid-v4",
  "provisioned_at": "ISO-8601",
  "platform_version": "1.0.0"
}
```

No `exp` (expiry) field. The token is permanently valid.

### Signing

- Signed with RS256 using a 2048-bit RSA private key held server-side only
- Corresponding public key embedded in the runtime binary at build time
- Public key rotation: if ever needed, new installer builds carry new public key; existing instances unaffected (old key still valid)

### Local Validation (Every Boot)

```go
func ValidateLicense(tokenPath, instancePath string, publicKey *rsa.PublicKey) error {
    // 1. Read license.jwt from disk
    // 2. Parse and verify JWT signature against embedded public key
    // 3. Read instance_id from instance.json
    // 4. Verify token.instance_id == local instance_id
    // 5. Return nil (valid) or error (invalid)
}
```

Validation is synchronous, local, and requires no network. Runs in milliseconds.

### Storage

```
config/
  instance.json    ← instance_id + generated_at
  license.jwt      ← permanent signed license token
```

Both files stored in the runtime's config directory. The runtime must check file permissions on startup — warn if these files are world-readable.

---

## Error Handling Reference

### Wizard Error States

| Error | Display Message | Recovery Action |
|-------|----------------|-----------------|
| No internet | "Cannot reach Stratum servers. Check your network connection." | Retry button |
| Invalid credentials | "Invalid email or password. Please try again." | Allow retry |
| Invalid OTP | "That code is invalid or has expired." | Link to generate new code |
| OTP already used | "This code has already been used. Generate a new one." | Link to console |
| Subscription inactive | "Your subscription is inactive. Renew at console.stratum.io" | Link to console |
| Instance already registered | "This instance is already registered to an account. Contact support if this is an error." | Support link |
| Server error (5xx) | "Something went wrong on our end. Please try again in a moment." | Retry button |
| Timeout | "The request timed out. Check your connection and try again." | Retry button |

### Runtime Error States (Subsequent Boots)

| Error | Behavior |
|-------|----------|
| license.jwt missing | Enter provisioning mode |
| license.jwt corrupted/invalid signature | Enter provisioning mode, log warning |
| instance_id mismatch | Enter provisioning mode, log warning |
| instance.json missing | Regenerate instance_id, enter provisioning mode |

---

## OTP (Provisioning Code) — Cloud Console Side

### Generation

- Integrator clicks **Generate Provisioning Code** in console
- Server generates a random 8-character alphanumeric code (e.g. `X7K2-M9PQ`)
- Stored as bcrypt hash in database with:
  - `integrator_id`
  - `created_at`
  - `expires_at` (15 minutes)
  - `used`: false
- Displayed once in console UI — integrator copies and uses it on the VM

### Validation

On OTP provision request:
1. Look up code hash in database
2. Verify not expired
3. Verify not already used
4. Mark as used immediately (before responding) — prevents race condition double-use
5. Identify associated integrator
6. Proceed with subscription check and provisioning

### Display in Console

```
┌──────────────────────────────────────────────────┐
│                                                  │
│  Provisioning Code                               │
│                                                  │
│  Use this code to activate a new instance        │
│  without entering your password on the device.   │
│                                                  │
│  ┌──────────────┐                               │
│  │  X7K2-M9PQ  │  [Copy]                        │
│  └──────────────┘                               │
│                                                  │
│  ⚠ This code expires in 15:00 and can only      │
│    be used once.                                 │
│                                                  │
│  [Generate New Code]                             │
│                                                  │
└──────────────────────────────────────────────────┘
```

Countdown timer shown in console. Code display dismissed after use or expiry.

---

## Post-Provisioning Runtime Behavior

Once licensed mode starts for the first time:

1. **BAS engine initializes** — empty wire sheet, no devices discovered yet
2. **Local UI available** at `http://localhost:4000`
3. **Tunnel connects** to `wss://tunnel.stratum.io/connect` using license token
4. **Console shows instance online** within ~30 seconds of tunnel connecting
5. **Instance nickname** appears in console dashboard

The integrator can immediately begin:
- Discovering BACnet devices on the local network
- Building wire sheet logic
- Configuring schedules and alarms

---

## Windows Service Behavior

### Installation

The installer registers the runtime as a Windows service:
- **Service name:** `StratumRuntime`
- **Display name:** `Stratum Building Automation Runtime`
- **Startup type:** Automatic (starts on boot)
- **Recovery:** Restart on failure (all three failure actions)

### First Run

On first service start after installation:
- Service starts runtime process
- Runtime detects no license → provisioning mode
- Runtime opens default browser to `http://localhost:4000/activate`
- If no default browser available: log URL to Windows Event Log and runtime log file

### Browser Auto-Open

Use `exec.Command("cmd", "/c", "start", "http://localhost:4000/activate")` on Windows.

If browser open fails (headless server environment): log the URL clearly:

```
=======================================================
  STRATUM ACTIVATION REQUIRED
  Open this URL in a browser to activate this instance:
  http://localhost:4000/activate
=======================================================
```

### Log File Location

```
C:\ProgramData\Stratum\logs\runtime.log
```

Provisioning events logged at INFO level:
```
2026-06-12T10:00:00Z INFO  First boot detected. Entering provisioning mode.
2026-06-12T10:00:00Z INFO  Instance ID generated: 550e8400-e29b-41d4-a716-446655440000
2026-06-12T10:00:00Z INFO  Activation wizard available at http://localhost:4000/activate
2026-06-12T10:02:34Z INFO  Provisioning started via credential login
2026-06-12T10:02:36Z INFO  Provisioning successful. License token saved.
2026-06-12T10:02:36Z INFO  Entering licensed mode.
2026-06-12T10:02:37Z INFO  BAS engine started.
2026-06-12T10:02:38Z INFO  Tunnel connected. Session: a1b2c3d4
```

---

## Config Directory Structure

```
C:\ProgramData\Stratum\
  config/
    instance.json       ← instance_id, generated_at
    license.jwt         ← permanent signed license token (written at provisioning)
    runtime.yaml        ← runtime configuration (BACnet settings, ports, etc.)
  logs/
    runtime.log         ← rolling log file
  data/
    wiresheet.db        ← wire sheet programs (SQLite)
    history.db          ← local point history (SQLite)
```

---

## Security Considerations

- **Session token (provisioning scope)** is held in runtime memory only — never written to disk
- **OTP codes** stored as bcrypt hashes — plaintext never persisted server-side
- **License JWT** contains no secrets — it is a signed proof of provisioning, safe to store on disk
- **Config directory permissions** should be set to `SYSTEM` and `Administrators` only during installation
- **Provisioning HTTP server** binds to `127.0.0.1` only — not accessible from the network
- **Credential login** uses HTTPS to cloud API — never transmitted in plaintext

---

## Out of Scope (Post-MVP)

- Re-provisioning / license replacement flow (for lost or corrupted license files)
- Silent/unattended provisioning (CLI flag for automated deployments)
- Multi-instance on a single VM (one instance per VM for MVP)
- Provisioning via QR code
- Offline provisioning (air-gapped sites — separate spec needed)
- Auto-discovery of Stratum instances on local network from console
