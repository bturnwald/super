package bacnet

import (
	"net"
	"testing"
)

// TestHandleSegmentReassembly feeds handleSegment a synthetic 3-segment
// Complex-ACK for a ReadPropertyMultiple response and asserts the
// reassembled APDU decodes correctly via the existing response parser —
// proving no changes are needed there, only in the dispatch/reassembly layer.
func TestHandleSegmentReassembly(t *testing.T) {
	c, err := NewClient(0)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	defer c.Close()

	const invokeID = byte(7)
	addr := &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: c.conn.LocalAddr().(*net.UDPAddr).Port}

	// Build a realistic non-segmented RPM Complex-ACK body for one object/property.
	obj := ObjectID{Type: AnalogInput, Instance: 1}
	body := AppendContextObjectID(nil, 0, obj)
	body = AppendOpenTag(body, 1)
	body = AppendContextUint(body, 2, uint32(PropPresentValue))
	body = AppendOpenTag(body, 4)
	body = AppendReal(body, 72.5)
	body = AppendCloseTag(body, 4)
	body = AppendCloseTag(body, 1)

	full := []byte{PDUComplexACK, invokeID, ServiceReadPropertyMultiple}
	full = append(full, body...)

	// Split everything after [type, invokeID, service] into 3 arbitrary-boundary
	// segments — segmentation is a byte-level chunking, independent of where
	// higher-level BACnet tags fall.
	afterType := full[3:]
	if len(afterType) < 6 {
		t.Fatalf("test body too short to split into 3 segments: %d bytes", len(afterType))
	}
	c1 := len(afterType) / 3
	c2 := 2 * len(afterType) / 3

	serviceChoice := full[2]
	seg0Payload := append([]byte{serviceChoice}, afterType[:c1]...)
	seg1Payload := afterType[c1:c2]
	seg2Payload := afterType[c2:]

	p := &pending{ch: make(chan []byte, 1), addr: addr}
	c.mu.Lock()
	c.inflight[invokeID] = p
	c.mu.Unlock()

	segApdu := func(seq byte, payload []byte, more bool) []byte {
		ctrl := byte(PDUComplexACK | pduSegMask)
		if more {
			ctrl |= pduMORMask
		}
		out := []byte{ctrl, invokeID, seq, 0}
		return append(out, payload...)
	}

	c.handleSegment(p, invokeID, segApdu(0, seg0Payload, true))
	select {
	case <-p.ch:
		t.Fatal("response delivered before final segment arrived")
	default:
	}

	c.handleSegment(p, invokeID, segApdu(1, seg1Payload, true))
	c.handleSegment(p, invokeID, segApdu(2, seg2Payload, false))

	select {
	case resp := <-p.ch:
		results, err := parseReadPropertyMultipleACK(resp)
		if err != nil {
			t.Fatalf("parseReadPropertyMultipleACK: %v", err)
		}
		if len(results) != 1 || len(results[0].Properties) != 1 {
			t.Fatalf("unexpected results: %+v", results)
		}
		v, err := decodeValue(results[0].Properties[0].Value)
		if err != nil {
			t.Fatalf("decodeValue: %v", err)
		}
		got, ok := v.Raw.(float64)
		if !ok || got != 72.5 {
			t.Fatalf("expected 72.5, got %v", v.Raw)
		}
	default:
		t.Fatal("no response delivered after final segment")
	}
}
