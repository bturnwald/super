# BACnet/IP Driver

This document covers everything implemented in `internal/protocol/bacnet/` —
the BACnet/IP transport, services, and concurrency model that backs every
`bacnet-ip` network in the supervisor. For the device/point configuration
props exposed through the API, see the tables in the root `CLAUDE.md`; this
doc focuses on what the driver actually does on the wire and why.

## Architecture

```
Engine (internal/engine)
  └─ one protocol.Driver per Network
       bacnet.Driver  (internal/protocol/bacnet/driver.go)
         ├─ one bacnet.Client per network — owns the UDP socket
         │    (internal/protocol/bacnet/client.go)
         └─ one bacnetDev per registered Device — addressing + per-device
              concurrency limiter
```

A `bacnet.Driver` implements `protocol.Driver`, `protocol.Discoverer`,
`protocol.ObjectBrowser`, and `protocol.PriorityController`
(`internal/protocol/driver.go`). One `Driver` manages an entire BACnet/IP
*network* — every device on that network shares the driver's single
`bacnet.Client`, which owns the one UDP socket bound for that network. Devices
are addressed individually (`bacnetDev{addr, instance, maxAPDU, dnet, dadr}`)
but all traffic for the network multiplexes through that one socket.

### File layout

| File | Responsibility |
|---|---|
| `constants.go` | Object types, property IDs, BVLC/APDU/service codes, tag numbers, PDU control-bit masks |
| `encoding.go` | BACnet application/context tag encode/decode primitives |
| `packet.go` | BVLC + NPDU builders, `UnicastPacket(Routed)`, `ParsePacket`, APDU header builders |
| `client.go` | UDP socket, send/receive loop, invoke-ID allocation, segment reassembly, COV dispatch |
| `services.go` | High-level service methods (`ReadProperty`, `WriteProperty`, `ReadPropertyMultiple`, `SubscribeCOV`, `ReadObjectList`) and their response parsers |
| `driver.go` | `Driver` — implements the protocol interfaces, owns the device registry, per-device request batching/chunking |

## Wire protocol layering

Every packet sent or received is layered: **BVLC → NPDU → APDU**.

- **BVLC** (`bvlcWrap`, `ParsePacket` in `packet.go`) — the BACnet/IP
  envelope: a 4-byte header (`0x81`, function code, 2-byte length) wrapping
  everything else. Function codes implemented: `BVLCResult`,
  `BVLCForwardedNPDU` (BBMD relaying another device's packet),
  `BVLCRegisterForeignDevice`, `BVLCDistributeBroadcastToNet`,
  `BVLCUnicast`, `BVLCBroadcast`.
- **NPDU** (`npdu`/`npduRouted` in `packet.go`) — network layer. The
  no-routing form is 2 bytes (version + control). The routed form
  (`npduRouted`) adds a destination specifier (DNET/DADR) and hop count, used
  whenever a device sits behind a BACnet router on a non-IP sub-network
  (MS/TP, Ethernet, etc.) — see "Routing" below.
- **APDU** — application layer, the actual service request/response. Tag-encoded
  per ASHRAE 135 clause 20 using the primitives in `encoding.go`.

### Tag encoding (`encoding.go`)

Implements ASHRAE 135's application-tagged and context-tagged value encoding:
tag header (`tagByte`/`appendTagHeader`, with extended tag numbers >14 and
extended lengths >4 bytes), open/close construct tags (`AppendOpenTag`/
`AppendCloseTag`), and encoders/decoders for the value types actually used by
this driver: Null, Boolean (value packed into the LVT field, not a length),
Unsigned, Enumerated, Real, Double, Object-Identifier, Character-String. The
decode side (`DecodeTag`, `ReadTagValue`) is a single generic tag-walker used
by every response parser in `services.go` — it doesn't know about specific
services, just walks tag-length-value triples.

`ObjectID.Encode()`/`DecodeObjectID()` implement the 32-bit packed object
identifier (10-bit type, 22-bit instance) used everywhere an object is
referenced on the wire.

## Services implemented

### Discovery — Who-Is / I-Am
`Client.WhoIs`, `Client.ListenForIAm`, `Client.DiscoverDevices` (broadcasts
Who-Is, collects I-Am responses for a duration). Exposed via
`Driver.Discover` (`protocol.Discoverer`), which the API surfaces as
`GET /api/v1/discover?network=`.

### ReadProperty / ReadPropertyMultiple
`Client.ReadProperty` and `Client.ReadPropertyMultiple` build a
Confirmed-Request APDU, call `Client.Request`, and parse the Complex-ACK via
`parseReadPropertyACK`/`parseReadPropertyMultipleACK`. `Driver.ReadPoints`
(called once per scan-rate group, per device, by `internal/engine/poller.go`)
always tries the batched RPM path first (`readPointsRPM`):

1. Points are grouped into BACnet objects with their requested properties
   (`buildRPMRequest`) — `Status_Flags` is requested alongside every point's
   value property so override status is known without a second round trip.
2. The object list is chunked (`rpmChunkSize`) based on the device's known
   `MaxAPDU` (≈20 bytes/property + 8 bytes/object overhead estimate, clamped
   to 5–100 objects per chunk; falls back to a conservative 480-byte budget
   if `MaxAPDU` is still unknown).
3. Each chunk is one `ReadPropertyMultiple` request.
4. If RPM fails outright (parse error, no objects, or any chunk request
   errors), the driver falls back to `readPointsSerial` — one `ReadProperty`
   call per point. A serial-fallback failure on an individual point sets
   that point's value to `model.FaultValue()` but does not fail the whole
   batch (see "Offline backoff" below for why this matters).

### WriteProperty
`Client.WriteProperty` writes a single property, optionally at a BACnet
priority (1–16; 0 = no priority/relinquish-default write). Used by
`Driver.WritePoint` (plain write) and `Driver.WritePointAtPriority`/
`Driver.ReleasePoint` (priority-array commands — see below).

### Priority arrays (`protocol.PriorityController`)
Full 16-level commandable-object support:
- `Driver.ReadPriorityArray` reads property 87 (`PropPriorityArray`) and
  decodes all 16 slots (`parsePriorityArray`) plus property 104
  (`PropRelinquishDefault`, best-effort).
- `Driver.WritePointAtPriority` writes a value at a specific slot.
- `Driver.ReleasePoint` writes an application Null at a slot, relinquishing
  it — the next-lower active priority (or the relinquish default) takes
  effect.

Exposed via `GET/POST/DELETE /api/v1/points/priority` and
`/api/v1/points/override`.

### Change-of-Value (COV) subscriptions
`Driver.Subscribe` sends `SubscribeCOV` with a driver-assigned process ID and
registers a callback on the `Client` keyed by that ID
(`RegisterCOVHandler`/`UnregisterCOVHandler`). Incoming
`Confirmed-COV-Notification` and `Unconfirmed-COV-Notification` APDUs are
parsed by `parseCOVNotification` and dispatched to the matching handler from
`Client.dispatch`/`handleCOV` — confirmed notifications also get an
immediate `Simple-ACK` reply (`sendSimpleACK`). Subscriptions have a lifetime
(3600s, hardcoded) and are renewed at 80% of that lifetime by a per-subscription
goroutine (`Driver.renewLoop`); cancelling the subscription's context sends a
cancel `SubscribeCOV` and unregisters the handler. Points with `ScanRate == 0`
are treated as COV-driven (push-only) by the poller rather than ticker-polled.

### BBMD / foreign device registration
`Client.RegisterWithBBMD` registers this socket as a foreign device with a
remote BBMD (used when the supervisor and target devices are on different IP
subnets and there's no local broadcast path). `Driver.renewFDRegistration`
renews the registration at 80% of the configured TTL. Once registered,
`Client.SendBroadcast` automatically routes outgoing broadcasts (e.g. Who-Is)
through the BBMD via `Distribute-Broadcast-To-Network` instead of a local
UDP broadcast.

### Network-layer routing (DNET/DADR)
For devices behind a BACnet router on a non-IP sub-network (MS/TP, Ethernet),
`bacnetDev.dnet`/`dadr` (from device props `bacnet_network`/`bacnet_mac`)
produce a `Routing{DNET, DADR}` passed through every service call. When set,
packets are built with `UnicastPacketRouted` (NPDU destination specifier +
hop count) instead of the plain `UnicastPacket`. All service methods in
`services.go` accept an optional `*Routing` for this reason.

### MaxAPDU auto-discovery
A device's `MaxAPDU` is used to size RPM chunking and (since the segmentation
work) negotiate segmented responses. If not supplied via device props
(`max_apdu`) or learned from an I-Am during discovery, `Driver.AddDevice`
kicks off a background fetch (`fetchMaxAPDU`) that reads property 62
(`PropMaxAPDULength`) directly from the device and stores it atomically
(`atomic.StoreUint32`) so concurrent pollers see the update without locking.

### Segmented Complex-ACK reassembly
Real controllers with large object lists (200+ objects) can produce a
response larger than the negotiated MaxAPDU. Two things make this work:

1. **Advertising support** — `ConfirmedReqHeader` (`packet.go`) sets the SA
   (segmented-response-accepted) bit and a max-segments-accepted value of 16
   (`maxSegmentsAccepted16`) on every outgoing confirmed request. Without
   this bit, a device is required to refuse to segment its reply at all.
2. **Reassembly** — `Client.dispatch` detects a segmented Complex-ACK (SEG
   bit set on a `PDUComplexACK`) and routes it to `handleSegment` instead of
   delivering it directly. Each segment's payload is stored by sequence
   number on the `pending` request; a `Segment-ACK` is sent back after every
   segment (window size 1 — simple, ack-after-each, prioritizing
   correctness over throughput since this exists to fix a "silently fails"
   bug, not to optimize large transfers). Once the final segment arrives
   (MOR bit clear), the segments are concatenated in order and delivered as
   a synthetic non-segmented Complex-ACK — `parseReadPropertyACK`/
   `parseReadPropertyMultipleACK` need no awareness of segmentation at all,
   since segment 0's payload starts with the service-choice byte and every
   other segment is pure continuation data.

Segmented **request** sending (e.g. writing a very large value) is not
implemented — see Known Gaps.

## Concurrency & scale

### Invoke-ID allocation
The BACnet invoke ID is a single byte — 256 possible concurrently-distinguishable
requests per `Client`. `Client.reserveInvokeID` atomically finds a free ID
*and* registers the caller's `pending` struct in `c.inflight` under one lock
acquisition — allocating and registering as two separate locked sections
would leave a window for two concurrent callers to claim the same free ID
before either registered it.

### Per-network and per-device concurrency limits
Two semaphores bound how many requests can be outstanding at once:
- `Client.reqSem` (`maxConcurrentRequestsPerNetwork = 200`) — a backstop
  comfortably under the 256-ID hard ceiling, acquired in `Client.Request`
  before allocating an invoke ID, released when the request completes.
  Waiting for a slot still respects the caller's `context.Context` deadline.
- `bacnetDev.sem` (`maxConcurrentRequestsPerDevice = 4`) — bounds concurrent
  requests to one specific device, acquired around the `ReadPropertyMultiple`/
  `ReadProperty`/`WriteProperty` call sites in `driver.go`. This matters
  because `internal/engine/poller.go` runs one goroutine per scan-rate group
  *per device*, so a device with points at two different scan rates can have
  two ticks fire concurrently — without this limiter that fires two
  simultaneous requests at a controller that may only be able to queue one.

### Offline-device backoff
`internal/engine/poller.go`'s `devicePoller` tracks consecutive poll
failures per device and skips polling while in backoff (exponential, 2s base
doubling up to a 5-minute cap). Because the BACnet driver's serial-read
fallback never returns a top-level error (it marks individual points
`FaultValue()` instead — see "ReadProperty / ReadPropertyMultiple" above),
the poller treats "every point in a poll group came back faulted" as
equivalent to a hard error for backoff purposes, in addition to an actual
returned error. A device recovering logs a "responding again" line; both
transitions are visible in the Admin page's System Log panel (they go
through the standard `log.Printf` path, captured by `internal/diag`).

## Known gaps

Tracked in `docs/backlog.md`. As of this writing:
- Segmented **request** send-side (writing large values, or RPM with many
  requested properties) is not implemented — only segmented *response*
  receipt.
- COV subscription renewal has no retry/backoff of its own if a renewal
  request fails (will simply try again at the next 80%-of-lifetime tick).
- No per-point COV-increment (threshold-based "is this really a change")
  support — any reported value change is forwarded.
- Object name read-back on point add (`Object_Name` property) is not yet
  wired into the "add point" flow.

## Testing

- `internal/protocol/bacnet/segment_test.go` — feeds `Client.handleSegment`
  a synthetic 3-segment Complex-ACK and asserts it reassembles into a result
  that decodes correctly via the existing (segmentation-unaware) response
  parser.
- `internal/protocol/bacnet/client_test.go` — concurrency correctness:
  `reserveInvokeID` never lets two concurrent reservations collide on the
  same ID under heavy contention, and `Request` respects `context` deadlines
  while waiting on a saturated `reqSem`.
- Manual/integration testing uses `cmd/bacnet-sim`, a minimal BACnet/IP
  device simulator exposing a handful of AI/AO/BI/BO objects — run with
  `go run ./cmd/bacnet-sim [-port N] [-instance N]` and point a scratch
  network at it directly (`host`/`port` device props) to avoid colliding
  with a real device or another running supervisor instance on the default
  port.
