# BAS Platform — Licensing, Distribution & Instance Management Spec

## Overview

This document specifies the licensing model, installer distribution, instance provisioning, and instance transfer features for the BAS platform. The target user is a systems integrator who deploys the platform on Windows VMs at client sites.

---

## Core Licensing Model

### Philosophy

- The **subscription gates provisioning**, not runtime.
- A **license token is permanent** — once issued, it is valid forever with no expiry or phone-home requirement.
- A **lapsed subscription** prevents new instance provisioning but never affects running instances.
- Existing instances must always continue to operate regardless of subscription status.

### License Token Structure

Each token is a **signed JWT** using RS256 (RSA private key held by the platform server, public key embedded in the installer).

**Payload:**
```json
{
  "integrator_id": "uuid-v4",
  "instance_id": "uuid-v4",
  "provisioned_at": "ISO-8601 timestamp",
  "platform_version": "semver string"
}
```

No `expires_at` field. The token is valid as long as the cryptographic signature verifies against the embedded public key.

### Instance ID Generation

- Generated as a **random UUID v4** on first startup of a new instance.
- Stored in local instance config file (e.g., `config/instance.json`).
- Registered to the integrator's account in the platform cloud database at provisioning time.
- **Do not use hardware fingerprinting** — integrators clone VMs and this causes support problems.

### Token Validation (Local, On Startup)

1. Load license file from `config/license.jwt`.
2. Verify JWT signature against embedded public key.
3. Verify `instance_id` in token matches local `config/instance.json`.
4. If valid → instance starts normally.
5. If invalid or missing → instance starts in **unlicensed mode** (display activation prompt, core runtime disabled).

No network call is required after initial provisioning.

---

## Installer Distribution

### Installer Hosting

- The management console hosts the latest installer binary.
- Only authenticated integrators with an active subscription can download.
- URL pattern: `GET /api/v1/downloads/installer/latest` (returns signed S3/CDN URL)
- Installer is versioned and the console always serves the latest stable release.

### Installer Contents

- Platform runtime binary (Go executable)
- Embedded public key for license validation
- Default config templates
- Windows service registration script
- First-run activation wizard

### Windows VM Install Flow

1. Integrator logs into management console.
2. Navigates to **Downloads** section.
3. Downloads latest installer `.exe` or `.zip`.
4. Runs installer on target Windows VM.
5. Platform installs as a **Windows service** (auto-start on boot).
6. On first start, a browser window opens to the local instance UI (default: `http://localhost:4000`).
7. Activation wizard is displayed.

---

## Instance Provisioning Flow

### Prerequisites

- Integrator must have an **active subscription** in the management console.
- Instance must have been installed and started (generates local instance ID on first run).

### Step-by-Step Flow

```
1. Installer runs → generates instance_id (UUID v4) → stores in config/instance.json
2. Instance starts → detects no license file → displays Activation Wizard
3. Activation Wizard prompts: "Log in to your account to activate"
4. Integrator enters management console credentials (username + password)
   OR pastes a one-time provisioning code generated from the console
5. Platform runtime calls: POST /api/v1/instances/provision
   Body: { instance_id, integrator credentials or OTP }
6. Server checks:
   a. Valid integrator credentials / OTP
   b. Active subscription
   c. instance_id not already registered to another integrator
7. Server registers instance in database (instance_id → integrator_id, provisioned_at, metadata)
8. Server signs JWT and returns license token
9. Instance saves token to config/license.jwt
10. Instance restarts (or re-validates) and starts in licensed mode
```

### Provisioning API

**Endpoint:** `POST /api/v1/instances/provision`

**Request:**
```json
{
  "instance_id": "uuid-v4",
  "auth": {
    "type": "credentials | otp",
    "username": "string (if credentials)",
    "password": "string (if credentials)",
    "code": "string (if otp)"
  },
  "platform_version": "semver"
}
```

**Response (success):**
```json
{
  "license_token": "signed JWT string",
  "integrator_id": "uuid-v4",
  "instance_id": "uuid-v4"
}
```

**Response (error):**
```json
{
  "error": "subscription_inactive | instance_already_registered | invalid_auth",
  "message": "human-readable description"
}
```

---

## Management Console — Integrator Portal

### Authentication

- Email + password login with session tokens.
- Password reset via email.
- Optional: TOTP 2FA (post-MVP).

### Dashboard

Displays:
- Subscription status and renewal date
- List of all provisioned instances with:
  - Instance ID (truncated display)
  - Nickname / site name (editable by integrator)
  - Date provisioned
  - Platform version at provisioning
  - Status: `active | transferred | revoked`
- Button: **Download Latest Installer**
- Button: **Generate Provisioning Code** (one-time use OTP for activating a new instance without entering credentials on the VM)

### Provisioning Code (OTP) Flow

For cases where the integrator doesn't want to type credentials on the VM:

1. Integrator clicks **Generate Provisioning Code** in console.
2. Server generates a short-lived (15 minute) single-use code tied to their account.
3. Integrator enters code in the Activation Wizard on the VM instead of credentials.
4. Server validates code, marks it used, proceeds with provisioning.

---

## Instance Transfer

### Use Case

An integrator loses a contract, retires, or a building changes hands. A new integrator needs to take over management of existing instances in their console. The running instance itself is unaffected — it continues to operate on its permanent license.

### Transfer Rules

- **If original integrator has an active subscription:** Transfer requires explicit approval from the original integrator OR an admin override.
- **If original integrator has a lapsed subscription:** New integrator can claim the instance without approval after a grace period (suggested: 90 days of lapsed subscription).
- **Admin override:** Platform super-admins can force transfer at any time.
- The license token on the instance is **never modified** — only console ownership changes.

### Claim Flow (New Integrator)

```
1. New integrator logs into management console
2. Navigates to: Instances → Claim Existing Instance
3. Enters the Instance ID (found in the running instance's Settings → About page)
4. Server looks up the instance:
   a. Not found → error: "Instance not registered"
   b. Found, owned by active subscriber → initiate transfer request (see below)
   c. Found, owner has lapsed subscription (past grace period) → allow immediate claim
   d. Found, already owned by this integrator → error: "Already in your account"
5. On allowed claim: ownership transfers in database, instance appears in new integrator's console
```

### Transfer Request Flow (When Original Owner is Active)

```
1. New integrator submits claim → server creates a pending TransferRequest record
2. Original integrator receives email notification:
   "Integrator [name/email] is requesting to take over instance [nickname/id]. 
    Approve or Deny in your console."
3. Original integrator logs into console → sees pending transfer under Instances
4a. Original approves → ownership transfers immediately
4b. Original denies → TransferRequest closed, new integrator notified
4c. No response in 30 days → auto-approve (configurable by platform admin)
```

### Transfer API

**Initiate Claim:**
`POST /api/v1/instances/{instance_id}/transfer/claim`
- Auth: new integrator session
- Response: `{ status: "approved | pending | denied", transfer_request_id? }`

**Approve/Deny (original integrator):**
`POST /api/v1/instances/{instance_id}/transfer/{transfer_request_id}/respond`
- Body: `{ action: "approve | deny" }`

**Admin Force Transfer:**
`POST /api/admin/instances/{instance_id}/transfer/force`
- Body: `{ new_integrator_id: "uuid" }`
- Auth: platform super-admin only

### Instance Registry (Database)

Each registered instance record:

```
instances
  id                  uuid (instance_id)
  integrator_id       uuid (FK → integrators)
  provisioned_at      timestamp
  platform_version    string
  nickname            string (nullable, set by integrator in console)
  status              enum: active | transferred | revoked
  last_heartbeat      timestamp (nullable — optional opt-in telemetry)
  created_at          timestamp
  updated_at          timestamp

transfer_requests
  id                  uuid
  instance_id         uuid (FK → instances)
  requesting_integrator_id   uuid (FK → integrators)
  status              enum: pending | approved | denied | auto_approved
  requested_at        timestamp
  resolved_at         timestamp (nullable)
```

---

## Optional Heartbeat (Telemetry)

Not required for licensing. Opt-in feature for integrators who want console health visibility.

- Instance sends a lightweight ping once per day: `{ instance_id, platform_version, uptime_hours }`
- Console shows **Last Seen** timestamp per instance.
- No personally identifiable building data is transmitted.
- Heartbeat failure does not affect licensing or instance operation.

---

## Subscription States & Behavior Matrix

| Subscription State | Provision New Instances | Existing Instances Run | Download Installer | Console Access |
|--------------------|------------------------|----------------------|-------------------|----------------|
| Active             | ✅ Yes                  | ✅ Yes               | ✅ Yes             | ✅ Yes          |
| Lapsed (0–90 days) | ❌ No                   | ✅ Yes               | ❌ No              | ✅ Read-only    |
| Lapsed (90+ days)  | ❌ No                   | ✅ Yes               | ❌ No              | ❌ No           |
| Never subscribed   | ❌ No                   | N/A                  | ❌ No              | ❌ No           |

---

## Security Considerations

- **Private key** for JWT signing is stored server-side only, never distributed.
- **Public key** is embedded in the installer binary at build time.
- **Provisioning codes (OTP)** are single-use, 15-minute TTL, stored as bcrypt hash server-side.
- **Instance IDs** are random UUIDs — no sensitive information encoded.
- **License tokens** contain no secrets — they are read-only proofs of provisioning.
- **Transfer requests** are scoped to authenticated sessions — no unauthenticated claiming.
- **Admin endpoints** require a separate super-admin role, not elevated integrator permissions.

---

## Out of Scope (Post-MVP)

- Multi-user / team accounts per integrator (single login per subscription for MVP)
- Role-based access control within an integrator account
- Marketplace component licensing (future — separate spec)
- Automated billing integration (Stripe) — integrate after manual subscription validation works
- Sub-licensing (integrators reselling access to their clients)
