package meshtastic

import (
	"encoding/binary"
	"errors"
)

var ErrProtobuf = errors.New("meshtastic: bad protobuf")

// Protobuf wire types, https://protobuf.dev/programming-guides/encoding/
const (
	wireVarint  = 0
	wireFixed64 = 1
	wireBytes   = 2
	wireFixed32 = 5
)

func appendVarint(b []byte, v uint64) []byte {
	for v >= 0x80 {
		b = append(b, byte(v)|0x80)
		v >>= 7
	}
	return append(b, byte(v))
}

func appendTag(b []byte, field, wire uint8) []byte {
	return appendVarint(b, uint64(field)<<3|uint64(wire))
}

func appendUint(b []byte, field uint8, v uint64) []byte {
	if v == 0 {
		return b
	}
	return appendVarint(appendTag(b, field, wireVarint), v)
}

func appendBool(b []byte, field uint8, v bool) []byte {
	if !v {
		return b
	}
	return append(appendTag(b, field, wireVarint), 1)
}

func appendFixed32(b []byte, field uint8, v uint32) []byte {
	if v == 0 {
		return b
	}
	return binary.LittleEndian.AppendUint32(appendTag(b, field, wireFixed32), v)
}

func appendBytes(b []byte, field uint8, v []byte) []byte {
	if len(v) == 0 {
		return b
	}
	b = appendVarint(appendTag(b, field, wireBytes), uint64(len(v)))
	return append(b, v...)
}

func appendString(b []byte, field uint8, v string) []byte {
	if len(v) == 0 {
		return b
	}
	b = appendVarint(appendTag(b, field, wireBytes), uint64(len(v)))
	return append(b, v...)
}

// pbReader steps through the fields of a protobuf message.
type pbReader struct {
	b     []byte
	field uint8
	wire  uint8
	val   uint64 // varint and fixed values
	bytes []byte // length delimited values, part of b
	err   error
}

func (r *pbReader) next() bool {
	if len(r.b) == 0 || r.err != nil {
		return false
	}
	tag, ok := r.varint()
	if !ok || tag>>3 == 0 || tag>>3 > 255 {
		r.err = ErrProtobuf
		return false
	}
	r.field, r.wire = uint8(tag>>3), uint8(tag&7)
	r.bytes = nil
	switch r.wire {
	case wireVarint:
		r.val, ok = r.varint()
	case wireFixed64:
		if ok = len(r.b) >= 8; ok {
			r.val = binary.LittleEndian.Uint64(r.b)
			r.b = r.b[8:]
		}
	case wireFixed32:
		if ok = len(r.b) >= 4; ok {
			r.val = uint64(binary.LittleEndian.Uint32(r.b))
			r.b = r.b[4:]
		}
	case wireBytes:
		var n uint64
		n, ok = r.varint()
		if ok = ok && n <= uint64(len(r.b)); ok {
			r.bytes = r.b[:n]
			r.b = r.b[n:]
		}
	default:
		ok = false
	}
	if !ok {
		r.err = ErrProtobuf
	}
	return ok
}

func (r *pbReader) varint() (uint64, bool) {
	var v uint64
	for i := 0; i < len(r.b) && i < 10; i++ {
		v |= uint64(r.b[i]&0x7f) << (7 * i)
		if r.b[i] < 0x80 {
			r.b = r.b[i+1:]
			return v, true
		}
	}
	return 0, false
}
