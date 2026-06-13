package model

import "time"

type StatusFlag uint8

const (
	StatusOK       StatusFlag = 0
	StatusFault    StatusFlag = 1 << iota // communication or device fault
	StatusAlarm                           // active alarm condition
	StatusOverride                        // manually overridden
	StatusStale                           // value not refreshed within expected interval
)

type Value struct {
	Raw       any
	Timestamp time.Time
	Status    StatusFlag
}

func (v Value) IsOK() bool    { return v.Status == StatusOK }
func (v Value) IsStale() bool { return v.Status&StatusStale != 0 }
func (v Value) IsFault() bool { return v.Status&StatusFault != 0 }

func NewValue(raw any) Value {
	return Value{Raw: raw, Timestamp: time.Now(), Status: StatusOK}
}

func FaultValue() Value {
	return Value{Raw: nil, Timestamp: time.Now(), Status: StatusFault}
}
