package meshtastic

import (
	"encoding/binary"
	"errors"
)

var ErrShort = errors.New("meshtastic: packet too short")

const (
	// HeaderLen is the length of the packet header.
	HeaderLen = 16
	// MaxPacketLen is the largest LoRa packet.
	MaxPacketLen = 255
	// MaxPayloadLen is the largest encrypted payload after the header.
	MaxPayloadLen = MaxPacketLen - HeaderLen
	// Broadcast is the destination of a packet to every node.
	Broadcast = 0xFFFFFFFF
)

// Flag bits from RadioInterface.h of the firmware.
const (
	flagHopLimit  = 0x07
	flagWantAck   = 0x08
	flagViaMQTT   = 0x10
	flagHopStart  = 0xE0
	hopStartShift = 5
)

// Header is the packet header. The layout is PacketHeader in RadioInterface.h
// of the firmware, little endian.
type Header struct {
	To        uint32
	From      uint32
	ID        uint32
	HopLimit  uint8
	HopStart  uint8
	WantAck   bool
	ViaMQTT   bool
	Channel   uint8 // channel hash
	NextHop   uint8 // last byte of the next hop node number
	RelayNode uint8 // last byte of the relaying node number
	PKI       bool  // set on receive when the payload was PKI encrypted, not sent
}

// Put writes the header to the first HeaderLen bytes of b.
func (h *Header) Put(b []byte) {
	_ = b[HeaderLen-1]
	binary.LittleEndian.PutUint32(b[0:], h.To)
	binary.LittleEndian.PutUint32(b[4:], h.From)
	binary.LittleEndian.PutUint32(b[8:], h.ID)
	f := h.HopLimit&flagHopLimit | h.HopStart<<hopStartShift&flagHopStart
	if h.WantAck {
		f |= flagWantAck
	}
	if h.ViaMQTT {
		f |= flagViaMQTT
	}
	b[12] = f
	b[13] = h.Channel
	b[14] = h.NextHop
	b[15] = h.RelayNode
}

// ParseHeader reads the header at the start of b.
func ParseHeader(b []byte) (Header, error) {
	if len(b) < HeaderLen {
		return Header{}, ErrShort
	}
	f := b[12]
	return Header{
		To:        binary.LittleEndian.Uint32(b[0:]),
		From:      binary.LittleEndian.Uint32(b[4:]),
		ID:        binary.LittleEndian.Uint32(b[8:]),
		HopLimit:  f & flagHopLimit,
		HopStart:  f & flagHopStart >> hopStartShift,
		WantAck:   f&flagWantAck != 0,
		ViaMQTT:   f&flagViaMQTT != 0,
		Channel:   b[13],
		NextHop:   b[14],
		RelayNode: b[15],
	}, nil
}
