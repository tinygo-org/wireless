package nwk

import (
	"bytes"
	"testing"
)

func TestHeaderRoundTrip(t *testing.T) {
	h := Header{
		Type:          FrameData,
		Version:       ProtocolVersion,
		DiscoverRoute: 1,
		Security:      true,
		Dst:           BroadcastRxOnWhenIdle,
		Src:           0x1234,
		Radius:        DefaultRadius,
		Seq:           7,
	}
	var b [24]byte
	n, err := h.Encode(b[:])
	if err != nil {
		t.Fatal(err)
	}
	want := []byte{0x48, 0x02, 0xfd, 0xff, 0x34, 0x12, 30, 7}
	if !bytes.Equal(b[:n], want) {
		t.Fatalf("encoded % x", b[:n])
	}

	h.SrcExt = 0x1122334455667788
	h.EndDeviceInitiator = true
	n, err = h.Encode(b[:])
	if err != nil || n != 16 || b[1] != 0x32 {
		t.Fatalf("encoded % x %v", b[:n], err)
	}
	var d Header
	if m, err := d.Decode(b[:n]); err != nil || m != n || d != h {
		t.Fatalf("decoded %+v %v", d, err)
	}
	if _, err := d.Decode(b[:12]); err == nil {
		t.Fatal("cut header decoded")
	}
}

func TestDecodeSourceRoute(t *testing.T) {
	b := []byte{0x08, 0x04, 0x00, 0x00, 0x01, 0x00, 30, 1, 2, 0, 0x11, 0x11, 0x22, 0x22, 'x'}
	var h Header
	n, err := h.Decode(b)
	if err != nil || !h.SourceRoute || string(b[n:]) != "x" {
		t.Fatalf("decoded %+v %d %v", h, n, err)
	}
	if _, err := h.Decode(b[:12]); err == nil {
		t.Fatal("cut relay list decoded")
	}
	if _, err := h.Encode(make([]byte, 24)); err == nil {
		t.Fatal("source route encoded")
	}
}
