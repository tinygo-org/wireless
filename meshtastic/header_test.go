package meshtastic

import (
	"bytes"
	"testing"
)

func TestHeader(t *testing.T) {
	h := Header{
		To:        Broadcast,
		From:      0x11223344,
		ID:        0xa1b2c3d4,
		HopLimit:  2,
		HopStart:  3,
		WantAck:   true,
		Channel:   8,
		NextHop:   0,
		RelayNode: 0x44,
	}
	b := make([]byte, HeaderLen)
	h.Put(b)
	want := []byte{0xff, 0xff, 0xff, 0xff, 0x44, 0x33, 0x22, 0x11,
		0xd4, 0xc3, 0xb2, 0xa1, 0x6a, 0x08, 0x00, 0x44}
	if !bytes.Equal(b, want) {
		t.Fatalf("got %x want %x", b, want)
	}
	got, err := ParseHeader(b)
	if err != nil {
		t.Fatal(err)
	}
	if got != h {
		t.Errorf("got %+v want %+v", got, h)
	}

	h = Header{ViaMQTT: true, HopLimit: 7, HopStart: 7}
	h.Put(b)
	if b[12] != 0xf7 {
		t.Errorf("flags %x", b[12])
	}
	if got, _ = ParseHeader(b); got != h {
		t.Errorf("got %+v want %+v", got, h)
	}
	if _, err := ParseHeader(b[:15]); err != ErrShort {
		t.Errorf("got %v want ErrShort", err)
	}
}
