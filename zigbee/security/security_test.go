package security

import (
	"bytes"
	"encoding/hex"
	"testing"
)

func unhex(t *testing.T, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func seq(n int, mul, add byte) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(i)*mul + add
	}
	return b
}

// The CCM vectors come from AESCCM with a 4 byte tag in the Python
// cryptography package, which follows NIST SP 800-38C.
func TestCCM(t *testing.T) {
	var key [KeySize]byte
	copy(key[:], seq(16, 1, 0xc0))
	var n [13]byte
	copy(n[:], seq(13, 1, 0xa0))
	b := NewSoftBlock(&key)
	for _, tt := range []struct {
		alen, mlen int
		out        string
	}{
		{0, 0, "5a493197"},
		{8, 0, "5aa7ba74"},
		{0, 5, "cd0b83c8de03cacd92"},
		{8, 23, "cd0b83c8de676bea9969ae90d85435f7b551b5ff7d1c4323c636a9"},
		{26, 40, "cd0b83c8de676bea9969ae90d85435f7b551b5ff7d1c43208c6ca089fac62a2f683103ffcd4a7f3371588d97"},
		{14, 16, "cd0b83c8de676bea9969ae90d85435f7ec9e2cd6"},
	} {
		a, m := seq(tt.alen, 7, 1), seq(tt.mlen, 13, 5)
		want := unhex(t, tt.out)
		c := append([]byte(nil), m...)
		mic := make([]byte, MICLen)
		ccmSeal(b, &n, a, c, mic)
		if got := append(c, mic...); !bytes.Equal(got, want) {
			t.Errorf("seal a=%d m=%d: got %x", tt.alen, tt.mlen, got)
		}
		if !ccmOpen(b, &n, a, c, mic) || !bytes.Equal(c, m) {
			t.Errorf("open a=%d m=%d failed", tt.alen, tt.mlen)
		}
		if len(a) > 0 {
			a[0] ^= 1
			if ccmOpen(b, &n, a, want[:tt.mlen], want[tt.mlen:]) {
				t.Errorf("open a=%d m=%d with changed a passed", tt.alen, tt.mlen)
			}
		}
	}
}

// Hash and HMAC vectors from Zigbee specification annex C.5 and C.6.1.
func TestHash(t *testing.T) {
	for _, tt := range []struct {
		msg  []byte
		want string
	}{
		{[]byte{0xc0}, "ae3a102a28d43ee0d4a09e22788b206c"},
		{seq(16, 1, 0xc0), "a7977e88bc0b61e8210827109a228f2d"},
		{seq(14, 1, 0), "d2d987af392a74aa2350be20253b9e18"},
	} {
		if got := Hash(&SoftBlock{}, tt.msg); hex.EncodeToString(got[:]) != tt.want {
			t.Errorf("Hash(%x) = %x", tt.msg, got)
		}
	}
	var key [KeySize]byte
	copy(key[:], seq(16, 1, 0x40))
	if got := HMAC(&SoftBlock{}, &key, []byte{0xc0}); hex.EncodeToString(got[:]) != "4512807bf94cb3400f0e2c25fb76e999" {
		t.Errorf("HMAC = %x", got)
	}
	// A message longer than one block after the key, annex B.1.4.
	msg := seq(40, 3, 1)
	var pad [KeySize]byte
	for i := range key {
		pad[i] = key[i] ^ 0x36
	}
	inner := Hash(&SoftBlock{}, append(pad[:], msg...))
	for i := range key {
		pad[i] = key[i] ^ 0x5c
	}
	want := Hash(&SoftBlock{}, append(pad[:], inner[:]...))
	if got := HMAC(&SoftBlock{}, &key, msg); got != want {
		t.Errorf("HMAC of 40 bytes = %x, want %x", got, want)
	}
}

func TestDerivedKeys(t *testing.T) {
	ktk := KeyTransportKey(&SoftBlock{}, &DefaultTCLinkKey)
	if hex.EncodeToString(ktk[:]) != "4bab0f173e1434a2d572e1c1ef478782" {
		t.Errorf("key transport key %x", ktk)
	}
	klk := KeyLoadKey(&SoftBlock{}, &DefaultTCLinkKey)
	if hex.EncodeToString(klk[:]) != "c5a47035c332ccbf251571d8baded188" {
		t.Errorf("key load key %x", klk)
	}
}

func TestAuxHeader(t *testing.T) {
	h := AuxHeader{KeyID: KeyNetwork, ExtNonce: true, FrameCounter: 0x01020304, Source: 0x1122334455667788, KeySeq: 3}
	var b [14]byte
	n, err := h.Encode(b[:])
	if err != nil || n != 14 {
		t.Fatal(n, err)
	}
	want := unhex(t, "2804030201887766554433221103")
	if !bytes.Equal(b[:n], want) {
		t.Fatalf("encoded %x", b[:n])
	}
	var d AuxHeader
	if n, err := d.Decode(b[:]); err != nil || n != 14 || d != h {
		t.Fatalf("decoded %+v %d %v", d, n, err)
	}
	if _, err := d.Decode(b[:13]); err == nil {
		t.Fatal("short header decoded")
	}
}

func TestSealOpen(t *testing.T) {
	b := NewSoftBlock(&DefaultTCLinkKey)
	h := AuxHeader{KeyID: KeyNetwork, ExtNonce: true, FrameCounter: 7, Source: 0x1122, KeySeq: 0}
	buf := make([]byte, 64)
	copy(buf, "hdr")
	n, _ := h.Encode(buf[3:])
	payOff := 3 + n
	copy(buf[payOff:], "payload")
	frame, err := Seal(b, buf[:payOff+7], 3, payOff, h.Source)
	if err != nil {
		t.Fatal(err)
	}
	if frame[3]&7 != 0 || string(frame[payOff:payOff+7]) == "payload" {
		t.Fatalf("sealed %x", frame)
	}
	out, err := Open(b, frame, 3, payOff, h.Source)
	if err != nil || string(out[payOff:]) != "payload" {
		t.Fatalf("open %q %v", out[payOff:], err)
	}

	frame, _ = Seal(b, buf[:payOff+7], 3, payOff, h.Source)
	frame[0] ^= 1
	if _, err := Open(b, frame, 3, payOff, h.Source); err != ErrMIC {
		t.Fatalf("changed header got %v", err)
	}
	if _, err := Seal(b, buf[:payOff:payOff], 3, payOff, 1); err != ErrTooShort {
		t.Fatalf("no room for MIC got %v", err)
	}
}
