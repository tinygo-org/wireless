// Package nwk implements the Zigbee network layer frame format, Zigbee
// specification 05-3474-23 section 3.3 and 3.4.
package nwk

import "errors"

var ErrInvalidFrame = errors.New("zigbee: invalid NWK frame")

// FrameType is the frame type subfield, section 3.3.1.1.1.
type FrameType uint8

const (
	FrameData     FrameType = 0
	FrameCommand  FrameType = 1
	FrameInterPAN FrameType = 3
)

// ProtocolVersion is the Zigbee PRO protocol version, table 3-1.
const ProtocolVersion = 2

// Broadcast addresses, table 3-69.
const (
	BroadcastAll          = 0xffff
	BroadcastRxOnWhenIdle = 0xfffd
	BroadcastRouters      = 0xfffc
	Coordinator           = 0x0000
)

// DefaultRadius is twice nwkMaxDepth of the Zigbee PRO stack profile, table D.1.
const DefaultRadius = 30

// Command identifiers, table 3-40.
const (
	CmdRouteRequest       = 0x01
	CmdRouteReply         = 0x02
	CmdNetworkStatus      = 0x03
	CmdLeave              = 0x04
	CmdRouteRecord        = 0x05
	CmdRejoinRequest      = 0x06
	CmdRejoinResponse     = 0x07
	CmdLinkStatus         = 0x08
	CmdNetworkReport      = 0x09
	CmdNetworkUpdate      = 0x0a
	CmdEndDeviceTimeout   = 0x0b
	CmdEndDeviceTimeoutRs = 0x0c
)

// Header is the NWK header, section 3.3.1.
type Header struct {
	Type               FrameType
	Version            uint8
	DiscoverRoute      uint8
	Multicast          bool
	Security           bool
	SourceRoute        bool
	EndDeviceInitiator bool
	Dst                uint16
	Src                uint16
	Radius             uint8
	Seq                uint8
	// DstExt and SrcExt are present when not zero.
	DstExt uint64
	SrcExt uint64
}

// Len returns the encoded length. Encode does not write multicast or source
// route fields.
func (h *Header) Len() int {
	n := 8
	if h.DstExt != 0 {
		n += 8
	}
	if h.SrcExt != 0 {
		n += 8
	}
	return n
}

// Encode writes the header and returns its length.
func (h *Header) Encode(b []byte) (int, error) {
	if h.Multicast || h.SourceRoute || len(b) < h.Len() {
		return 0, ErrInvalidFrame
	}
	fc := uint16(h.Type&3) | uint16(h.Version&0xf)<<2 | uint16(h.DiscoverRoute&3)<<6
	if h.Security {
		fc |= 1 << 9
	}
	if h.DstExt != 0 {
		fc |= 1 << 11
	}
	if h.SrcExt != 0 {
		fc |= 1 << 12
	}
	if h.EndDeviceInitiator {
		fc |= 1 << 13
	}
	putU16(b, fc)
	putU16(b[2:], h.Dst)
	putU16(b[4:], h.Src)
	b[6], b[7] = h.Radius, h.Seq
	i := 8
	if h.DstExt != 0 {
		putU64(b[i:], h.DstExt)
		i += 8
	}
	if h.SrcExt != 0 {
		putU64(b[i:], h.SrcExt)
		i += 8
	}
	return i, nil
}

// Decode reads the header and returns its length. It skips multicast control
// and source route fields.
func (h *Header) Decode(b []byte) (int, error) {
	if len(b) < 8 {
		return 0, ErrInvalidFrame
	}
	fc := getU16(b)
	*h = Header{
		Type:               FrameType(fc & 3),
		Version:            uint8(fc>>2) & 0xf,
		DiscoverRoute:      uint8(fc>>6) & 3,
		Multicast:          fc&(1<<8) != 0,
		Security:           fc&(1<<9) != 0,
		SourceRoute:        fc&(1<<10) != 0,
		EndDeviceInitiator: fc&(1<<13) != 0,
		Dst:                getU16(b[2:]),
		Src:                getU16(b[4:]),
		Radius:             b[6],
		Seq:                b[7],
	}
	i := 8
	if fc&(1<<11) != 0 {
		if len(b) < i+8 {
			return 0, ErrInvalidFrame
		}
		h.DstExt = getU64(b[i:])
		i += 8
	}
	if fc&(1<<12) != 0 {
		if len(b) < i+8 {
			return 0, ErrInvalidFrame
		}
		h.SrcExt = getU64(b[i:])
		i += 8
	}
	if h.Multicast {
		i++
	}
	if h.SourceRoute {
		// Relay count, relay index and the relay list, section 3.3.1.9.
		if len(b) < i+2 {
			return 0, ErrInvalidFrame
		}
		i += 2 + 2*int(b[i])
	}
	if len(b) < i {
		return 0, ErrInvalidFrame
	}
	return i, nil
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
