package ieee802154

import (
	"bytes"
	"testing"
)

const testExt = 0x8877665544332211

func encode(t *testing.T, h *Header, payload []byte) []byte {
	t.Helper()
	var b [MaxFrame]byte
	n, err := EncodeFrame(b[:], h, payload)
	if err != nil {
		t.Fatal(err)
	}
	return b[:n]
}

func TestBeaconRequestEncode(t *testing.T) {
	h := Header{Type: FrameCommand, Seq: 5, Dst: ShortAddress(BroadcastPANID, BroadcastShort)}
	got := encode(t, &h, []byte{byte(CmdBeaconRequest)})
	want := []byte{0x03, 0x08, 0x05, 0xff, 0xff, 0xff, 0xff, 0x07}
	if !bytes.Equal(got, want) {
		t.Fatalf("got % x, want % x", got, want)
	}
}

func TestAssociationRequestEncode(t *testing.T) {
	h := Header{
		Type:       FrameCommand,
		AckRequest: true,
		Seq:        9,
		Dst:        ShortAddress(0x1234, 0x0000),
		Src:        ExtAddress(BroadcastPANID, testExt),
	}
	got := encode(t, &h, []byte{0x01, 0x8e})
	want := []byte{0x23, 0xc8, 0x09, 0x34, 0x12, 0x00, 0x00, 0xff, 0xff,
		0x11, 0x22, 0x33, 0x44, 0x55, 0x66, 0x77, 0x88, 0x01, 0x8e}
	if !bytes.Equal(got, want) {
		t.Fatalf("got % x, want % x", got, want)
	}

	var f Frame
	if err := f.Decode(got); err != nil {
		t.Fatal(err)
	}
	if f.Src != h.Src || f.Dst != h.Dst || !f.AckRequest || !bytes.Equal(f.Payload, []byte{0x01, 0x8e}) {
		t.Fatalf("decoded %+v", f)
	}
}

// A beacon from a Zigbee coordinator with the Zigbee beacon payload from
// Zigbee specification 05-3474 section 3.6.7.
var zigbeeBeacon = []byte{
	0x00, 0x80, 0x2a, 0x34, 0x12, 0x00, 0x00,
	0xff, 0xcf, 0x00, 0x00,
	0x00, 0x22, 0x84, 0xdd, 0xcc, 0xbb, 0xaa, 0x99, 0x88, 0x77, 0x66, 0xff, 0xff, 0xff, 0x00,
}

func TestDecodeZigbeeBeacon(t *testing.T) {
	var f Frame
	if err := f.Decode(zigbeeBeacon); err != nil {
		t.Fatal(err)
	}
	if f.Type != FrameBeacon || f.Seq != 0x2a || f.Src != ShortAddress(0x1234, 0) || f.Dst.Mode != AddrNone {
		t.Fatalf("header %+v", f.Header)
	}
	sf, payload, err := DecodeBeacon(f.Payload)
	if err != nil {
		t.Fatal(err)
	}
	want := Superframe{BeaconOrder: 15, SuperframeOrder: 15, FinalCAPSlot: 15, PANCoordinator: true, AssociationPermit: true}
	if sf != want {
		t.Fatalf("superframe %+v", sf)
	}
	if len(payload) != 15 || payload[0] != 0 || payload[1] != 0x22 {
		t.Fatalf("payload % x", payload)
	}

	var b [MaxFrame]byte
	n, err := EncodeBeacon(b[:], sf, payload)
	if err != nil || !bytes.Equal(b[:n], f.Payload) {
		t.Fatalf("encode beacon % x, %v", b[:n], err)
	}
}

func TestDecodeBeaconGTSAndPending(t *testing.T) {
	p := []byte{
		0xff, 0xcf,
		0x01, 0x00, 0x01, 0x02, 0x03,
		0x11, 0x01, 0x02, 1, 2, 3, 4, 5, 6, 7, 8,
		'z', 'b',
	}
	_, payload, err := DecodeBeacon(p)
	if err != nil || string(payload) != "zb" {
		t.Fatalf("got %q %v", payload, err)
	}
	for _, n := range []int{3, 6, 10} {
		if _, _, err := DecodeBeacon(p[:n]); err == nil {
			t.Errorf("beacon cut to %d bytes decoded", n)
		}
	}
}

func TestPANIDPresence(t *testing.T) {
	short, ext, none := ShortAddress(1, 2), ExtAddress(1, testExt), Address{}
	tests := []struct {
		version  FrameVersion
		dst, src Address
		comp     bool
		dp, sp   bool
	}{
		{Version2006, short, short, false, true, true},
		{Version2006, short, short, true, true, false},
		{Version2006, short, none, false, true, false},
		{Version2006, none, ext, false, false, true},
		{Version2015, none, none, false, false, false},
		{Version2015, none, none, true, true, false},
		{Version2015, short, none, false, true, false},
		{Version2015, short, none, true, false, false},
		{Version2015, none, ext, false, false, true},
		{Version2015, none, ext, true, false, false},
		{Version2015, ext, ext, false, true, false},
		{Version2015, ext, ext, true, false, false},
		{Version2015, short, ext, false, true, true},
		{Version2015, short, ext, true, true, false},
	}
	for i, tt := range tests {
		h := Header{Type: FrameData, Version: tt.version, Dst: tt.dst, Src: tt.src, PANIDCompression: tt.comp}
		dp, sp := h.panIDs()
		if dp != tt.dp || sp != tt.sp {
			t.Errorf("case %d: got %v %v, want %v %v", i, dp, sp, tt.dp, tt.sp)
		}
		b := encode(t, &h, []byte{0xaa})
		var f Frame
		if err := f.Decode(b); err != nil {
			t.Fatalf("case %d: %v", i, err)
		}
		if f.Dst.Mode != tt.dst.Mode || f.Src.Mode != tt.src.Mode || f.Dst.Short != tt.dst.Short ||
			f.Src.Ext != tt.src.Ext || !bytes.Equal(f.Payload, []byte{0xaa}) {
			t.Errorf("case %d: decoded %+v", i, f)
		}
	}
}

func TestSecurityHeader(t *testing.T) {
	h := Header{
		Type:            FrameData,
		SecurityEnabled: true,
		Version:         Version2006,
		Seq:             1,
		Dst:             ShortAddress(0x1234, 2),
		Src:             ShortAddress(0x1234, 1),
		Security:        Security{Level: 5, KeyIDMode: 1, FrameCounter: 0x01020304, KeyIndex: 2},
	}
	h.PANIDCompression = true
	b := encode(t, &h, nil)
	if want := []byte{0x0d, 0x04, 0x03, 0x02, 0x01, 0x02}; !bytes.Equal(b[len(b)-6:], want) {
		t.Fatalf("security header % x", b[len(b)-6:])
	}
	var f Frame
	if err := f.Decode(b); err != nil {
		t.Fatal(err)
	}
	if f.Security != h.Security || len(f.Payload) != 0 {
		t.Fatalf("decoded %+v", f.Security)
	}

	h.Security = Security{Level: 5, KeyIDMode: 3, KeySource: testExt, KeyIndex: 7}
	b = encode(t, &h, []byte{1})
	if err := f.Decode(b); err != nil || f.Security != h.Security {
		t.Fatalf("key ID mode 3 decoded %+v, %v", f.Security, err)
	}
	if err := f.Decode(b[:len(b)-3]); err == nil {
		t.Fatal("cut security header decoded")
	}
}

func TestHeaderIEs(t *testing.T) {
	b := []byte{
		0x41, 0xaa, 0x01, 0x34, 0x12, 0x02, 0x00, 0x01, 0x00,
		0x04, 0x0d, 0x10, 0x20, 0x30, 0x40,
		0x00, 0x3f,
		'h', 'i',
	}
	var f Frame
	if err := f.Decode(b); err != nil {
		t.Fatal(err)
	}
	if !f.IEPresent || f.Version != Version2015 || len(f.HeaderIEs) != 8 || string(f.Payload) != "hi" {
		t.Fatalf("decoded %+v", f)
	}
	if err := f.Decode(b[:12]); err == nil {
		t.Fatal("cut header IE decoded")
	}
}

func TestDecodeErrors(t *testing.T) {
	var f Frame
	for _, b := range [][]byte{
		{},
		{0x01},
		{0x41, 0x88, 0x01, 0x34},
		{0x01, 0x04, 0x01},
		{0x01, 0x30, 0x01},
	} {
		if err := f.Decode(b); err == nil {
			t.Errorf("% x decoded", b)
		}
	}
}

func TestEncodeErrors(t *testing.T) {
	var b [MaxFrame]byte
	h := Header{Type: FrameData, Dst: ShortAddress(1, 2)}
	if _, err := EncodeFrame(b[:], &h, make([]byte, MaxFrame)); err != ErrFrameTooLong {
		t.Errorf("long frame: %v", err)
	}
	if _, err := EncodeFrame(b[:4], &h, nil); err != ErrShortBuffer {
		t.Errorf("short buffer: %v", err)
	}
	h.NoSequence = true
	if _, err := EncodeFrame(b[:], &h, nil); err != ErrFrameVersion {
		t.Errorf("no sequence in 2003 frame: %v", err)
	}
	h = Header{Dst: Address{Mode: 1}}
	if _, err := EncodeFrame(b[:], &h, nil); err != ErrAddressMode {
		t.Errorf("address mode 1: %v", err)
	}
}

func TestDecodeAssociationResponse(t *testing.T) {
	short, status, err := DecodeAssociationResponse([]byte{0x02, 0x34, 0x12, 0x00})
	if err != nil || short != 0x1234 || status != AssocSuccess {
		t.Fatalf("got %x %v %v", short, status, err)
	}
	if _, _, err := DecodeAssociationResponse([]byte{0x04, 0, 0, 0}); err == nil {
		t.Fatal("data request decoded as association response")
	}
}
