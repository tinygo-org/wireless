package meshcore

import (
	"encoding/binary"
	"errors"

	"github.com/soypat/lcrypto/sha256"
)

var ErrPacket = errors.New("meshcore: bad packet")

// Route types, from src/Packet.h.
const (
	RouteTransportFlood  = 0
	RouteFlood           = 1
	RouteDirect          = 2
	RouteTransportDirect = 3
)

// PayloadType is the kind of payload in a packet.
type PayloadType uint8

// Payload types, from src/Packet.h.
const (
	PayloadReq       PayloadType = 0x00
	PayloadResponse  PayloadType = 0x01
	PayloadText      PayloadType = 0x02
	PayloadAck       PayloadType = 0x03
	PayloadAdvert    PayloadType = 0x04
	PayloadGroupText PayloadType = 0x05
	PayloadGroupData PayloadType = 0x06
	PayloadAnonReq   PayloadType = 0x07
	PayloadPath      PayloadType = 0x08
	PayloadTrace     PayloadType = 0x09
	PayloadMultipart PayloadType = 0x0A
	PayloadControl   PayloadType = 0x0B
	PayloadRawCustom PayloadType = 0x0F
)

const (
	MaxPathLen    = 64  // MAX_PATH_SIZE
	MaxPayloadLen = 184 // MAX_PACKET_PAYLOAD
	MaxPacketLen  = 255 // MAX_TRANS_UNIT
	HashLen       = 8   // MAX_HASH_SIZE, the packet hash for duplicates
)

// Packet is a MeshCore packet, see docs/packet_format.md.
type Packet struct {
	Route          uint8
	Type           PayloadType
	Version        uint8
	TransportCodes [2]uint16
	// PathLen holds the hop count in bits 0 to 5 and the hash size less one
	// in bits 6 and 7.
	PathLen uint8
	Path    [MaxPathLen]byte
	// Payload aliases the buffer given to Parse.
	Payload []byte
}

// pathBytes returns the length in bytes of an encoded path length, or -1 when
// it is invalid, as Packet::isValidPathLen.
func pathBytes(pathLen uint8) int {
	size := int(pathLen>>6) + 1
	n := int(pathLen&63) * size
	if size == 4 || n > MaxPathLen {
		return -1
	}
	return n
}

// encodePathLen returns the path length of n hops of hashes of size bytes.
func encodePathLen(size, n uint8) uint8 {
	return (size-1)<<6 | n&63
}

// Hops returns the number of hashes in the path.
func (p *Packet) Hops() int { return int(p.PathLen & 63) }

// HashSize returns the bytes of each hash in the path.
func (p *Packet) HashSize() int { return int(p.PathLen>>6) + 1 }

// PathBytes returns the path.
func (p *Packet) PathBytes() []byte {
	n := pathBytes(p.PathLen)
	if n < 0 {
		return nil
	}
	return p.Path[:n]
}

// IsFlood reports whether the packet is flood routed.
func (p *Packet) IsFlood() bool {
	return p.Route == RouteFlood || p.Route == RouteTransportFlood
}

func (p *Packet) hasTransportCodes() bool {
	return p.Route == RouteTransportFlood || p.Route == RouteTransportDirect
}

// Parse reads a packet from b, as Dispatcher::tryParsePacket. Payload aliases b.
func (p *Packet) Parse(b []byte) error {
	if len(b) < 2 {
		return ErrPacket
	}
	p.Route = b[0] & 3
	p.Type = PayloadType(b[0]>>2) & 0x0F
	p.Version = b[0] >> 6
	if p.Version != 0 {
		return ErrPacket
	}
	i := 1
	p.TransportCodes = [2]uint16{}
	if p.hasTransportCodes() {
		if len(b) < 6 {
			return ErrPacket
		}
		p.TransportCodes[0] = binary.LittleEndian.Uint16(b[1:])
		p.TransportCodes[1] = binary.LittleEndian.Uint16(b[3:])
		i = 5
	}
	p.PathLen = b[i]
	i++
	n := pathBytes(p.PathLen)
	if n < 0 || i+n > len(b) || len(b)-i-n > MaxPayloadLen {
		return ErrPacket
	}
	i += copy(p.Path[:], b[i:i+n])
	p.Payload = b[i:]
	return nil
}

// Append appends the packet to b, as Packet::writeTo.
func (p *Packet) Append(b []byte) []byte {
	b = append(b, p.Version<<6|byte(p.Type&0x0F)<<2|p.Route&3)
	if p.hasTransportCodes() {
		b = binary.LittleEndian.AppendUint16(b, p.TransportCodes[0])
		b = binary.LittleEndian.AppendUint16(b, p.TransportCodes[1])
	}
	b = append(b, p.PathLen)
	b = append(b, p.PathBytes()...)
	return append(b, p.Payload...)
}

// Hash returns the hash that finds duplicates, as Packet::calculatePacketHash.
func (p *Packet) Hash() [HashLen]byte {
	var d sha256.Digest
	d.Init()
	t := [2]byte{byte(p.Type)}
	d.Write(t[:1])
	if p.Type == PayloadTrace {
		// A TRACE comes back through the same nodes, so its path length counts.
		t[0] = p.PathLen
		t[1] = 0
		d.Write(t[:])
	}
	d.Write(p.Payload)
	var sum [32]byte
	d.Sum(sum[:0])
	return [HashLen]byte(sum[:HashLen])
}
