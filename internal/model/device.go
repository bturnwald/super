package model

// Device is a physical or virtual controller reachable via a Network.
// Connection addressing lives in Props, not in top-level fields, so the
// struct works for any protocol without special-casing.
//
// Props by protocol:
//
//	bacnet-ip:  {"host": "10.0.0.50", "port": 47808, "device_instance": 1234}
//	modbus-tcp: {"host": "10.0.0.51", "port": 502, "unit_id": 1}
//	modbus-rtu: {"unit_id": 3}
//	mqtt:       {"topic_prefix": "devices/ahu1"}
//	virtual:    (no props required)
type Device struct {
	Node
	NetworkPath string // path of the parent Network
}
