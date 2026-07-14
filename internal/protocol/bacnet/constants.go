package bacnet

// ObjectType represents a BACnet object type (ASHRAE 135 clause 23).
type ObjectType uint16

const (
	AnalogInput        ObjectType = 0
	AnalogOutput       ObjectType = 1
	AnalogValue        ObjectType = 2
	BinaryInput        ObjectType = 3
	BinaryOutput       ObjectType = 4
	BinaryValue        ObjectType = 5
	Calendar           ObjectType = 6
	Command            ObjectType = 7
	Device             ObjectType = 8
	EventEnrollment    ObjectType = 9
	File               ObjectType = 10
	Group              ObjectType = 11
	Loop               ObjectType = 12
	MultiStateInput    ObjectType = 13
	MultiStateOutput   ObjectType = 14
	NotificationClass  ObjectType = 15
	Program            ObjectType = 16
	Schedule           ObjectType = 17
	Averaging          ObjectType = 18
	MultiStateValue    ObjectType = 19
	TrendLog           ObjectType = 20
	LifeSafetyPoint    ObjectType = 21
	LifeSafetyZone     ObjectType = 22
	Accumulator        ObjectType = 23
	PulseConverter     ObjectType = 24
)

// PropertyID represents a BACnet property identifier.
type PropertyID uint32

const (
	PropDescription           PropertyID = 28
	PropEventState            PropertyID = 36
	PropFirmwareRevision      PropertyID = 44
	PropMaxAPDULength         PropertyID = 62
	PropModelName             PropertyID = 70
	PropObjectIdentifier      PropertyID = 75
	PropObjectName            PropertyID = 77
	PropObjectType            PropertyID = 79
	PropOutOfService          PropertyID = 81
	PropPresentValue          PropertyID = 85
	PropProtocolVersion       PropertyID = 98
	PropReliability           PropertyID = 103
	PropSegmentationSupported PropertyID = 107
	PropStatusFlags           PropertyID = 111
	PropSystemStatus          PropertyID = 112
	PropUnits                 PropertyID = 117
	PropVendorIdentifier      PropertyID = 120
	PropVendorName            PropertyID = 121
	PropObjectList            PropertyID = 76
	PropPriorityArray         PropertyID = 87
	PropRelinquishDefault     PropertyID = 104
)

// Unconfirmed service choices.
const (
	ServiceIAm                  byte = 0
	ServiceIHave                byte = 1
	ServiceUnconfirmedCOVNotif  byte = 2
	ServiceUnconfirmedEventNotif byte = 3
	ServiceWhoHas               byte = 7
	ServiceWhoIs                byte = 8
)

// Confirmed service choices.
const (
	ServiceAcknowledgeAlarm        byte = 0
	ServiceConfirmedCOVNotif       byte = 1
	ServiceConfirmedEventNotif     byte = 2
	ServiceSubscribeCOV            byte = 5
	ServiceReadProperty            byte = 12
	ServiceReadPropertyMultiple    byte = 14
	ServiceWriteProperty           byte = 15
	ServiceWritePropertyMultiple   byte = 16
	ServiceDeviceCommunicationCtrl byte = 17
	ServiceReinitializeDevice      byte = 20
	ServiceSubscribeCOVProperty    byte = 28
)

// APDU PDU type nibble (upper 4 bits of first byte).
const (
	PDUConfirmedRequest   byte = 0x00
	PDUUnconfirmedRequest byte = 0x10
	PDUSimpleACK          byte = 0x20
	PDUComplexACK         byte = 0x30
	PDUSegmentACK         byte = 0x40
	PDUError              byte = 0x50
	PDUReject             byte = 0x60
	PDUAbort              byte = 0x70
)

// PDU control-octet flag bits (lower 4 bits of the first APDU byte), shared
// by Confirmed-Request-PDU and Complex-ACK-PDU.
const (
	pduSegMask = 0x08 // segmented request/response
	pduMORMask = 0x04 // more segments follow
	pduSAMask  = 0x02 // segmented response accepted (Confirmed-Request only)
)

// maxSegmentsAccepted16 is the Confirmed-Request-PDU octet-2 max-segments-
// accepted code for "accepts up to 16 segments" (top 3 bits of the byte).
const maxSegmentsAccepted16 byte = 0x04

// BVLC function codes.
const (
	BVLCType                    byte = 0x81
	BVLCResult                  byte = 0x00 // response to BVLC operations (e.g. FDR)
	BVLCForwardedNPDU           byte = 0x04 // BBMD forwarding a packet from another device
	BVLCRegisterForeignDevice   byte = 0x05 // register with a BBMD as a foreign device
	BVLCDistributeBroadcastToNet byte = 0x09 // ask BBMD to broadcast on our behalf
	BVLCUnicast                 byte = 0x0A
	BVLCBroadcast               byte = 0x0B
)

// Application tag numbers.
const (
	TagNull      byte = 0
	TagBoolean   byte = 1
	TagUnsigned  byte = 2
	TagSigned    byte = 3
	TagReal      byte = 4
	TagDouble    byte = 5
	TagOctetStr  byte = 6
	TagCharStr   byte = 7
	TagBitStr    byte = 8
	TagEnum      byte = 9
	TagDate      byte = 10
	TagTime      byte = 11
	TagObjectID  byte = 12
)

// DefaultPort is the standard BACnet/IP UDP port.
const DefaultPort = 47808 // 0xBAC0

// MaxAPDULength is the maximum APDU size we advertise.
const MaxAPDULength = 1476
