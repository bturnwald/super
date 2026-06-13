# Backlog

## BACnet — Basic
- [ ] Segmented transfer support (receive side) — responses >1476 bytes fail silently; real 200+ point controllers hit this
- [ ] Offline backoff — polls at full rate even when device is unreachable; add exponential backoff
- [ ] Object name read-back — populate point name from `Object_Name` property on add
- [ ] Better error surfacing — poller failures only visible in Go logs, not in the UI

## BACnet — Production
- [ ] COV subscription renewal robustness — subscriptions have a lifetime and must be renewed before expiry
- [ ] COV-increment per point — per-point threshold for what counts as a change
- [ ] Segmented request send-side — for writing large values or RPM with many properties

## QoL / UI
- [ ] History/Trend UI — backend store exists, no frontend chart yet
- [ ] Dashboard page — summary of all networks/devices/point values
- [ ] Point search/filter in device detail panel
- [ ] Toast notifications for save/error feedback (currently silent failures in some flows)

## Wire Sheet / Dataflow
- [ ] More node types: PID, deadband, ramp, moving average
- [ ] Node palette UI improvements (search, categories)
- [ ] Wire sheet import/export

## HTTP / External Services Network (tabled — needs design)
The `virtual` protocol is misnamed. It is intended as an adapter for third-party HTTP/REST
services, not an in-memory soft-point container. Full refactor needed:
- [ ] Rename protocol `virtual` → `http` (or `external`)
- [ ] Fix config page — show base URL + auth header instead of BACnet transport settings
- [ ] Devices represent individual APIs/services; points are polled fields
- [ ] Consider a top-level "Services" section long-term (MQTT, OPC-UA, etc.)

## Platform
- [ ] Alarms system — threshold detection, acknowledgement, history
- [ ] Schedules — weekly schedule with exception days
- [ ] Authentication — basic user/password for the web UI
- [ ] Project persistence improvements — currently in-memory only on restart unless saved to file
