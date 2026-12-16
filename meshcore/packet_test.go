package meshcore

import (
	"bytes"
	stdsha256 "crypto/sha256"
	"testing"
)

func TestPacketRoundTrip(t *testing.T) {
	for _, p := range []Packet{
		{Route: RouteFlood, Type: PayloadText, PathLen: 0, Payload: []byte{1, 2, 3}},
		{Route: RouteDirect, Type: PayloadAck, PathLen: encodePathLen(1, 3), Path: [MaxPathLen]byte{9, 8, 7}, Payload: []byte{4, 5, 6, 7}},
		{Route: RouteFlood, Type: PayloadAdvert, PathLen: encodePathLen(2, 2), Path: [MaxPathLen]byte{1, 2, 3, 4}, Payload: []byte{1}},
		{Route: RouteTransportFlood, Type: PayloadGroupText, TransportCodes: [2]uint16{0x1234, 0xabcd}, PathLen: encodePathLen(3, 1), Path: [MaxPathLen]byte{5, 6, 7}, Payload: []byte{1, 2}},
		{Route: RouteTransportDirect, Type: PayloadRawCustom},
	} {
		b := p.Append(nil)
		var got Packet
		if err := got.Parse(b); err != nil {
			t.Fatalf("%x: %v", b, err)
		}
		if got.Route != p.Route || got.Type != p.Type || got.TransportCodes != p.TransportCodes ||
			got.PathLen != p.PathLen || !bytes.Equal(got.PathBytes(), p.PathBytes()) || !bytes.Equal(got.Payload, p.Payload) {
			t.Errorf("%x: got %+v, want %+v", b, got, p)
		}
		if !bytes.Equal(got.Append(nil), b) {
			t.Errorf("%x: did not encode the same", b)
		}
	}
}

func TestPacketLayout(t *testing.T) {
	p := Packet{Route: RouteTransportFlood, Type: PayloadGroupText, TransportCodes: [2]uint16{0x0201, 0x0403},
		PathLen: encodePathLen(2, 1), Path: [MaxPathLen]byte{0xaa, 0xbb}, Payload: []byte{0xcc}}
	want := []byte{byte(PayloadGroupText) << 2, 1, 2, 3, 4, 0x41, 0xaa, 0xbb, 0xcc}
	if got := p.Append(nil); !bytes.Equal(got, want) {
		t.Errorf("got %x, want %x", got, want)
	}
	if p.Hops() != 1 || p.HashSize() != 2 || !p.IsFlood() {
		t.Errorf("hops %d size %d flood %v", p.Hops(), p.HashSize(), p.IsFlood())
	}
}

func TestPacketParseErrors(t *testing.T) {
	for _, b := range [][]byte{
		nil,
		{0x09},
		{0x09 | 1<<6, 0},      // payload version 2
		{0x08, 1, 2},          // transport codes cut short
		{0x09, 0xC1, 1, 2, 3}, // hash size 4 is reserved
		{0x09, 0x3F, 1, 2, 3}, // path cut short
		{0x09, 0x41 | 32, 1},  // 33 hops of 2 bytes is over 64
		append([]byte{0x09, 0}, make([]byte, MaxPayloadLen+1)...),
	} {
		var p Packet
		if p.Parse(b) == nil {
			t.Errorf("parsed %x", b)
		}
	}
}

func TestPacketHash(t *testing.T) {
	p := Packet{Route: RouteFlood, Type: PayloadText, Payload: []byte("hello")}
	sum := stdsha256.Sum256(append([]byte{byte(PayloadText)}, "hello"...))
	if got := p.Hash(); !bytes.Equal(got[:], sum[:HashLen]) {
		t.Errorf("got %x, want %x", got, sum[:HashLen])
	}
	// The path is not hashed, so a relayed copy is a duplicate.
	q := p
	q.PathLen = 2
	if q.Hash() != p.Hash() {
		t.Error("path changed the hash")
	}
	p.Type, q.Type = PayloadTrace, PayloadTrace
	sum = stdsha256.Sum256(append([]byte{byte(PayloadTrace), 2, 0}, "hello"...))
	if got := q.Hash(); !bytes.Equal(got[:], sum[:HashLen]) {
		t.Errorf("trace got %x, want %x", got, sum[:HashLen])
	}
	if q.Hash() == p.Hash() {
		t.Error("trace path length did not change the hash")
	}
}
