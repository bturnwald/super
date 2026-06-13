// bacnet-sim is a minimal BACnet/IP device simulator for testing bas-supervisor.
//
// It exposes seven objects on a single device and supports Who-Is/I-Am discovery,
// ReadProperty, ReadPropertyMultiple, WriteProperty, and SubscribeCOV.
//
// Recommended local setup:
//
//	bacnet-sim  -port 47808  -instance 1234        (receives discovery broadcasts)
//	supervisor  -addr :8080                         (network port = 47810 in UI to avoid conflict)
package main

import (
	"bas-supervisor/internal/protocol/bacnet"
	"context"
	"flag"
	"fmt"
	"log"
	"math"
	"net"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"
)

const simVendorID uint32 = 999

func main() {
	port := flag.Int("port", 47808, "UDP port to listen on (use 47808 to be visible via Who-Is discovery)")
	instance := flag.Uint("instance", 1234, "BACnet device instance number")
	flag.Parse()

	addr := &net.UDPAddr{Port: *port}
	conn, err := net.ListenUDP("udp4", addr)
	if err != nil {
		log.Fatalf("bind port %d: %v", *port, err)
	}
	defer conn.Close()

	sim := newSim(conn, uint32(*instance))
	log.Printf("BACnet/IP sim  port=%d  instance=%d", *port, *instance)
	log.Println("Objects:")
	for _, o := range sim.objs {
		if o.id.Type == bacnet.Device {
			log.Printf("  device:%-6d %q", o.id.Instance, o.name)
			continue
		}
		log.Printf("  %s:%-6d %q", typeName(o.id.Type), o.id.Instance, o.name)
	}
	log.Println("Ready. Connect supervisor with network port=47810 to avoid socket conflict on this machine.")

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	sim.run(ctx)
	log.Println("stopped")
}

// ---- Object model ----

type simObj struct {
	id      bacnet.ObjectID
	name    string
	units   uint32 // BACnet engineering units enum (64 = degrees-fahrenheit)
	isFloat bool   // true → use floatFn; false → use boolFn

	floatFn func(elapsed float64) float32
	boolFn  func(elapsed float64) bool

	// Priority array for commandable objects (AnalogOutput).
	// Index 0 = P1 (highest). nil = slot inactive.
	prioMu            sync.Mutex
	priorities        [16]*float32
	relinquishDefault float32
}

func (o *simObj) presentValue(elapsed float64) []byte {
	if o.isFloat {
		if o.id.Type == bacnet.AnalogOutput {
			// Commandable: return highest-active priority or relinquish default.
			o.prioMu.Lock()
			var v float32
			found := false
			for _, p := range o.priorities {
				if p != nil {
					v = *p
					found = true
					break
				}
			}
			if !found {
				v = o.relinquishDefault
			}
			o.prioMu.Unlock()
			return bacnet.AppendReal(nil, v)
		}
		return bacnet.AppendReal(nil, o.floatFn(elapsed))
	}
	return bacnet.AppendBool(nil, o.boolFn(elapsed))
}

// write applies a WriteProperty value to a commandable object at the given priority.
// priority 0 defaults to P8 (operator override).
// If valueBytes encodes Null, the slot is released (set to nil).
func (o *simObj) write(valueBytes []byte, priority uint8) bool {
	if !o.isFloat || o.id.Type != bacnet.AnalogOutput {
		return false
	}
	if priority == 0 {
		priority = 8
	}
	if priority < 1 || priority > 16 {
		return false
	}

	// Check for Null (release)
	if len(valueBytes) > 0 {
		t, err := bacnet.DecodeTag(valueBytes)
		if err == nil && !t.IsContext && !t.IsOpen && !t.IsClose && t.Number == bacnet.TagNull {
			o.prioMu.Lock()
			o.priorities[priority-1] = nil
			o.prioMu.Unlock()
			return true
		}
	}

	// Expect a REAL value
	if len(valueBytes) < 5 {
		return false
	}
	t, err := bacnet.DecodeTag(valueBytes)
	if err != nil || t.IsContext || t.IsOpen || t.IsClose || t.Number != bacnet.TagReal || t.Length != 4 {
		return false
	}
	if len(valueBytes) < t.HeaderLen+4 {
		return false
	}
	v := bacnet.DecodeReal(valueBytes[t.HeaderLen : t.HeaderLen+4])
	o.prioMu.Lock()
	vc := v
	o.priorities[priority-1] = &vc
	o.prioMu.Unlock()
	return true
}

// ---- Subscription ----

type covSub struct {
	processID  uint32
	clientAddr *net.UDPAddr
	obj        *simObj
	lastValue  []byte
}

// ---- Server ----

type sim struct {
	conn     *net.UDPConn
	instance uint32
	start    time.Time
	objs     []*simObj

	covMu sync.Mutex
	subs  map[uint32]*covSub
}

func newSim(conn *net.UDPConn, instance uint32) *sim {
	s := &sim{
		conn:     conn,
		instance: instance,
		start:    time.Now(),
		subs:     make(map[uint32]*covSub),
	}

	s.objs = []*simObj{
		{
			id:   bacnet.ObjectID{Type: bacnet.Device, Instance: instance},
			name: fmt.Sprintf("BAS-Sim-%d", instance),
		},
		// Analog Inputs
		{
			id: bacnet.ObjectID{Type: bacnet.AnalogInput, Instance: 0}, name: "Zone-Temp",
			units: 64, isFloat: true,
			floatFn: func(e float64) float32 { return float32(73.0 + 5.0*math.Sin(2*math.Pi*e/60.0)) },
		},
		{
			id: bacnet.ObjectID{Type: bacnet.AnalogInput, Instance: 1}, name: "Outside-Temp",
			units: 64, isFloat: true,
			floatFn: func(e float64) float32 { return float32(65.0 + 25.0*math.Sin(2*math.Pi*e/300.0)) },
		},
		{
			id: bacnet.ObjectID{Type: bacnet.AnalogInput, Instance: 2}, name: "Supply-Air",
			units: 64, isFloat: true,
			floatFn: func(e float64) float32 { return float32(57.5 + 7.5*math.Sin(2*math.Pi*e/30.0)) },
		},
		// Binary Inputs
		{
			id: bacnet.ObjectID{Type: bacnet.BinaryInput, Instance: 0}, name: "Occupancy",
			boolFn: func(e float64) bool { return int(e/20)%2 == 0 },
		},
		{
			id: bacnet.ObjectID{Type: bacnet.BinaryInput, Instance: 1}, name: "Fan-Status",
			boolFn: func(e float64) bool { return int(e/15)%2 == 0 },
		},
		// Analog Outputs (commandable — priority array)
		{
			id: bacnet.ObjectID{Type: bacnet.AnalogOutput, Instance: 0}, name: "Heat-SP",
			units: 64, isFloat: true,
			relinquishDefault: 70.0,
		},
		{
			id: bacnet.ObjectID{Type: bacnet.AnalogOutput, Instance: 1}, name: "Cool-SP",
			units: 64, isFloat: true,
			relinquishDefault: 74.0,
		},
	}
	return s
}

func (s *sim) find(id bacnet.ObjectID) *simObj {
	for _, o := range s.objs {
		if o.id == id {
			return o
		}
	}
	return nil
}

func (s *sim) elapsed() float64 { return time.Since(s.start).Seconds() }

// ---- Main loop ----

func (s *sim) run(ctx context.Context) {
	type pkt struct {
		raw  []byte
		from *net.UDPAddr
	}
	ch := make(chan pkt, 64)

	go func() {
		buf := make([]byte, 4096)
		for {
			s.conn.SetReadDeadline(time.Now().Add(200 * time.Millisecond))
			n, from, err := s.conn.ReadFromUDP(buf)
			if err != nil {
				select {
				case <-ctx.Done():
					return
				default:
					continue
				}
			}
			raw := make([]byte, n)
			copy(raw, buf[:n])
			select {
			case ch <- pkt{raw, from}:
			default:
			}
		}
	}()

	covTick := time.NewTicker(2 * time.Second)
	defer covTick.Stop()

	for {
		select {
		case p := <-ch:
			go s.dispatch(p.raw, p.from)
		case <-covTick.C:
			s.pushCOV()
		case <-ctx.Done():
			return
		}
	}
}

// ---- Packet dispatcher ----

func (s *sim) dispatch(raw []byte, from *net.UDPAddr) {
	pkt, err := bacnet.ParsePacket(raw)
	if err != nil || pkt.IsNPDUOnly || len(pkt.APDU) == 0 {
		return
	}
	apdu := pkt.APDU

	switch bacnet.PDUType(apdu) {
	case bacnet.PDUUnconfirmedRequest:
		if len(apdu) >= 2 && apdu[1] == bacnet.ServiceWhoIs {
			s.handleWhoIs(apdu[2:], from)
		}
	case bacnet.PDUConfirmedRequest:
		if len(apdu) < 4 {
			return
		}
		invokeID, service, body := apdu[2], apdu[3], apdu[4:]
		switch service {
		case bacnet.ServiceReadProperty:
			s.handleRP(body, invokeID, from)
		case bacnet.ServiceReadPropertyMultiple:
			s.handleRPM(body, invokeID, from)
		case bacnet.ServiceWriteProperty:
			s.handleWP(body, invokeID, from)
		case bacnet.ServiceSubscribeCOV:
			s.handleSubscribeCOV(body, invokeID, from)
		default:
			s.sendErr(from, invokeID, service, 6, 32)
		}
	}
}

// ---- Who-Is / I-Am ----

func (s *sim) handleWhoIs(body []byte, from *net.UDPAddr) {
	// Optional range check: ctx-0 low, ctx-1 high
	if len(body) >= 2 {
		t, d, n, err := bacnet.ReadTagValue(body)
		if err == nil && t.IsContext && t.Number == 0 {
			low := bacnet.DecodeUint(d)
			t2, d2, _, err2 := bacnet.ReadTagValue(body[n:])
			if err2 == nil && t2.IsContext && t2.Number == 1 {
				high := bacnet.DecodeUint(d2)
				if s.instance < low || s.instance > high {
					return
				}
			}
		}
	}

	apdu := bacnet.UnconfirmedReqHeader(bacnet.ServiceIAm)
	apdu = bacnet.AppendObjectID(apdu, bacnet.ObjectID{Type: bacnet.Device, Instance: s.instance})
	apdu = bacnet.AppendUint(apdu, 1476)       // MaxAPDU
	apdu = bacnet.AppendEnum(apdu, 0)           // segmentation-not-supported
	apdu = bacnet.AppendUint(apdu, simVendorID)

	// Respond unicast to the requester — their port is the supervisor's listening port.
	pkt := bacnet.UnicastPacket(apdu, false)
	_, _ = s.conn.WriteToUDP(pkt, from)
	log.Printf("Who-Is from %s → I-Am (instance=%d)", from, s.instance)
}

// ---- ReadProperty ----

func (s *sim) handleRP(body []byte, invokeID byte, from *net.UDPAddr) {
	pos := 0
	t, d, n, err := bacnet.ReadTagValue(body[pos:])
	if err != nil || !t.IsContext || t.Number != 0 {
		s.sendErr(from, invokeID, bacnet.ServiceReadProperty, 3, 32)
		return
	}
	obj := bacnet.DecodeObjectIDBytes(d)
	pos += n

	t, d, n, err = bacnet.ReadTagValue(body[pos:])
	if err != nil || !t.IsContext || t.Number != 1 {
		s.sendErr(from, invokeID, bacnet.ServiceReadProperty, 3, 32)
		return
	}
	propID := bacnet.PropertyID(bacnet.DecodeUint(d))
	pos += n

	o := s.find(obj)
	if o == nil {
		s.sendErr(from, invokeID, bacnet.ServiceReadProperty, 2, 31)
		return
	}

	val, ok := s.readProp(o, propID)
	if !ok {
		s.sendErr(from, invokeID, bacnet.ServiceReadProperty, 3, 32)
		return
	}

	// Complex-ACK: [0x30] [invokeID] [service] [ctx-0 obj] [ctx-1 prop] [open-3] [value] [close-3]
	resp := []byte{bacnet.PDUComplexACK, invokeID, bacnet.ServiceReadProperty}
	resp = bacnet.AppendContextObjectID(resp, 0, obj)
	resp = bacnet.AppendContextUint(resp, 1, uint32(propID))
	resp = bacnet.AppendOpenTag(resp, 3)
	resp = append(resp, val...)
	resp = bacnet.AppendCloseTag(resp, 3)

	_, _ = s.conn.WriteToUDP(bacnet.UnicastPacket(resp, false), from)
}

// ---- ReadPropertyMultiple ----

func (s *sim) handleRPM(body []byte, invokeID byte, from *net.UDPAddr) {
	resp := []byte{bacnet.PDUComplexACK, invokeID, bacnet.ServiceReadPropertyMultiple}
	pos := 0

	for pos < len(body) {
		// ctx-0: object identifier
		t, d, n, err := bacnet.ReadTagValue(body[pos:])
		if err != nil || !t.IsContext || t.Number != 0 {
			break
		}
		obj := bacnet.DecodeObjectIDBytes(d)
		pos += n

		// open-1: property list
		t, _, n, err = bacnet.ReadTagValue(body[pos:])
		if err != nil || !t.IsOpen || t.Number != 1 {
			break
		}
		pos += n

		o := s.find(obj)

		// ctx-0: object identifier in response
		resp = bacnet.AppendContextObjectID(resp, 0, obj)
		resp = bacnet.AppendOpenTag(resp, 1)

		for pos < len(body) {
			t, _, _, _ = bacnet.ReadTagValue(body[pos:])
			if t.IsClose && t.Number == 1 {
				pos++ // consume close tag
				break
			}
			t, d, n, err = bacnet.ReadTagValue(body[pos:])
			if err != nil || !t.IsContext || t.Number != 0 {
				break
			}
			propID := bacnet.PropertyID(bacnet.DecodeUint(d))
			pos += n

			resp = bacnet.AppendContextUint(resp, 2, uint32(propID))
			if o == nil {
				resp = bacnet.AppendOpenTag(resp, 5)
				resp = bacnet.AppendEnum(resp, 2)  // error-class: object
				resp = bacnet.AppendEnum(resp, 31) // error-code: unknown-object
				resp = bacnet.AppendCloseTag(resp, 5)
				continue
			}
			val, ok := s.readProp(o, propID)
			if !ok {
				resp = bacnet.AppendOpenTag(resp, 5)
				resp = bacnet.AppendEnum(resp, 3)  // error-class: property
				resp = bacnet.AppendEnum(resp, 32) // error-code: unknown-property
				resp = bacnet.AppendCloseTag(resp, 5)
				continue
			}
			resp = bacnet.AppendOpenTag(resp, 4)
			resp = append(resp, val...)
			resp = bacnet.AppendCloseTag(resp, 4)
		}

		resp = bacnet.AppendCloseTag(resp, 1)
	}

	_, _ = s.conn.WriteToUDP(bacnet.UnicastPacket(resp, false), from)
}

// ---- WriteProperty ----

func (s *sim) handleWP(body []byte, invokeID byte, from *net.UDPAddr) {
	pos := 0
	t, d, n, err := bacnet.ReadTagValue(body[pos:])
	if err != nil || !t.IsContext || t.Number != 0 {
		s.sendErr(from, invokeID, bacnet.ServiceWriteProperty, 3, 32)
		return
	}
	obj := bacnet.DecodeObjectIDBytes(d)
	pos += n

	t, d, n, err = bacnet.ReadTagValue(body[pos:])
	if err != nil || !t.IsContext || t.Number != 1 {
		s.sendErr(from, invokeID, bacnet.ServiceWriteProperty, 3, 32)
		return
	}
	propID := bacnet.PropertyID(bacnet.DecodeUint(d))
	pos += n

	// Skip optional array index (ctx-2)
	if pos < len(body) {
		t, _, n, _ = bacnet.ReadTagValue(body[pos:])
		if t.IsContext && t.Number == 2 {
			pos += n
		}
	}

	// open-3
	t, _, n, err = bacnet.ReadTagValue(body[pos:])
	if err != nil || !t.IsOpen || t.Number != 3 {
		s.sendErr(from, invokeID, bacnet.ServiceWriteProperty, 3, 32)
		return
	}
	pos += n
	valueStart := pos

	// Scan to close-3, advancing past it
	for pos < len(body) {
		t2, _, n2, _ := bacnet.ReadTagValue(body[pos:])
		if t2.IsClose && t2.Number == 3 {
			pos += n2 // consume close-3
			break
		}
		pos += n2
	}
	valueBytes := body[valueStart : pos-1] // excludes close-3

	// Extract optional priority (ctx-4)
	var priority uint8
	if pos < len(body) {
		t4, d4, _, _ := bacnet.ReadTagValue(body[pos:])
		if t4.IsContext && t4.Number == 4 {
			priority = uint8(bacnet.DecodeUint(d4))
		}
	}

	o := s.find(obj)
	if o == nil {
		s.sendErr(from, invokeID, bacnet.ServiceWriteProperty, 2, 31)
		return
	}
	if propID != bacnet.PropPresentValue {
		s.sendErr(from, invokeID, bacnet.ServiceWriteProperty, 3, 32)
		return
	}
	if !o.write(valueBytes, priority) {
		s.sendErr(from, invokeID, bacnet.ServiceWriteProperty, 3, 32)
		return
	}

	resp := []byte{bacnet.PDUSimpleACK, invokeID, bacnet.ServiceWriteProperty}
	_, _ = s.conn.WriteToUDP(bacnet.UnicastPacket(resp, false), from)
	log.Printf("WriteProperty %s:%d → %v", typeName(obj.Type), obj.Instance, valueBytes)
}

// ---- SubscribeCOV ----

func (s *sim) handleSubscribeCOV(body []byte, invokeID byte, from *net.UDPAddr) {
	pos := 0
	t, d, n, err := bacnet.ReadTagValue(body[pos:])
	if err != nil || !t.IsContext || t.Number != 0 {
		s.sendErr(from, invokeID, bacnet.ServiceSubscribeCOV, 3, 32)
		return
	}
	processID := bacnet.DecodeUint(d)
	pos += n

	t, d, n, err = bacnet.ReadTagValue(body[pos:])
	if err != nil || !t.IsContext || t.Number != 1 {
		s.sendErr(from, invokeID, bacnet.ServiceSubscribeCOV, 3, 32)
		return
	}
	obj := bacnet.DecodeObjectIDBytes(d)
	pos += n

	// If no ctx-2 follows → cancellation request
	cancel := pos >= len(body)
	if !cancel {
		t, _, _, _ = bacnet.ReadTagValue(body[pos:])
		cancel = !t.IsContext || t.Number != 2
	}

	s.covMu.Lock()
	if cancel {
		delete(s.subs, processID)
	} else {
		o := s.find(obj)
		if o != nil {
			s.subs[processID] = &covSub{
				processID:  processID,
				clientAddr: from,
				obj:        o,
			}
		}
	}
	s.covMu.Unlock()

	// Simple-ACK
	resp := []byte{bacnet.PDUSimpleACK, invokeID, bacnet.ServiceSubscribeCOV}
	_, _ = s.conn.WriteToUDP(bacnet.UnicastPacket(resp, false), from)

	// Send initial value immediately for new subscriptions
	if !cancel {
		s.covMu.Lock()
		sub := s.subs[processID]
		s.covMu.Unlock()
		if sub != nil {
			s.sendCOVNotif(sub)
		}
	}
	log.Printf("SubscribeCOV process=%d %s:%d cancel=%v from=%s",
		processID, typeName(obj.Type), obj.Instance, cancel, from)
}

// pushCOV sends COV notifications for subscriptions whose value has changed.
func (s *sim) pushCOV() {
	s.covMu.Lock()
	subs := make([]*covSub, 0, len(s.subs))
	for _, sub := range s.subs {
		subs = append(subs, sub)
	}
	s.covMu.Unlock()

	for _, sub := range subs {
		cur := sub.obj.presentValue(s.elapsed())
		changed := len(cur) != len(sub.lastValue)
		if !changed {
			for i := range cur {
				if cur[i] != sub.lastValue[i] {
					changed = true
					break
				}
			}
		}
		if changed {
			sub.lastValue = cur
			s.sendCOVNotif(sub)
		}
	}
}

func (s *sim) sendCOVNotif(sub *covSub) {
	val := sub.obj.presentValue(s.elapsed())
	apdu := bacnet.UnconfirmedReqHeader(bacnet.ServiceUnconfirmedCOVNotif)
	apdu = bacnet.AppendContextUint(apdu, 0, sub.processID)
	apdu = bacnet.AppendContextObjectID(apdu, 1, bacnet.ObjectID{Type: bacnet.Device, Instance: s.instance})
	apdu = bacnet.AppendContextObjectID(apdu, 2, sub.obj.id)
	apdu = bacnet.AppendContextUint(apdu, 3, 3600) // time remaining
	apdu = bacnet.AppendOpenTag(apdu, 4)
	apdu = bacnet.AppendContextUint(apdu, 0, uint32(bacnet.PropPresentValue))
	apdu = bacnet.AppendOpenTag(apdu, 2)
	apdu = append(apdu, val...)
	apdu = bacnet.AppendCloseTag(apdu, 2)
	apdu = bacnet.AppendCloseTag(apdu, 4)
	_, _ = s.conn.WriteToUDP(bacnet.UnicastPacket(apdu, false), sub.clientAddr)
}

// ---- Property reader ----

func (s *sim) readProp(o *simObj, prop bacnet.PropertyID) ([]byte, bool) {
	e := s.elapsed()
	switch prop {
	case bacnet.PropPresentValue:
		if o.id.Type == bacnet.Device {
			return nil, false
		}
		return o.presentValue(e), true
	case bacnet.PropObjectIdentifier:
		return bacnet.AppendObjectID(nil, o.id), true
	case bacnet.PropObjectName:
		return bacnet.AppendCharString(nil, o.name), true
	case bacnet.PropObjectType:
		return bacnet.AppendEnum(nil, uint32(o.id.Type)), true
	case bacnet.PropUnits:
		if !o.isFloat {
			return nil, false
		}
		return bacnet.AppendEnum(nil, o.units), true
	case bacnet.PropOutOfService:
		return bacnet.AppendBool(nil, false), true
	case bacnet.PropDescription:
		return bacnet.AppendCharString(nil, "BAS-Sim "+o.name), true
	case bacnet.PropModelName:
		if o.id.Type != bacnet.Device {
			return nil, false
		}
		return bacnet.AppendCharString(nil, "bas-supervisor-sim"), true
	case bacnet.PropVendorIdentifier:
		if o.id.Type != bacnet.Device {
			return nil, false
		}
		return bacnet.AppendUint(nil, simVendorID), true
	case bacnet.PropMaxAPDULength:
		if o.id.Type != bacnet.Device {
			return nil, false
		}
		return bacnet.AppendUint(nil, 1476), true
	case bacnet.PropObjectList:
		if o.id.Type != bacnet.Device {
			return nil, false
		}
		var buf []byte
		for _, obj := range s.objs {
			buf = bacnet.AppendObjectID(buf, obj.id)
		}
		return buf, true
	case bacnet.PropStatusFlags:
		// 4-bit bitstring: in-alarm=0, fault=0, overridden=0, out-of-service=0
		// TagBitStr=8, 2 bytes data: [4 unused bits] [0x00 value]
		return []byte{bacnet.TagBitStr<<4 | 2, 4, 0x00}, true
	case bacnet.PropPriorityArray:
		if o.id.Type != bacnet.AnalogOutput {
			return nil, false
		}
		o.prioMu.Lock()
		prios := o.priorities
		o.prioMu.Unlock()
		var buf []byte
		for _, p := range prios {
			if p == nil {
				buf = bacnet.AppendNull(buf)
			} else {
				buf = bacnet.AppendReal(buf, *p)
			}
		}
		return buf, true
	case bacnet.PropRelinquishDefault:
		if o.id.Type != bacnet.AnalogOutput {
			return nil, false
		}
		o.prioMu.Lock()
		rd := o.relinquishDefault
		o.prioMu.Unlock()
		return bacnet.AppendReal(nil, rd), true
	}
	return nil, false
}

// ---- Error PDU ----

func (s *sim) sendErr(to *net.UDPAddr, invokeID, service, errClass, errCode byte) {
	apdu := []byte{bacnet.PDUError, invokeID, service}
	apdu = bacnet.AppendEnum(apdu, uint32(errClass))
	apdu = bacnet.AppendEnum(apdu, uint32(errCode))
	_, _ = s.conn.WriteToUDP(bacnet.UnicastPacket(apdu, false), to)
}

// ---- Helpers ----

func typeName(t bacnet.ObjectType) string {
	switch t {
	case bacnet.AnalogInput:
		return "analog-input"
	case bacnet.AnalogOutput:
		return "analog-output"
	case bacnet.BinaryInput:
		return "binary-input"
	case bacnet.BinaryOutput:
		return "binary-output"
	case bacnet.Device:
		return "device"
	default:
		return fmt.Sprintf("type%d", t)
	}
}
