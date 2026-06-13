package bacnet

import (
	"encoding/binary"
	"fmt"
	"math"
)

// ObjectID is a BACnet object identifier.
// The 32-bit wire form packs ObjectType into upper 10 bits and instance into lower 22.
type ObjectID struct {
	Type     ObjectType
	Instance uint32
}

func (o ObjectID) Encode() uint32 {
	return (uint32(o.Type) << 22) | (o.Instance & 0x3FFFFF)
}

func DecodeObjectID(v uint32) ObjectID {
	return ObjectID{
		Type:     ObjectType(v >> 22),
		Instance: v & 0x3FFFFF,
	}
}

// ---- Tag header helpers ----

// tagByte builds a single tag header byte.
func tagByte(tagNum, class, lvt byte) byte {
	return (tagNum << 4) | (class << 3) | (lvt & 0x07)
}

// appendTagHeader writes the tag+length header with extended-length support.
// isContext=true for context tags, false for application tags.
// lvt: 0-4 = direct length, 5 = extended length follows, 6 = opening, 7 = closing.
func appendTagHeader(buf []byte, tagNum byte, isContext bool, dataLen int) []byte {
	var class byte
	if isContext {
		class = 1
	}

	var lvt byte
	switch {
	case dataLen <= 4:
		lvt = byte(dataLen)
	default:
		lvt = 5 // extended length
	}

	if tagNum <= 14 {
		buf = append(buf, tagByte(tagNum, class, lvt))
	} else {
		// Extended tag number
		buf = append(buf, tagByte(15, class, lvt), tagNum)
	}

	if lvt == 5 {
		switch {
		case dataLen <= 253:
			buf = append(buf, byte(dataLen))
		case dataLen <= 0xFFFF:
			buf = append(buf, 254, byte(dataLen>>8), byte(dataLen))
		default:
			buf = append(buf, 255, byte(dataLen>>24), byte(dataLen>>16), byte(dataLen>>8), byte(dataLen))
		}
	}
	return buf
}

// AppendOpenTag appends a context opening tag.
func AppendOpenTag(buf []byte, tagNum byte) []byte {
	return append(buf, tagByte(tagNum, 1, 6))
}

// AppendCloseTag appends a context closing tag.
func AppendCloseTag(buf []byte, tagNum byte) []byte {
	return append(buf, tagByte(tagNum, 1, 7))
}

// ---- Application-tagged encoders ----

func AppendNull(buf []byte) []byte {
	return append(buf, tagByte(TagNull, 0, 0))
}

// AppendBool encodes an application-tagged boolean.
// BACnet boolean is special: the LVT field itself carries the value.
func AppendBool(buf []byte, v bool) []byte {
	var val byte
	if v {
		val = 1
	}
	return append(buf, tagByte(TagBoolean, 0, val))
}

func AppendUint(buf []byte, v uint32) []byte {
	switch {
	case v <= 0xFF:
		return append(buf, tagByte(TagUnsigned, 0, 1), byte(v))
	case v <= 0xFFFF:
		return append(buf, tagByte(TagUnsigned, 0, 2), byte(v>>8), byte(v))
	case v <= 0xFFFFFF:
		return append(buf, tagByte(TagUnsigned, 0, 3), byte(v>>16), byte(v>>8), byte(v))
	default:
		return append(buf, tagByte(TagUnsigned, 0, 4), byte(v>>24), byte(v>>16), byte(v>>8), byte(v))
	}
}

func AppendEnum(buf []byte, v uint32) []byte {
	switch {
	case v <= 0xFF:
		return append(buf, tagByte(TagEnum, 0, 1), byte(v))
	case v <= 0xFFFF:
		return append(buf, tagByte(TagEnum, 0, 2), byte(v>>8), byte(v))
	default:
		return append(buf, tagByte(TagEnum, 0, 4), byte(v>>24), byte(v>>16), byte(v>>8), byte(v))
	}
}

func AppendReal(buf []byte, v float32) []byte {
	b := [4]byte{}
	binary.BigEndian.PutUint32(b[:], math.Float32bits(v))
	return append(append(buf, tagByte(TagReal, 0, 4)), b[:]...)
}

func AppendDouble(buf []byte, v float64) []byte {
	b := [8]byte{}
	binary.BigEndian.PutUint64(b[:], math.Float64bits(v))
	buf = appendTagHeader(buf, TagDouble, false, 8)
	return append(buf, b[:]...)
}

func AppendObjectID(buf []byte, id ObjectID) []byte {
	v := id.Encode()
	return append(buf,
		tagByte(TagObjectID, 0, 4),
		byte(v>>24), byte(v>>16), byte(v>>8), byte(v),
	)
}

func AppendCharString(buf []byte, s string) []byte {
	// BACnet char string: 1 byte encoding (0=UTF-8) + string bytes
	data := make([]byte, 1+len(s))
	data[0] = 0 // UTF-8
	copy(data[1:], s)
	buf = appendTagHeader(buf, TagCharStr, false, len(data))
	return append(buf, data...)
}

// ---- Context-tagged encoders ----

func AppendContextUint(buf []byte, tagNum byte, v uint32) []byte {
	switch {
	case v <= 0xFF:
		return append(buf, tagByte(tagNum, 1, 1), byte(v))
	case v <= 0xFFFF:
		return append(buf, tagByte(tagNum, 1, 2), byte(v>>8), byte(v))
	case v <= 0xFFFFFF:
		return append(buf, tagByte(tagNum, 1, 3), byte(v>>16), byte(v>>8), byte(v))
	default:
		return append(buf, tagByte(tagNum, 1, 4), byte(v>>24), byte(v>>16), byte(v>>8), byte(v))
	}
}

func AppendContextObjectID(buf []byte, tagNum byte, id ObjectID) []byte {
	v := id.Encode()
	return append(buf,
		tagByte(tagNum, 1, 4),
		byte(v>>24), byte(v>>16), byte(v>>8), byte(v),
	)
}

func AppendContextBool(buf []byte, tagNum byte, v bool) []byte {
	var val byte
	if v {
		val = 1
	}
	// Context boolean: 1 byte of data (not LVT trick — that's application only)
	return append(buf, tagByte(tagNum, 1, 1), val)
}

// ---- Decoder ----

// Tag holds a decoded tag header.
type Tag struct {
	Number    byte
	IsContext bool
	IsOpen    bool
	IsClose   bool
	Length    int  // data bytes following; -1 for open/close tags
	HeaderLen int  // bytes consumed by this header
	RawLVT    byte // raw LVT bits from tag byte — carries the boolean value for TagBoolean
}

// DecodeTag decodes the tag header at buf[0], handling extended tags and lengths.
func DecodeTag(buf []byte) (Tag, error) {
	if len(buf) == 0 {
		return Tag{}, fmt.Errorf("empty buffer")
	}

	b := buf[0]
	n := 1
	rawNum := b >> 4
	isCtx := (b>>3)&1 == 1
	lvt := b & 0x07

	var tagNum byte
	if rawNum == 15 {
		if len(buf) < 2 {
			return Tag{}, fmt.Errorf("extended tag truncated")
		}
		tagNum = buf[1]
		n = 2
	} else {
		tagNum = rawNum
	}

	// Opening / closing tags
	if isCtx && lvt == 6 {
		return Tag{Number: tagNum, IsContext: true, IsOpen: true, Length: -1, HeaderLen: n}, nil
	}
	if isCtx && lvt == 7 {
		return Tag{Number: tagNum, IsContext: true, IsClose: true, Length: -1, HeaderLen: n}, nil
	}

	// Boolean application tag: LVT is the value, not a length
	if !isCtx && tagNum == TagBoolean {
		return Tag{Number: tagNum, IsContext: false, Length: 0, HeaderLen: n, RawLVT: lvt}, nil
	}

	// Decode length
	var dataLen int
	if lvt <= 4 {
		dataLen = int(lvt)
	} else { // extended length
		if len(buf) <= n {
			return Tag{}, fmt.Errorf("extended length truncated")
		}
		ext := buf[n]
		n++
		switch {
		case ext <= 253:
			dataLen = int(ext)
		case ext == 254:
			if len(buf) < n+2 {
				return Tag{}, fmt.Errorf("extended length (16) truncated")
			}
			dataLen = int(binary.BigEndian.Uint16(buf[n : n+2]))
			n += 2
		default: // 255
			if len(buf) < n+4 {
				return Tag{}, fmt.Errorf("extended length (32) truncated")
			}
			dataLen = int(binary.BigEndian.Uint32(buf[n : n+4]))
			n += 4
		}
	}

	return Tag{Number: tagNum, IsContext: isCtx, Length: dataLen, HeaderLen: n}, nil
}

// DecodeUint decodes an unsigned integer from raw value bytes (no tag header).
func DecodeUint(data []byte) uint32 {
	var v uint32
	for _, b := range data {
		v = (v << 8) | uint32(b)
	}
	return v
}

// DecodeReal decodes a float32 from 4 raw bytes.
func DecodeReal(data []byte) float32 {
	return math.Float32frombits(binary.BigEndian.Uint32(data))
}

// DecodeDouble decodes a float64 from 8 raw bytes.
func DecodeDouble(data []byte) float64 {
	return math.Float64frombits(binary.BigEndian.Uint64(data))
}

// DecodeObjectIDBytes decodes an ObjectID from 4 raw bytes.
func DecodeObjectIDBytes(data []byte) ObjectID {
	return DecodeObjectID(binary.BigEndian.Uint32(data))
}

// DecodeCharString decodes a BACnet character string from raw bytes (encoding byte + chars).
func DecodeCharString(data []byte) string {
	if len(data) < 1 {
		return ""
	}
	// data[0] is encoding byte (0 = UTF-8); we treat everything as UTF-8
	return string(data[1:])
}

// ReadTagValue reads a tag and its data from buf, returning the Tag, the raw data bytes,
// and the total bytes consumed (header + data).
func ReadTagValue(buf []byte) (Tag, []byte, int, error) {
	t, err := DecodeTag(buf)
	if err != nil {
		return Tag{}, nil, 0, err
	}
	if t.IsOpen || t.IsClose {
		return t, nil, t.HeaderLen, nil
	}
	end := t.HeaderLen + t.Length
	if len(buf) < end {
		return Tag{}, nil, 0, fmt.Errorf("buffer too short for tag data")
	}
	return t, buf[t.HeaderLen:end], end, nil
}
