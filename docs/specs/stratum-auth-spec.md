# Stratum — Authentication & Account Model Spec

## Overview

Stratum has two kinds of account, and this document explains which is
authoritative for what, why both exist, and what stops the second one from
becoming the security problem it is on every other BAS platform.

- **Stratum cloud accounts** are the primary identity. Integrator staff sign in
  with them, the cloud decides per instance who gets access and with what role,
  and revocation is central.
- **Local accounts** live on one supervisor, are authenticated there with no
  cloud round trip, and keep working when the WAN does not.

The short version: cloud-primary, local as a governed second tier.

---

## Why both

### Why not cloud-only

The licensing model is already built on the premise that a supervisor runs
forever without phoning home — the license JWT is perpetual and validated
offline against an embedded public key precisely so a building keeps running
when we are unreachable. Cloud-only authentication contradicts that: the
station runs, and nobody can get into it.

That matters most in the case it fails: on a building controller, the WAN
outage and the reason someone needs to reach the supervisor are frequently the
same event.

Beyond outages:

- **The building's staff are not our customers.** A facility manager or
  night-shift operator should not need a Stratum account, with email
  verification, to look at a graphic. Requiring it would put us in the business
  of managing our integrators' end-customers' identities.
- **Commissioning happens before the network exists.** New construction has no
  WAN for months. Activation is a one-time cloud dependency we accept; day-2
  work must not have one.
- **Air-gapped sites.** Government, healthcare, and some industrial sites will
  disqualify a product whose only authentication path is a vendor cloud.
- **Service accounts.** Third-party dashboards and scripts should hold a scoped
  local credential, not a human's cloud password.

Every on-prem appliance that shipped cloud-only authentication has had to
retrofit a local path. Local-first BAS incumbents (Niagara's `UserService`,
Metasys, EcoStruxure BO, Desigo CC) never had a cloud in the login path at all.

### Why not local-only

Local accounts on BAS installations rot. The shared password nobody rotates,
reused across every site an integrator touches, is the single most reliable
finding in any BAS security assessment. Local-only also gives up central
revocation — offboarding a technician means visiting every station.

### So: cloud-primary, local governed

The cloud stays the default and the place roles are granted. Local accounts
exist alongside it and are **visible and governable from the cloud console**,
which is the control that Niagara structurally cannot offer:

- every local account is reported to the console on each heartbeat
- every local sign-in is reported as an audit event
- an instance owner can switch local accounts off from the console

The console surfaces all three. `InstanceDetail` shows the roster (stamped with
when it was last reported, so a mirror is never mistaken for live state), the
sign-in trail, and the policy — its *state* to anyone with access, its *switch*
only to owners, since a technician debugging "the operator can't sign in on
site" needs to see the setting even though they cannot change it. The
`Instances` list carries a column that separates the four cases that look alike
and are not: never reported, no local accounts, sign-in blocked, and accounts
present with no break-glass among them. Only the last two are findings.

---

## Session tokens

Both authorities mint the same shape of token. A runtime session is an RS256
JWT carrying `sub`, `email`, `instance_id`, `role`, `scope: "runtime"`, `tv`,
and `exp` (24 h). Every downstream authorisation check — `RequireRole`, the
instance pin, the scope pin — is therefore identical regardless of who issued
it.

What separates them is the **issuer claim and the key behind it**:

| | Cloud session | Local session |
|---|---|---|
| `iss` | absent (`auth.IssuerCloud`) | `stratum-local` |
| Signing key | cloud RSA key in Secrets Manager | per-instance key, `config/session-key.pem` |
| Verified with | `internal/license/keys/dev-public.pem` (embedded) | that instance's own public key |
| Revocation source | cached cloud member list (`internal/access`) | the local user table |
| Reported `source` | `cloud` | `local` |

`auth.Verifier` resolves `iss` to an `Authority` **inside** the JWT key
function, so the issuer a token names is the issuer whose key must verify it. A
token cannot claim an issuer it was not signed by, which is what stops a local
token from being checked against the cloud's laxer, cache-based revocation
rules or vice versa. `TestIssuerSelectsTheVerificationKey` covers all four
combinations.

`Source` is stamped onto the claims **after** verification, from the authority
that actually verified them — never read from the token.

The cloud predates this split and stamps no `iss`. Its tokens are therefore
identified by the *absence* of the claim. Giving the cloud an issuer string
without a migration would reject every session currently in a browser's
localStorage.

### Per-instance signing key

`internal/localuser.LoadOrCreateSigner` generates an RSA-2048 key on first boot
and persists it to the config dir at 0600, alongside `license.jwt` and the TLS
certificate. It is written once and reused — regenerating on every boot would
log everyone out on every restart. A key that cannot be parsed is moved to
`session-key.pem.corrupt` and replaced, because a supervisor nobody can sign
into is worse than one whose outstanding sessions were dropped.

Because the key is per-instance, a token minted by one supervisor is
meaningless to any other, and compromising one station does not yield a
credential for the fleet.

---

## Login routing

`POST /api/v1/auth/login` takes one email and password and routes on the email:

1. **A local account exists for that email** → it is the whole answer. Success
   or failure, no cloud call.
2. **No local account** → proxied to the cloud, which checks the caller's grant
   on this instance and embeds the role.
3. **Cloud unreachable** → 502 with a message naming local sign-in as the way
   in, because that is exactly the moment an operator needs to be told.

Step 1 does **not** fall through to the cloud on a wrong password. Falling
through would let one email resolve to two identities with two different roles
depending on which password was typed, and would leak whether the local
password differs from the cloud one.

The UI presents one form. There is no "local or cloud?" choice to make.

---

## Roles

Unchanged, and shared by both authorities: `viewer` < `technician` < `owner`.
An unknown or absent role ranks zero and fails every `RequireRole` check.

| Role | Can |
|---|---|
| `viewer` | Read points, sheets, history, diagnostics |
| `technician` | Also override points, edit sheets, run discovery |
| `owner` | Also change station structure and administer local accounts |

---

## The break-glass account

The first local account, created during the activation wizard, is flagged
`break_glass`. It is the last way into a supervisor whose uplink is down, so:

- it is always an **owner** — being unable to fix the problem defeats the point
- it **cannot be deleted, disabled, or demoted**
- it is **exempt from the cloud's local-accounts policy** — a policy fetched
  over the network must never be the thing that locks an operator out of a
  building
- every sign-in with it is recorded as `break_glass_login`, distinct from an
  ordinary `local_login`, and reported to the console

There is at most one per supervisor. A second would defeat the point of the
first being the single auditable exception.

### Why it is collected before the provisioning code

The wizard runs `login → local admin → OTP`. The account is validated and
hashed at the local-admin step but held **in memory** on `ProvisionState`, and
written only once `MakeOTP` has saved the license.

The alternative — asking after activation — requires either an unauthenticated
"create the first owner" endpoint left open on a building LAN, or a step the
integrator can walk away from. Anything reachable on the building network that
mints an owner account is a worse problem than the one it solves.

Supervisors upgraded from a build that predates local accounts have no
break-glass account. The Users page detects this and prompts for one; until
then that station has no offline path in, and the page says so.

---

## Revocation

Neither authority can retract a signature, so both use a token version.

**Cloud sessions** are checked against `internal/access.List`, refreshed every
5 minutes by `AccessSyncLoop`. It **fails open before the first sync** — a
supervisor that booted without an uplink would otherwise refuse everyone — and
fails closed once populated. A stale list is the last known truth and is
enforced as such.

**Local sessions** are checked against the local user table by
`localuser.Service.Allow`, which is the authoritative table rather than a copy
of one, so it **fails closed**: an account that is gone, disabled, or on an
older token version is refused outright.

`token_version` is bumped on password change and on disable. Both therefore end
every session already out in the world, immediately, without waiting for the
24-hour expiry.

---

## The local-accounts policy

`GET /v1/instances/{id}/access` returns `local_accounts_enabled`. The
supervisor applies it via `localuser.Service.SetPolicy` and enforces it on
every request as well as at sign-in, so switching it off in the console ends
local sessions in flight.

Two deliberate defaults:

- The field is a **pointer** in the runtime's decode. A cloud that has not
  shipped it yet leaves the policy alone rather than reading absent as
  "disabled" and locking every local operator out on the next sync.
- The service **starts enabled**. A supervisor that has never reached the cloud
  is precisely the situation local accounts exist for.

The break-glass account ignores the policy entirely.

Set it with `PUT /v1/instances/{id}/local-accounts-policy` (owner only).

---

## Password handling

Local passwords are hashed with **argon2id** at RFC 9106's second recommended
parameters — 64 MiB, 3 passes, 2 lanes — encoded in the standard
`$argon2id$v=19$m=,t=,p=$salt$hash` form so the cost travels with the hash and
can be raised later without invalidating stored hashes. A hash that cannot be
parsed denies access rather than granting it.

`MinPasswordLength` is **12**, longer than the cloud's 8. A cloud account sits
behind cloud rate limiting, lockout, and eventually MFA; a supervisor in a
mechanical room has none of that. Length is the control available. Passwords
containing the account's email local part, or any of a short list of the
passwords integrators actually type in boiler rooms, are refused.

Beyond hashing:

- **Enumeration.** An unknown email still costs one argon2 pass, so it cannot
  be distinguished from a wrong password by timing. Both return the same error.
- **Throttling.** Five consecutive failures lock an account for 15 minutes.
  This is the only rate limiting in front of a supervisor on a building LAN.
- **Never in the clear.** Password hashes never leave the store except inside
  `Authenticate`. The roster reported to the cloud has no field for one, and
  `TestRosterCarriesNoSecrets` asserts that on the serialised wire form.

---

## Audit trail

Every local sign-in, failed sign-in, and account change is written to the
`auth_events` table. Cloud sign-ins are recorded too, so a station's own record
of who was in it is complete.

Rows are shipped to the cloud console on the heartbeat, at most 50 per beat, in
order. They are marked reported **only after** the cloud returns 200, so a
failed beat retries rather than dropping the trail; a supervisor offline for a
week drains its backlog over successive beats. Unreported rows are never
trimmed regardless of age. Reported rows are kept locally for a year, and in
the cloud for a year via DynamoDB TTL.

Event kinds: `local_login`, `break_glass_login`, `local_login_failed`,
`cloud_login`, `local_user_created`, `local_user_updated`,
`local_user_deleted`, `local_password_changed`.

---

## Degraded-state visibility

An operator must never be on the offline path without knowing it.

`internal/cloudlink.Status` records the outcome of every cloud call from the
heartbeat, the access sync, and the login proxy. `GET /api/v1/health` exposes
it, plus `local_login_available` — a bare yes/no, never the roster, since
`/health` is unauthenticated.

The UI acts on it in three places: a banner on the login page when the cloud is
unreachable (naming local sign-in as the way in, or saying there is none), a
banner across the top of the app shell, and a permanent badge in the sidebar
when the current session is local.

`Reachable` reports true before the first attempt. A just-booted or unlicensed
supervisor has not observed a problem, and warning about one it has not seen
trains operators to ignore the banner.

---

## API surface

### Runtime (`/api/v1`)

```
POST   /auth/login              # local first, then cloud → {token, source}
POST   /auth/logout
GET    /auth/me                 # includes "source": "local" | "cloud"
POST   /auth/password           # change your own — local sessions only

GET    /users                   # owner — {users, local_accounts_enabled, has_break_glass}
POST   /users                   # owner
GET    /users/events            # owner — the local audit trail
PATCH  /users/{id}              # owner — name, role, disabled
POST   /users/{id}/password     # owner — reset without the old password
DELETE /users/{id}              # owner

GET    /health                  # + cloud reachability, local_login_available
```

### Activation (outside `/api/v1`, unauthenticated, closed once licensed)

```
POST /activate/local-owner      # holds the break-glass account in memory
```

### Cloud (`/v1`)

```
GET  /instances/{id}/access                   # + local_accounts_enabled
POST /instances/{id}/heartbeat                # + local_accounts, auth_events
GET  /instances/{id}/local-accounts           # console — read-only roster
PUT  /instances/{id}/local-accounts-policy    # owner — {enabled: bool}
GET  /instances/{id}/auth-events              # console — reported audit trail
```

---

## Guard rails on account management

- Cloud users cannot be managed from the runtime. Their role on this instance
  is granted in the console and arrives with their token.
- The last enabled local **owner** cannot be deleted, demoted, or disabled.
  Without one, administering local accounts requires a cloud session — which is
  the thing that is unavailable during an outage.
- You cannot disable or delete **your own** account. It succeeds and then locks
  you out of the page you did it from.
- Changing your own password requires the current one. An owner reset does not,
  and is recorded as such in the audit trail.
- A cloud session is refused at `POST /auth/password` with an explanation, not
  a generic error: that password lives in the cloud.

---

## Deliberately out of scope

- **SAML / OIDC federation.** Enterprise customers will ask for it. It belongs
  in the **cloud** tier — an integrator federating their own org's SSO — never
  in the runtime, which must stay able to authenticate with nothing but itself.
- **MFA on local accounts.** A TOTP secret on the supervisor is one more thing
  to lose during the outage the account exists for. If it lands, it belongs on
  ordinary local accounts and never on the break-glass one.
- **Offline licensing.** Activation still requires the cloud once, which
  remains a blocker for genuinely air-gapped sites. A license file downloaded
  from the console and dropped on the box is the companion feature; see
  `docs/backlog.md`.
- **Caching the last successful cloud login's hash** as an offline fallback.
  Considered and rejected: it only helps someone who has already signed in at
  that site, does nothing for a new operator, and adds a second credential
  lifecycle for strictly less coverage than a real local account.

---

## Key files

| File | Role |
|---|---|
| `internal/api/auth/middleware.go` | `Verifier`, `Authority`, issuer→key resolution, `RequireRole` |
| `internal/localuser/password.go` | argon2id hashing, `ValidatePassword` |
| `internal/localuser/signer.go` | per-instance session key, token minting |
| `internal/localuser/service.go` | authenticate, CRUD, revocation, policy, throttling, audit |
| `internal/store/users.go` | `local_users` + `auth_events` persistence |
| `internal/cloudlink/cloudlink.go` | cloud reachability status |
| `internal/api/users.go` | account management handlers |
| `internal/api/handlers.go` | `makeLogin` routing, `makeMe`, `makeHealth` |
| `internal/api/activate/handlers.go` | `MakeLocalOwner`, break-glass commit on OTP |
| `cmd/supervisor/report.go` | roster/audit adapter for the heartbeat |
| `web/src/pages/Users.tsx` | local account management UI |
| `web/src/pages/activation/LocalAdmin.tsx` | wizard step for the break-glass account |
| `cloud/frontend/src/pages/InstanceDetail.tsx` | console roster, audit trail, policy switch |
| `cloud/frontend/src/pages/Instances.tsx` | fleet-wide local-accounts column |
