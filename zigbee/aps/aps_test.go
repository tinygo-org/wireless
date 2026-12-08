package aps

import (
	"bytes"
	"testing"
)

func TestDataHeader(t *testing.T) {
	h := Header{Type: FrameData, AckRequest: true, DstEndpoint: 1, Cluster: 0x0006, Profile: ProfileHA, SrcEndpoint: 1, Counter: 9}
	var b [16]byte
	n, err := h.Encode(b[:])
	if err != nil {
		t.Fatal(err)
	}
	want := []byte{0x40, 0x01, 0x06, 0x00, 0x04, 0x01, 0x01, 0x09}
	if !bytes.Equal(b[:n], want) {
		t.Fatalf("encoded % x", b[:n])
	}
	var d Header
	if m, err := d.Decode(b[:n]); err != nil || m != n || d != h {
		t.Fatalf("decoded %+v %v", d, err)
	}
}

func TestOtherHeaders(t *testing.T) {
	for _, h := range []Header{
		{Type: FrameData, Delivery: Group, Group: 0x1234, Cluster: 6, Profile: ProfileHA, SrcEndpoint: 1, Counter: 1},
		{Type: FrameCommand, Security: true, Counter: 2},
		{Type: FrameAck, DstEndpoint: 1, Cluster: 6, Profile: ProfileHA, SrcEndpoint: 1, Counter: 3},
		{Type: FrameAck, AckFormat: true, Counter: 4},
	} {
		var b [16]byte
		n, err := h.Encode(b[:])
		if err != nil || n != h.Len() {
			t.Fatalf("%+v: %d %v", h, n, err)
		}
		var d Header
		if m, err := d.Decode(b[:n]); err != nil || m != n || d != h {
			t.Errorf("decoded %+v, want %+v", d, h)
		}
	}
}

func TestExtendedHeader(t *testing.T) {
	var h Header
	if _, err := h.Decode([]byte{0x81, 0x05, 0x00}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Decode([]byte{0x81, 0x05, 0x01, 0x00}); err != ErrFragmented {
		t.Fatalf("fragment got %v", err)
	}
}

func TestTransportKey(t *testing.T) {
	tk := TransportKey{KeyType: KeyStandardNwk, KeySeq: 1, Dst: 0x1122334455667788, Src: 0x0102030405060708}
	for i := range tk.Key {
		tk.Key[i] = byte(i)
	}
	var b [40]byte
	n, err := tk.Encode(b[:])
	if err != nil || n != 35 || b[0] != CmdTransportKey || b[18] != 1 || b[19] != 0x88 {
		t.Fatalf("encoded % x %v", b[:n], err)
	}
	var d TransportKey
	if err := d.Decode(b[1:n]); err != nil || d != tk {
		t.Fatalf("decoded %+v %v", d, err)
	}
	if err := d.Decode(b[1 : n-1]); err == nil {
		t.Fatal("short command decoded")
	}

	tk = TransportKey{KeyType: KeyTCLink, Dst: 1, Src: 2}
	n, _ = tk.Encode(b[:])
	if err := d.Decode(b[1:n]); err != nil || d != tk || n != 34 {
		t.Fatalf("TC link key decoded %+v %v", d, err)
	}
}
