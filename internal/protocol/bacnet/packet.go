package bacnet

import (
	"fmt"
	"net"
)

// ---- BVLC / NPDU builders ----

// bvlcWrap wraps an NPDU+APDU payload in a BVLC header.
func bvlcWrap(function byte, payload []byte) []byte {
	total := uint16(4 + len(payload))
	buf := make([]byte, 0, total)
	buf = append(buf, BVLCType, function, byte(total>>8), byte(total))
	return append(buf, payload...)
}

// npdu builds a minimal NPDU (no routing).
// expectingReply sets the Data-Expecting-Reply control bit.
func npdu(expectingReply bool) []byte {
	ctrl := byte(0x00)
	if expectingReply {
		ctrl = 0x04
	}
	return []byte{0x01, ctrl} // version=1, control
}

// npduRouted builds an NPDU with a destination specifier for routing through a BACnet router.
// dnet is the destination network number; dadr is the destination MAC address on that network.
func npduRouted(expectingReply bool, dnet uint16, dadr []byte) []byte {
	ctrl := byte(0x20) // bit 5: destination specifier present
	if expectingReply {
		ctrl |= 0x04 // bit 2: data-expecting-reply
	}
	out := make([]byte, 0, 2+2+1+len(dadr)+1)
	out = append(out, 0x01, ctrl)
	out = append(out, byte(dnet>>8), byte(dnet))
	out = append(out, byte(len(dadr)))
	out = append(out, dadr...)
	out = append(out, 0xFF) // hop count = 255
	return out
}

// UnicastPacket builds a complete BACnet/IP unicast packet ready to send over UDP.
func UnicastPacket(apdu []byte, expectingReply bool) []byte {
	payload := append(npdu(expectingReply), apdu...)
	return bvlcWrap(BVLCUnicast, payload)
}

// UnicastPacketRouted builds a BACnet/IP unicast packet with network-layer routing headers.
// Use this to reach devices on non-IP BACnet sub-networks (MS/TP, Ethernet, etc.) via a router.
func UnicastPacketRouted(apdu []byte, expectingReply bool, dnet uint16, dadr []byte) []byte {
	payload := append(npduRouted(expectingReply, dnet, dadr), apdu...)
	return bvlcWrap(BVLCUnicast, payload)
}

// BroadcastPacket builds a complete BACnet/IP broadcast packet.
func BroadcastPacket(apdu []byte) []byte {
	payload := append(npdu(false), apdu...)
	return bvlcWrap(BVLCBroadcast, payload)
}

// ---- APDU header builders ----

// ConfirmedReqHeader returns the 4-byte APDU header for a confirmed request.
// SA (segmented-response-accepted) is set so devices may reply with a
// segmented Complex-ACK when the response exceeds our max APDU (1476 bytes,
// code 5); we accept up to 16 segments. See client.go's segment reassembly.
func ConfirmedReqHeader(invokeID, service byte) []byte {
	return []byte{PDUConfirmedRequest | pduSAMask, (maxSegmentsAccepted16 << 4) | 0x05, invokeID, service}
}

// UnconfirmedReqHeader returns the 2-byte APDU header for an unconfirmed request.
func UnconfirmedReqHeader(service byte) []byte {
	return []byte{PDUUnconfirmedRequest, service}
}

// ---- Incoming packet parser ----

// Packet holds a parsed incoming BACnet/IP packet.
type Packet struct {
	BVLCFunction   byte
	APDU           []byte
	IsNPDUOnly     bool         // set when NPDU has no APDU (e.g. network messages)
	OriginalSource *net.UDPAddr // non-nil for BVLCForwardedNPDU; the originating device's B/IP address
}

// ParsePacket parses a raw UDP payload into a Packet.
func ParsePacket(raw []byte) (Packet, error) {
	if len(raw) < 4 {
		return Packet{}, fmt.Errorf("packet too short (%d bytes)", len(raw))
	}
	if raw[0] != BVLCType {
		return Packet{}, fmt.Errorf("not a BACnet/IP packet (type=0x%02X)", raw[0])
	}

	fn := raw[1]
	bvlcLen := int(raw[2])<<8 | int(raw[3])
	if bvlcLen != len(raw) {
		return Packet{}, fmt.Errorf("BVLC length mismatch: header=%d actual=%d", bvlcLen, len(raw))
	}

	// NPDU starts at offset 4 for Unicast/Broadcast.
	// Forwarded NPDU has an extra 6-byte B/IP address (4 IP + 2 port) before the NPDU.
	npduStart := 4
	var originalSource *net.UDPAddr
	if fn == BVLCForwardedNPDU {
		if len(raw) < 10 {
			return Packet{}, fmt.Errorf("forwarded NPDU too short")
		}
		// The 6-byte B/IP address is 4 bytes IPv4 + 2 bytes port — validate exact size.
		originalSource = &net.UDPAddr{
			IP:   net.IP(append([]byte(nil), raw[4:8]...)),
			Port: int(raw[8])<<8 | int(raw[9]),
		}
		npduStart = 10
	}

	if len(raw) <= npduStart+1 {
		return Packet{}, fmt.Errorf("missing NPDU")
	}

	npduCtrl := raw[npduStart+1]
	npduLen := 2

	// Destination specifier present
	if npduCtrl&0x20 != 0 {
		if len(raw) < npduStart+5 {
			return Packet{}, fmt.Errorf("NPDU destination specifier truncated")
		}
		macLen := int(raw[npduStart+4])
		npduLen = 5 + macLen
		// Hop count follows MAC address
		npduLen++
	}

	// Source specifier present
	if npduCtrl&0x08 != 0 {
		offset := npduStart + npduLen
		if len(raw) < offset+3 {
			return Packet{}, fmt.Errorf("NPDU source specifier truncated")
		}
		macLen := int(raw[offset+2])
		npduLen += 3 + macLen
	}

	// Bit 7 of control: 1 = network layer message, no APDU follows
	if npduCtrl&0x80 != 0 {
		return Packet{BVLCFunction: fn, IsNPDUOnly: true, OriginalSource: originalSource}, nil
	}

	apduStart := npduStart + npduLen
	if apduStart >= len(raw) {
		return Packet{}, fmt.Errorf("no APDU in packet")
	}

	return Packet{BVLCFunction: fn, APDU: raw[apduStart:], OriginalSource: originalSource}, nil
}

// PDUType returns the PDU type nibble from the first byte of an APDU.
func PDUType(apdu []byte) byte {
	if len(apdu) == 0 {
		return 0xFF
	}
	return apdu[0] & 0xF0
}
