package bacnet

import (
	"context"
	"fmt"
	"net"
	"time"
)

// ---- Who-Is / I-Am (device discovery) ----

// WhoIs broadcasts a Who-Is request for devices in the given instance range.
// Pass low=-1, high=-1 to discover all devices.
func (c *Client) WhoIs(low, high int) error {
	apdu := UnconfirmedReqHeader(ServiceWhoIs)
	if low >= 0 && high >= 0 {
		apdu = AppendContextUint(apdu, 0, uint32(low))
		apdu = AppendContextUint(apdu, 1, uint32(high))
	}
	return c.SendBroadcast(BroadcastPacket(apdu))
}

// IAm holds the data returned in an I-Am response.
type IAm struct {
	DeviceID          ObjectID
	MaxAPDU           uint32
	SegmentationSupported uint32
	VendorID          uint32
	Addr              *net.UDPAddr
}

// ListenForIAm collects I-Am responses for the given duration.
// Call WhoIs before this, or use DiscoverDevices which does both.
func (c *Client) ListenForIAm(ctx context.Context, duration time.Duration) ([]IAm, error) {
	ch := make(chan IAm, 32)

	c.iamMu.Lock()
	c.iamCh = ch
	c.iamMu.Unlock()

	defer func() {
		c.iamMu.Lock()
		c.iamCh = nil
		c.iamMu.Unlock()
	}()

	timer := time.NewTimer(duration)
	defer timer.Stop()

	var results []IAm
	for {
		select {
		case iam := <-ch:
			results = append(results, iam)
		case <-timer.C:
			return results, nil
		case <-ctx.Done():
			return results, ctx.Err()
		}
	}
}

// DiscoverDevices sends a Who-Is broadcast and collects responses for duration.
func (c *Client) DiscoverDevices(ctx context.Context, duration time.Duration) ([]IAm, error) {
	if err := c.WhoIs(-1, -1); err != nil {
		return nil, err
	}
	return c.ListenForIAm(ctx, duration)
}

// ---- Read Property ----

// ReadPropertyResult holds the decoded result of a Read Property response.
type ReadPropertyResult struct {
	ObjectID   ObjectID
	PropertyID PropertyID
	Value      []byte // raw application-tagged value bytes
}

// ReadProperty reads a single property from a device.
// arrayIndex: pass -1 for the entire property (no array index).
// route: pass nil for direct BACnet/IP devices; non-nil routes through a BACnet router.
func (c *Client) ReadProperty(ctx context.Context, addr *net.UDPAddr, obj ObjectID, prop PropertyID, arrayIndex int, route *Routing) (ReadPropertyResult, error) {
	apdu := ConfirmedReqHeader(0, ServiceReadProperty) // invoke ID patched in Request()
	apdu = AppendContextObjectID(apdu, 0, obj)
	apdu = AppendContextUint(apdu, 1, uint32(prop))
	if arrayIndex >= 0 {
		apdu = AppendContextUint(apdu, 2, uint32(arrayIndex))
	}

	resp, err := c.Request(ctx, addr, apdu, route)
	if err != nil {
		return ReadPropertyResult{}, err
	}
	return parseReadPropertyACK(resp)
}

// ---- Read Property Multiple ----

// RPMObject specifies an object and its requested properties for ReadPropertyMultiple.
type RPMObject struct {
	ObjectID   ObjectID
	Properties []PropertyID
}

// RPMResult holds the results for one object from a ReadPropertyMultiple response.
type RPMResult struct {
	ObjectID   ObjectID
	Properties []RPMProperty
}

// RPMProperty holds one property result within an RPMResult.
type RPMProperty struct {
	PropertyID PropertyID
	Value      []byte // raw application-tagged value bytes; nil on error
	Error      *BACnetError
}

// ReadPropertyMultiple reads multiple properties from multiple objects in one request.
// route: pass nil for direct BACnet/IP devices; non-nil routes through a BACnet router.
func (c *Client) ReadPropertyMultiple(ctx context.Context, addr *net.UDPAddr, objects []RPMObject, route *Routing) ([]RPMResult, error) {
	apdu := ConfirmedReqHeader(0, ServiceReadPropertyMultiple)

	for _, obj := range objects {
		apdu = AppendContextObjectID(apdu, 0, obj.ObjectID)
		apdu = AppendOpenTag(apdu, 1)
		for _, prop := range obj.Properties {
			apdu = AppendContextUint(apdu, 0, uint32(prop))
		}
		apdu = AppendCloseTag(apdu, 1)
	}

	resp, err := c.Request(ctx, addr, apdu, route)
	if err != nil {
		return nil, err
	}
	return parseReadPropertyMultipleACK(resp)
}

// ---- Write Property ----

// WriteProperty writes a value to a property on a device.
// priority: 0 = no priority (relinquish default), 1-16 = BACnet priority array.
// value should be a pre-encoded application-tagged byte slice (use AppendReal, AppendBool, etc.).
// route: pass nil for direct BACnet/IP devices; non-nil routes through a BACnet router.
func (c *Client) WriteProperty(ctx context.Context, addr *net.UDPAddr, obj ObjectID, prop PropertyID, value []byte, priority uint8, route *Routing) error {
	apdu := ConfirmedReqHeader(0, ServiceWriteProperty)
	apdu = AppendContextObjectID(apdu, 0, obj)
	apdu = AppendContextUint(apdu, 1, uint32(prop))
	apdu = AppendOpenTag(apdu, 3)
	apdu = append(apdu, value...)
	apdu = AppendCloseTag(apdu, 3)
	if priority > 0 {
		apdu = AppendContextUint(apdu, 4, uint32(priority))
	}

	resp, err := c.Request(ctx, addr, apdu, route)
	if err != nil {
		return err
	}

	if PDUType(resp) == PDUError {
		return parseError(resp)
	}
	return nil
}

// ---- Subscribe COV ----

// SubscribeCOV sends a Subscribe-COV request to a device.
// processID: caller-assigned identifier echoed back in notifications.
// cancel: true to cancel an existing subscription.
// confirmed: request confirmed COV notifications (device must support it).
// lifetime: subscription lifetime in seconds; 0 = permanent.
// route: pass nil for direct BACnet/IP devices; non-nil routes through a BACnet router.
func (c *Client) SubscribeCOV(ctx context.Context, addr *net.UDPAddr, processID uint32, obj ObjectID, cancel bool, confirmed bool, lifetime uint32, route *Routing) error {
	apdu := ConfirmedReqHeader(0, ServiceSubscribeCOV)
	apdu = AppendContextUint(apdu, 0, processID)
	apdu = AppendContextObjectID(apdu, 1, obj)
	if !cancel {
		apdu = AppendContextBool(apdu, 2, confirmed)
		apdu = AppendContextUint(apdu, 3, lifetime)
	}

	resp, err := c.Request(ctx, addr, apdu, route)
	if err != nil {
		return err
	}
	if PDUType(resp) == PDUError {
		return parseError(resp)
	}
	return nil
}

// ---- Response parsers ----

// BACnetError represents a BACnet Error PDU.
type BACnetError struct {
	ErrorClass uint32
	ErrorCode  uint32
}

func (e *BACnetError) Error() string {
	return fmt.Sprintf("bacnet error: class=%d code=%d", e.ErrorClass, e.ErrorCode)
}

func parseError(apdu []byte) *BACnetError {
	// Error APDU: [0x50] [invokeID] [service] [errorClass enum] [errorCode enum]
	if len(apdu) < 5 {
		return &BACnetError{}
	}
	pos := 3 // skip PDU type, invoke ID, service choice
	t, data, n, err := ReadTagValue(apdu[pos:])
	if err != nil || t.IsOpen || t.IsClose {
		return &BACnetError{}
	}
	class := DecodeUint(data)
	pos += n

	t, data, n, err = ReadTagValue(apdu[pos:])
	if err != nil || t.IsOpen || t.IsClose {
		return &BACnetError{ErrorClass: class}
	}
	_ = n
	code := DecodeUint(data)

	return &BACnetError{ErrorClass: class, ErrorCode: code}
}

func parseReadPropertyACK(apdu []byte) (ReadPropertyResult, error) {
	// Complex-ACK: [0x30] [invokeID] [service=12] [encoded data]
	if len(apdu) < 3 || PDUType(apdu) != PDUComplexACK {
		return ReadPropertyResult{}, fmt.Errorf("bacnet: expected Complex-ACK, got 0x%02X", apdu[0])
	}

	pos := 3 // skip PDU type, invoke ID, service ACK choice
	var result ReadPropertyResult

	// Context tag 0: object identifier
	t, data, n, err := ReadTagValue(apdu[pos:])
	if err != nil || !t.IsContext || t.Number != 0 {
		return result, fmt.Errorf("bacnet: ReadProperty ACK missing object-identifier")
	}
	result.ObjectID = DecodeObjectIDBytes(data)
	pos += n

	// Context tag 1: property identifier
	t, data, n, err = ReadTagValue(apdu[pos:])
	if err != nil || !t.IsContext || t.Number != 1 {
		return result, fmt.Errorf("bacnet: ReadProperty ACK missing property-identifier")
	}
	result.PropertyID = PropertyID(DecodeUint(data))
	pos += n

	// Optional context tag 2: array index — skip if present
	if pos < len(apdu) {
		t, _, n, _ = ReadTagValue(apdu[pos:])
		if t.IsContext && t.Number == 2 {
			pos += n
		}
	}

	// Context tag 3: opening tag, then application-tagged value(s), then closing tag
	if pos >= len(apdu) {
		return result, fmt.Errorf("bacnet: ReadProperty ACK missing value")
	}
	t, _, n, err = ReadTagValue(apdu[pos:])
	if err != nil || !t.IsOpen || t.Number != 3 {
		return result, fmt.Errorf("bacnet: ReadProperty ACK missing opening tag 3")
	}
	pos += n

	// Collect raw value bytes up to closing tag 3
	valueStart := pos
	for pos < len(apdu) {
		t, _, n, err = ReadTagValue(apdu[pos:])
		if err != nil {
			break
		}
		if t.IsClose && t.Number == 3 {
			break
		}
		pos += n
		if !t.IsOpen {
			pos += 0 // n already accounts for header + data via ReadTagValue
		}
	}
	result.Value = apdu[valueStart:pos]

	return result, nil
}

func parseReadPropertyMultipleACK(apdu []byte) ([]RPMResult, error) {
	if len(apdu) < 3 || PDUType(apdu) != PDUComplexACK {
		return nil, fmt.Errorf("bacnet: expected Complex-ACK for RPM")
	}

	pos := 3
	var results []RPMResult

	for pos < len(apdu) {
		// Context tag 0: object identifier
		t, data, n, err := ReadTagValue(apdu[pos:])
		if err != nil {
			break
		}
		if !t.IsContext || t.Number != 0 {
			break
		}
		objID := DecodeObjectIDBytes(data)
		pos += n

		// Context opening tag 1: list of results
		t, _, n, err = ReadTagValue(apdu[pos:])
		if err != nil || !t.IsOpen || t.Number != 1 {
			break
		}
		pos += n

		var props []RPMProperty

		for pos < len(apdu) {
			// Check for closing tag 1
			t, _, n, err = ReadTagValue(apdu[pos:])
			if err != nil {
				break
			}
			if t.IsClose && t.Number == 1 {
				pos += n
				break
			}

			// Context tag 2: property identifier
			if !t.IsContext || t.Number != 2 {
				break
			}
			propID := PropertyID(DecodeUint(apdu[pos+t.HeaderLen : pos+t.HeaderLen+t.Length]))
			pos += n

			// Optional context tag 3: array index — skip
			t, _, n, _ = ReadTagValue(apdu[pos:])
			if t.IsContext && t.Number == 3 {
				pos += n
			}

			// Context tag 4: opening = value, or context tag 5: opening = error
			t, _, n, err = ReadTagValue(apdu[pos:])
			if err != nil {
				break
			}
			pos += n

			if t.IsOpen && t.Number == 4 {
				// Value
				valueStart := pos
				for pos < len(apdu) {
					t2, _, n2, _ := ReadTagValue(apdu[pos:])
					if t2.IsClose && t2.Number == 4 {
						pos += n2
						break
					}
					pos += n2
				}
				props = append(props, RPMProperty{PropertyID: propID, Value: apdu[valueStart : pos-1]})
			} else if t.IsOpen && t.Number == 5 {
				// Error
				be := &BACnetError{}
				t2, data2, n2, _ := ReadTagValue(apdu[pos:])
				if !t2.IsClose {
					be.ErrorClass = DecodeUint(data2)
					pos += n2
					t2, data2, n2, _ = ReadTagValue(apdu[pos:])
					if !t2.IsClose {
						be.ErrorCode = DecodeUint(data2)
						pos += n2
					}
				}
				// skip closing tag 5
				t2, _, n2, _ = ReadTagValue(apdu[pos:])
				if t2.IsClose && t2.Number == 5 {
					pos += n2
				}
				props = append(props, RPMProperty{PropertyID: propID, Error: be})
			}
		}

		results = append(results, RPMResult{ObjectID: objID, Properties: props})
	}

	return results, nil
}

func parseCOVNotification(data []byte) (COVNotification, error) {
	var notif COVNotification
	pos := 0

	// Context tag 0: process identifier
	t, d, n, err := ReadTagValue(data[pos:])
	if err != nil || !t.IsContext || t.Number != 0 {
		return notif, fmt.Errorf("bacnet: COV missing process ID")
	}
	notif.ProcessID = DecodeUint(d)
	pos += n

	// Context tag 1: initiating device identifier
	t, d, n, err = ReadTagValue(data[pos:])
	if err != nil || !t.IsContext || t.Number != 1 {
		return notif, fmt.Errorf("bacnet: COV missing device ID")
	}
	notif.DeviceID = DecodeObjectIDBytes(d)
	pos += n

	// Context tag 2: monitored object identifier
	t, d, n, err = ReadTagValue(data[pos:])
	if err != nil || !t.IsContext || t.Number != 2 {
		return notif, fmt.Errorf("bacnet: COV missing object ID")
	}
	notif.ObjectID = DecodeObjectIDBytes(d)
	pos += n

	// Context tag 3: time remaining
	t, d, n, err = ReadTagValue(data[pos:])
	if err != nil || !t.IsContext || t.Number != 3 {
		return notif, fmt.Errorf("bacnet: COV missing time remaining")
	}
	notif.TimeRemaining = DecodeUint(d)
	pos += n

	// Context opening tag 4: list of values
	t, _, n, err = ReadTagValue(data[pos:])
	if err != nil || !t.IsOpen || t.Number != 4 {
		return notif, fmt.Errorf("bacnet: COV missing value list")
	}
	pos += n

	for pos < len(data) {
		t, _, n, err = ReadTagValue(data[pos:])
		if err != nil {
			break
		}
		if t.IsClose && t.Number == 4 {
			break
		}
		// Context tag 0: property identifier
		if !t.IsContext || t.Number != 0 {
			break
		}
		propID := PropertyID(DecodeUint(data[pos+t.HeaderLen : pos+t.HeaderLen+t.Length]))
		pos += n

		// Optional context tag 1: array index
		t, _, n, _ = ReadTagValue(data[pos:])
		if t.IsContext && t.Number == 1 {
			pos += n
		}

		// Context opening tag 2: value
		t, _, n, err = ReadTagValue(data[pos:])
		if err != nil || !t.IsOpen || t.Number != 2 {
			break
		}
		pos += n

		valueStart := pos
		for pos < len(data) {
			t2, _, n2, _ := ReadTagValue(data[pos:])
			if t2.IsClose && t2.Number == 2 {
				pos += n2
				break
			}
			pos += n2
		}

		notif.Values = append(notif.Values, COVValue{
			Property: propID,
			Value:    data[valueStart : pos-1],
		})
	}

	return notif, nil
}


// ---- Object List ----

// ReadObjectList reads the object-list property from the Device object, returning
// all BACnet objects available on the device.
// route: pass nil for direct BACnet/IP devices; non-nil routes through a BACnet router.
func (c *Client) ReadObjectList(ctx context.Context, addr *net.UDPAddr, deviceInstance uint32, route *Routing) ([]ObjectID, error) {
	obj := ObjectID{Type: Device, Instance: deviceInstance}
	result, err := c.ReadProperty(ctx, addr, obj, PropObjectList, -1, route)
	if err != nil {
		return nil, err
	}
	return parseObjectList(result.Value)
}

func parseObjectList(data []byte) ([]ObjectID, error) {
	var objects []ObjectID
	pos := 0
	for pos < len(data) {
		t, d, n, err := ReadTagValue(data[pos:])
		if err != nil {
			break
		}
		if !t.IsContext && t.Number == TagObjectID && len(d) == 4 {
			objects = append(objects, DecodeObjectIDBytes(d))
		}
		pos += n
	}
	return objects, nil
}

func parseIAm(apdu []byte, addr *net.UDPAddr) (IAm, error) {
	// Unconfirmed I-Am: [0x10] [0x00] [object-id] [max-apdu unsigned] [segmentation enum] [vendor-id unsigned]
	if len(apdu) < 2 {
		return IAm{}, fmt.Errorf("bacnet: I-Am too short")
	}
	pos := 2 // skip PDU type + service choice

	t, data, n, err := ReadTagValue(apdu[pos:])
	if err != nil || t.IsContext || t.Number != TagObjectID {
		return IAm{}, fmt.Errorf("bacnet: I-Am missing device object ID")
	}
	deviceID := DecodeObjectIDBytes(data)
	pos += n

	t, data, n, err = ReadTagValue(apdu[pos:])
	if err != nil {
		return IAm{Addr: addr, DeviceID: deviceID}, nil
	}
	maxAPDU := DecodeUint(data)
	pos += n

	t, data, n, err = ReadTagValue(apdu[pos:])
	if err != nil {
		return IAm{Addr: addr, DeviceID: deviceID, MaxAPDU: maxAPDU}, nil
	}
	seg := DecodeUint(data)
	pos += n

	t, data, _, err = ReadTagValue(apdu[pos:])
	if err != nil {
		return IAm{Addr: addr, DeviceID: deviceID, MaxAPDU: maxAPDU, SegmentationSupported: seg}, nil
	}
	vendorID := DecodeUint(data)
	_ = t

	return IAm{
		Addr:                  addr,
		DeviceID:              deviceID,
		MaxAPDU:               maxAPDU,
		SegmentationSupported: seg,
		VendorID:              vendorID,
	}, nil
}
