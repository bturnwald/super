package model

import "time"

// ValueType is the declared data type of a point's value.
type ValueType string

const (
	TypeFloat  ValueType = "float"
	TypeBool   ValueType = "bool"
	TypeEnum   ValueType = "enum"
	TypeString ValueType = "string"
)

// Direction indicates the read/write capability of a point.
type Direction string

const (
	DirIn    Direction = "in"    // sensor / read-only
	DirOut   Direction = "out"   // actuator / write-only
	DirInOut Direction = "inout" // setpoint / read-write
)

// Point is a single live data value on a Device.
//
// Props by protocol:
//
//	bacnet-ip:  {"object_type": 0, "object_instance": 1, "property_id": 85, "priority": 8}
//	modbus-tcp: {"register": 40001, "data_type": "float32_be"}
//	mqtt:       {"topic": "ahu1/zone_temp", "json_path": "$.value"}
type Point struct {
	Node
	DevicePath string
	ValueType  ValueType
	Direction  Direction
	Units      string
	EnumSet    []string      // ordinal labels for TypeEnum (index == raw uint value)
	ScanRate   time.Duration // 0 = COV / push-only
	Enabled    bool          // false = polling paused; last known value/status frozen
	Current    Value
}

func (p *Point) Update(v Value) { p.Current = v }
