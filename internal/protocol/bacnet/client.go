package bacnet

import (
	"bas-supervisor/internal/safeguard"
	"context"
	"fmt"
	"log"
	"net"
	"sync"
	"time"
)

const (
	defaultTimeout  = 3 * time.Second
	recvBufferSize  = 4096
	responseChanBuf = 1
	// receiveErrorBackoff throttles retries after a UDP read error so a
	// persistently broken socket (NIC disabled, cable unplugged) doesn't spin
	// the receive loop at 100% CPU instead of just waiting for it to recover.
	receiveErrorBackoff = 250 * time.Millisecond
	// maxConcurrentRequestsPerNetwork bounds simultaneous in-flight requests
	// well under the 256-value invoke-ID space (a protocol-mandated 1-byte
	// field), so nextInvokeID never has to wait for an ID to free up in
	// practice — this is a backstop, not the primary throttle.
	maxConcurrentRequestsPerNetwork = 200
)

// COVNotification is received when a device pushes a change-of-value update.
type COVNotification struct {
	ProcessID  uint32
	DeviceID   ObjectID
	ObjectID   ObjectID
	TimeRemaining uint32
	Values     []COVValue
}

// COVValue holds one property value within a COV notification.
type COVValue struct {
	Property PropertyID
	Value    []byte // raw APDU value bytes (application-tagged)
}

// Routing carries optional BACnet network-layer destination specifier info.
// A non-nil Routing causes the request NPDU to include DNET/DADR so a BACnet
// router can forward the packet to a non-IP sub-network (MS/TP, Ethernet, etc.).
type Routing struct {
	DNET uint16 // destination network number
	DADR []byte // destination MAC address on that network
}

// pending tracks an outstanding confirmed request.
type pending struct {
	ch    chan []byte // receives the raw APDU response (Complex-ACK, Simple-ACK, or Error)
	addr  *net.UDPAddr
	route *Routing

	// segmentation reassembly state, used only when the response arrives as
	// a segmented Complex-ACK. segs maps sequence number -> that segment's
	// payload (apdu[4:]); nil/empty until the first segment is received.
	segs map[byte][]byte
}

// Client is a BACnet/IP client bound to a local UDP port.
// It manages the send/receive loop, invoke ID assignment, and COV dispatch.
type Client struct {
	conn    *net.UDPConn
	timeout time.Duration

	mu       sync.Mutex
	invoke   byte
	inflight map[byte]*pending
	reqSem   chan struct{} // bounds concurrent in-flight requests; see maxConcurrentRequestsPerNetwork

	covMu       sync.RWMutex
	covHandlers map[uint32]func(COVNotification) // keyed by process ID

	iamMu sync.RWMutex
	iamCh chan IAm // non-nil during active discovery

	// BBMD / foreign device registration
	bbmdMu sync.RWMutex
	bbmd   *net.UDPAddr // non-nil when registered as a foreign device

	bvlcResultMu sync.Mutex
	bvlcResultCh chan uint16 // receives BVLC-Result codes during RegisterWithBBMD

	done chan struct{}
	wg   sync.WaitGroup
}

// NewClient creates a new BACnet/IP client bound to localPort.
// Use DefaultPort (47808) unless you have a reason to use a different port.
func NewClient(localPort int) (*Client, error) {
	addr := &net.UDPAddr{Port: localPort}
	conn, err := net.ListenUDP("udp4", addr)
	if err != nil {
		return nil, fmt.Errorf("bacnet: bind UDP port %d: %w", localPort, err)
	}

	c := &Client{
		conn:        conn,
		timeout:     defaultTimeout,
		inflight:    make(map[byte]*pending),
		reqSem:      make(chan struct{}, maxConcurrentRequestsPerNetwork),
		covHandlers: make(map[uint32]func(COVNotification)),
		done:        make(chan struct{}),
	}

	c.wg.Add(1)
	go c.receiveLoop()

	return c, nil
}

// Close stops the receive loop and releases the UDP socket.
func (c *Client) Close() error {
	close(c.done)
	err := c.conn.Close()
	c.wg.Wait()
	return err
}

// SetTimeout overrides the default per-request timeout.
func (c *Client) SetTimeout(d time.Duration) { c.timeout = d }

// Send transmits a fully-built BACnet/IP packet to addr (unicast or broadcast).
func (c *Client) Send(addr *net.UDPAddr, pkt []byte) error {
	_, err := c.conn.WriteToUDP(pkt, addr)
	return err
}

// SendBroadcast transmits a broadcast packet.
// When a BBMD is registered, the packet is sent as Distribute-Broadcast-To-Network
// so the BBMD forwards it to the remote subnet. Otherwise it broadcasts locally.
func (c *Client) SendBroadcast(pkt []byte) error {
	c.bbmdMu.RLock()
	bbmd := c.bbmd
	c.bbmdMu.RUnlock()

	if bbmd != nil && len(pkt) > 4 {
		// pkt is already BVLC-wrapped; extract the NPDU+APDU payload (skip 4-byte header).
		dbtm := bvlcWrap(BVLCDistributeBroadcastToNet, pkt[4:])
		_, err := c.conn.WriteToUDP(dbtm, bbmd)
		return err
	}

	bcast := &net.UDPAddr{IP: net.IPv4bcast, Port: DefaultPort}
	_, err := c.conn.WriteToUDP(pkt, bcast)
	return err
}

// RegisterWithBBMD registers this client as a foreign device with the BBMD at addr.
// ttlSeconds is the subscription lifetime; the driver is responsible for renewal.
// On success, future SendBroadcast calls route through the BBMD automatically.
func (c *Client) RegisterWithBBMD(ctx context.Context, bbmd *net.UDPAddr, ttlSeconds uint16) error {
	ch := make(chan uint16, 1)
	c.bvlcResultMu.Lock()
	c.bvlcResultCh = ch
	c.bvlcResultMu.Unlock()
	defer func() {
		c.bvlcResultMu.Lock()
		c.bvlcResultCh = nil
		c.bvlcResultMu.Unlock()
	}()

	// Register-Foreign-Device: 0x81 0x05 len_hi len_lo ttl_hi ttl_lo (6 bytes total)
	pkt := []byte{BVLCType, BVLCRegisterForeignDevice, 0x00, 0x06, byte(ttlSeconds >> 8), byte(ttlSeconds)}
	if _, err := c.conn.WriteToUDP(pkt, bbmd); err != nil {
		return fmt.Errorf("bacnet: register foreign device: %w", err)
	}

	timeout := c.timeout
	select {
	case result := <-ch:
		if result != 0 {
			return fmt.Errorf("bacnet: BBMD rejected foreign device registration (result=0x%04X)", result)
		}
		c.bbmdMu.Lock()
		c.bbmd = bbmd
		c.bbmdMu.Unlock()
		return nil
	case <-time.After(timeout):
		return fmt.Errorf("bacnet: foreign device registration timeout (no BVLC-Result from %s)", bbmd)
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Request sends a confirmed-request APDU to addr and waits for the response.
// Returns the raw response APDU (starting from PDU type byte).
// route: pass nil for direct BACnet/IP devices; non-nil routes through a BACnet router.
func (c *Client) Request(ctx context.Context, addr *net.UDPAddr, apdu []byte, route *Routing) ([]byte, error) {
	select {
	case c.reqSem <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	defer func() { <-c.reqSem }()

	p := &pending{ch: make(chan []byte, responseChanBuf), addr: addr, route: route}
	invokeID := c.reserveInvokeID(p)

	// Patch the invoke ID into the APDU (byte 2 of a confirmed request header).
	apdu[2] = invokeID

	defer func() {
		c.mu.Lock()
		p.segs = nil // release any partial reassembly memory immediately
		delete(c.inflight, invokeID)
		c.mu.Unlock()
	}()

	var pkt []byte
	if route != nil && len(route.DADR) > 0 {
		pkt = UnicastPacketRouted(apdu, true, route.DNET, route.DADR)
	} else {
		pkt = UnicastPacket(apdu, true)
	}
	if err := c.Send(addr, pkt); err != nil {
		return nil, fmt.Errorf("bacnet: send request: %w", err)
	}

	timeout := c.timeout
	if dl, ok := ctx.Deadline(); ok {
		if remaining := time.Until(dl); remaining < timeout {
			timeout = remaining
		}
	}

	select {
	case resp := <-p.ch:
		return resp, nil
	case <-time.After(timeout):
		return nil, fmt.Errorf("bacnet: request timeout (invoke=%d)", invokeID)
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// RegisterCOVHandler registers a callback for COV notifications matching processID.
// The callback is invoked on the receive goroutine — keep it non-blocking.
func (c *Client) RegisterCOVHandler(processID uint32, fn func(COVNotification)) {
	c.covMu.Lock()
	c.covHandlers[processID] = fn
	c.covMu.Unlock()
}

// UnregisterCOVHandler removes a COV callback.
func (c *Client) UnregisterCOVHandler(processID uint32) {
	c.covMu.Lock()
	delete(c.covHandlers, processID)
	c.covMu.Unlock()
}

// ---- Internal ----

// reserveInvokeID finds an invoke ID not currently in use by an in-flight
// request and atomically registers p under it in c.inflight, all under a
// single lock acquisition — allocating the ID and registering it as separate
// locked sections would leave a window where two concurrent callers could
// both claim the same free ID before either registered it. The invoke ID
// space is a protocol-mandated single byte (256 values), so a blind
// wrapping counter also risks reusing an ID still awaiting its original
// response, silently misrouting the late reply; reqSem keeps concurrent
// in-flight requests well under 256, so the scan loop below is not expected
// to spin in practice.
func (c *Client) reserveInvokeID(p *pending) byte {
	c.mu.Lock()
	defer c.mu.Unlock()
	for {
		id := c.invoke
		c.invoke++
		if _, busy := c.inflight[id]; !busy {
			c.inflight[id] = p
			return id
		}
	}
}

func (c *Client) receiveLoop() {
	defer c.wg.Done()
	buf := make([]byte, recvBufferSize)

	var consecutiveErrs int
	for {
		n, from, err := c.conn.ReadFromUDP(buf)
		if err != nil {
			select {
			case <-c.done:
				return
			default:
			}
			consecutiveErrs++
			// Log on the first failure and then periodically, not on every
			// retry, so a persistently broken socket is visible in the logs
			// without flooding them.
			if consecutiveErrs == 1 || consecutiveErrs%50 == 0 {
				log.Printf("bacnet: UDP read error (consecutive=%d): %v", consecutiveErrs, err)
			}
			time.Sleep(receiveErrorBackoff)
			continue
		}
		consecutiveErrs = 0
		raw := make([]byte, n)
		copy(raw, buf[:n])
		safeguard.Go("bacnet.dispatch", func() { c.dispatch(raw, from) })
	}
}

func (c *Client) dispatch(raw []byte, from *net.UDPAddr) {
	if len(raw) < 4 || raw[0] != BVLCType {
		return
	}

	// Handle BVLC-level messages that carry no NPDU/APDU.
	if raw[1] == BVLCResult {
		if len(raw) >= 6 {
			result := uint16(raw[4])<<8 | uint16(raw[5])
			c.bvlcResultMu.Lock()
			ch := c.bvlcResultCh
			c.bvlcResultMu.Unlock()
			if ch != nil {
				select {
				case ch <- result:
				default:
				}
			}
		}
		return
	}

	pkt, err := ParsePacket(raw)
	if err != nil || pkt.IsNPDUOnly || len(pkt.APDU) == 0 {
		return
	}

	// For forwarded NPDUs the original device address is embedded in the BVLC header.
	// Fall back to the UDP source (direct unicast from device).
	srcAddr := pkt.OriginalSource
	if srcAddr == nil {
		srcAddr = from
	}

	apdu := pkt.APDU
	pduType := PDUType(apdu)

	switch pduType {
	case PDUComplexACK, PDUSimpleACK, PDUError, PDUReject, PDUAbort:
		if len(apdu) < 2 {
			return
		}
		invokeID := apdu[1]
		c.mu.Lock()
		p := c.inflight[invokeID]
		c.mu.Unlock()
		if p == nil {
			return
		}
		if pduType == PDUComplexACK && apdu[0]&pduSegMask != 0 {
			c.handleSegment(p, invokeID, apdu)
			return
		}
		select {
		case p.ch <- apdu:
		default:
		}

	case PDUUnconfirmedRequest:
		if len(apdu) < 2 {
			return
		}
		svc := apdu[1]
		switch svc {
		case ServiceUnconfirmedCOVNotif:
			c.handleCOV(apdu[2:])
		case ServiceIAm:
			c.iamMu.RLock()
			ch := c.iamCh
			c.iamMu.RUnlock()
			if ch != nil {
				if iam, err := parseIAm(apdu, srcAddr); err == nil {
					select {
					case ch <- iam:
					default:
					}
				}
			}
		}

	case PDUConfirmedRequest:
		if len(apdu) < 4 {
			return
		}
		invokeID := apdu[1]
		svc := apdu[3]
		if svc == ServiceConfirmedCOVNotif {
			c.handleCOV(apdu[4:])
			c.sendSimpleACK(srcAddr, invokeID, ServiceConfirmedCOVNotif)
		}
	}
}

func (c *Client) sendSimpleACK(addr *net.UDPAddr, invokeID byte, service byte) {
	apdu := []byte{PDUSimpleACK, invokeID, service}
	_ = c.Send(addr, UnicastPacket(apdu, false))
}

// handleSegment accumulates one segment of a segmented Complex-ACK response
// and, once the final segment (MOR=0) arrives, reassembles the full APDU and
// delivers it to p.ch exactly as a non-segmented Complex-ACK would be. Each
// received segment is acknowledged individually (window size 1) so the
// sender proceeds strictly sequentially.
func (c *Client) handleSegment(p *pending, invokeID byte, apdu []byte) {
	if len(apdu) < 4 {
		return
	}
	seq := apdu[2]
	payload := append([]byte(nil), apdu[4:]...)

	c.mu.Lock()
	if p.segs == nil {
		p.segs = make(map[byte][]byte)
	}
	p.segs[seq] = payload
	segs := p.segs
	c.mu.Unlock()

	c.sendSegmentACK(p.addr, invokeID, seq, 1, p.route)

	if apdu[0]&pduMORMask != 0 {
		return // more segments still to come
	}

	reassembled := make([]byte, 0, len(segs)*len(payload))
	for i := byte(0); ; i++ {
		seg, ok := segs[i]
		if !ok {
			break
		}
		reassembled = append(reassembled, seg...)
		if i == seq {
			break
		}
	}

	full := make([]byte, 0, 2+len(reassembled))
	full = append(full, PDUComplexACK, invokeID)
	full = append(full, reassembled...)

	select {
	case p.ch <- full:
	default:
	}
}

// sendSegmentACK sends a Segment-ACK-PDU acknowledging receipt of one
// segment of a Complex-ACK response. SRV=0 since we are the requesting
// device acknowledging a response segment from the responding device.
func (c *Client) sendSegmentACK(addr *net.UDPAddr, invokeID, seq, windowSize byte, route *Routing) {
	apdu := []byte{PDUSegmentACK, invokeID, seq, windowSize}
	var pkt []byte
	if route != nil && len(route.DADR) > 0 {
		pkt = UnicastPacketRouted(apdu, false, route.DNET, route.DADR)
	} else {
		pkt = UnicastPacket(apdu, false)
	}
	_ = c.Send(addr, pkt)
}

func (c *Client) handleCOV(data []byte) {
	notif, err := parseCOVNotification(data)
	if err != nil {
		return
	}

	c.covMu.RLock()
	fn := c.covHandlers[notif.ProcessID]
	c.covMu.RUnlock()

	if fn != nil {
		fn(notif)
	}
}
