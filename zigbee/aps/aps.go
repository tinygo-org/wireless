// Package aps implements the Zigbee application support sub-layer frame
// format, Zigbee specification 05-3474-23 section 2.2.5 and 4.4.
package aps

import "errors"

var (
	ErrInvalidFrame = errors.New("zigbee: invalid APS frame")
	ErrFragmented   = errors.New("zigbee: fragmented APS frames are not supported")
)

// FrameType is the frame type subfield, section 2.2.5.1.1.1.
type FrameType uint8

const (
	FrameData    FrameType = 0
	FrameCommand FrameType = 1
	FrameAck     FrameType = 2
)

// Delivery is the delivery mode subfield, section 2.2.5.1.1.2.
type Delivery uint8

const (
	Unicast   Delivery = 0
	Broadcast Delivery = 2
	Group     Delivery = 3
)

// Profile identifiers.
const (
	ProfileZDO = 0x0000
	ProfileHA  = 0x0104
)

// Command identifiers, table 4-29.
const (
	CmdTransportKey = 0x05
	CmdUpdateDevice = 0x06
	CmdRemoveDevice = 0x07
	CmdRequestKey   = 0x08
	CmdSwitchKey    = 0x09
	CmdTunnel       = 0x0e
	CmdVerifyKey    = 0x0f
	CmdConfirmKey   = 0x10
)

// Key types of the transport key command, table 4-31.
const (
	KeyTCLink        = 0x04
	KeyStandardNwk   = 0x01
	KeyApplicationLk = 0x03
)

// Header is the APS header, section 2.2.5.1.
type Header struct {
	Type        FrameType
	Delivery    Delivery
	AckFormat   bool
	Security    bool
	AckRequest  bool
	DstEndpoint uint8
	Group       uint16
	Cluster     uint16
	Profile     uint16
	SrcEndpoint uint8
	Counter     uint8
}

func (h *Header) hasAddressing() bool {
	return h.Type == FrameData || (h.Type == FrameAck && !h.AckFormat)
}

// Len returns the encoded length.
func (h *Header) Len() int {
	n := 2
	if h.hasAddressing() {
		n += 5
		if h.Delivery == Group {
			n += 2
		} else {
			n++
		}
	}
	return n
}

// Encode writes the header and returns its length.
func (h *Header) Encode(b []byte) (int, error) {
	if len(b) < h.Len() {
		return 0, ErrInvalidFrame
	}
	b[0] = byte(h.Type&3) | byte(h.Delivery&3)<<2
	if h.AckFormat {
		b[0] |= 1 << 4
	}
	if h.Security {
		b[0] |= 1 << 5
	}
	if h.AckRequest {
		b[0] |= 1 << 6
	}
	i := 1
	if h.hasAddressing() {
		if h.Delivery == Group {
			putU16(b[i:], h.Group)
			i += 2
		} else {
			b[i] = h.DstEndpoint
			i++
		}
		putU16(b[i:], h.Cluster)
		putU16(b[i+2:], h.Profile)
		b[i+4] = h.SrcEndpoint
		i += 5
	}
	b[i] = h.Counter
	return i + 1, nil
}

// Decode reads the header and returns its length.
func (h *Header) Decode(b []byte) (int, error) {
	if len(b) < 2 {
		return 0, ErrInvalidFrame
	}
	fc := b[0]
	*h = Header{
		Type:       FrameType(fc & 3),
		Delivery:   Delivery(fc>>2) & 3,
		AckFormat:  fc&(1<<4) != 0,
		Security:   fc&(1<<5) != 0,
		AckRequest: fc&(1<<6) != 0,
	}
	if len(b) < h.Len() {
		return 0, ErrInvalidFrame
	}
	i := 1
	if h.hasAddressing() {
		if h.Delivery == Group {
			h.Group = getU16(b[i:])
			i += 2
		} else {
			h.DstEndpoint = b[i]
			i++
		}
		h.Cluster = getU16(b[i:])
		h.Profile = getU16(b[i+2:])
		h.SrcEndpoint = b[i+4]
		i += 5
	}
	h.Counter = b[i]
	i++
	if fc&(1<<7) != 0 {
		// Extended header, section 2.2.5.1.8.
		if len(b) < i+1 {
			return 0, ErrInvalidFrame
		}
		if b[i]&3 != 0 {
			return 0, ErrFragmented
		}
		i++
	}
	return i, nil
}

// TransportKey is the transport key command, section 4.4.10.2.
type TransportKey struct {
	KeyType uint8
	Key     [16]byte
	KeySeq  uint8
	Dst     uint64
	Src     uint64
}

// Decode reads the command payload after the command identifier.
func (t *TransportKey) Decode(p []byte) error {
	if len(p) < 1 {
		return ErrInvalidFrame
	}
	*t = TransportKey{KeyType: p[0]}
	p = p[1:]
	switch t.KeyType {
	case KeyStandardNwk:
		if len(p) < 33 {
			return ErrInvalidFrame
		}
		copy(t.Key[:], p)
		t.KeySeq = p[16]
		t.Dst = getU64(p[17:])
		t.Src = getU64(p[25:])
	case KeyTCLink:
		if len(p) < 32 {
			return ErrInvalidFrame
		}
		copy(t.Key[:], p)
		t.Dst = getU64(p[16:])
		t.Src = getU64(p[24:])
	default:
		return ErrInvalidFrame
	}
	return nil
}

// Encode writes the command with its identifier and returns its length.
func (t *TransportKey) Encode(b []byte) (int, error) {
	n := 34
	if t.KeyType == KeyStandardNwk {
		n++
	}
	if len(b) < n || (t.KeyType != KeyStandardNwk && t.KeyType != KeyTCLink) {
		return 0, ErrInvalidFrame
	}
	b[0], b[1] = CmdTransportKey, t.KeyType
	copy(b[2:], t.Key[:])
	i := 18
	if t.KeyType == KeyStandardNwk {
		b[i] = t.KeySeq
		i++
	}
	putU64(b[i:], t.Dst)
	putU64(b[i+8:], t.Src)
	return i + 16, nil
}

func putU16(b []byte, v uint16) {
	b[0], b[1] = byte(v), byte(v>>8)
}

func putU64(b []byte, v uint64) {
	for i := 0; i < 8; i++ {
		b[i] = byte(v >> (8 * i))
	}
}

func getU16(b []byte) uint16 {
	return uint16(b[0]) | uint16(b[1])<<8
}

func getU64(b []byte) uint64 {
	var v uint64
	for i := 7; i >= 0; i-- {
		v = v<<8 | uint64(b[i])
	}
	return v
}
