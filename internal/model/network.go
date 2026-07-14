package model

// Network represents one protocol transport layer.
// All devices reachable through the same physical connection belong to one Network.
// A BACnet/IP network has one UDP socket; a Modbus RTU network has one serial port.
//
// Props by protocol:
//
//	bacnet-ip:  {"port": 47808, "bbmd": "10.0.0.1:47808", "fd_ttl": 60}
//	modbus-tcp: (no network-level props; devices carry host/port)
//	modbus-rtu: {"serial_port": "/dev/ttyUSB0", "baud": 9600, "parity": "N"}
//	mqtt:       {"broker": "tcp://localhost:1883", "client_id": "bas"}
//	virtual:    (no props required) — internal use only (backs the engine's
//	            auto-created Global Setpoints network); not user-creatable.
type Network struct {
	Node
	Protocol string // "bacnet-ip", "modbus-tcp", "modbus-rtu", "mqtt", "virtual"
}
