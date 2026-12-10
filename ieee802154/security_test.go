package ieee802154

import (
	"bytes"
	"encoding/hex"
	"testing"
)

func seq(n int, mul, add byte) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(i)*mul + add
	}
	return b
}

// The CCM vectors come from AESCCM in the Python cryptography package, which
// follows NIST SP 800-38C.
func TestCCM(t *testing.T) {
	var key [KeySize]byte
	copy(key[:], seq(16, 1, 0xc0))
	var n [13]byte
	copy(n[:], seq(13, 1, 0xa0))
	b := NewSoftBlock(&key)
	for _, tt := range []struct {
		alen, mlen, mic int
		out             string
	}{
		{0, 0, 4, "5a493197"},
		{8, 0, 4, "5aa7ba74"},
		{0, 5, 4, "cd0b83c8de03cacd92"},
		{8, 23, 4, "cd0b83c8de676bea9969ae90d85435f7b551b5ff7d1c4323c636a9"},
		{26, 40, 4, "cd0b83c8de676bea9969ae90d85435f7b551b5ff7d1c43208c6ca089fac62a2f683103ffcd4a7f3371588d97"},
		{14, 16, 4, "cd0b83c8de676bea9969ae90d85435f7ec9e2cd6"},
		{14, 20, 8, "cd0b83c8de676bea9969ae90d85435f7b551b5ff7f10333a15a15a82"},
		{14, 20, 16, "cd0b83c8de676bea9969ae90d85435f7b551b5fff466f2856f737a28ae720ae30077428b"},
	} {
		a, m := seq(tt.alen, 7, 1), seq(tt.mlen, 13, 5)
		want, _ := hex.DecodeString(tt.out)
		c := append([]byte(nil), m...)
		mic := make([]byte, tt.mic)
		SealCCM(b, &n, a, c, mic)
		if got := append(c, mic...); !bytes.Equal(got, want) {
			t.Errorf("seal a=%d m=%d: got %x", tt.alen, tt.mlen, got)
		}
		if !OpenCCM(b, &n, a, c, mic) || !bytes.Equal(c, m) {
			t.Errorf("open a=%d m=%d failed", tt.alen, tt.mlen)
		}
		if len(a) > 0 {
			a[0] ^= 1
			if OpenCCM(b, &n, a, want[:tt.mlen], want[tt.mlen:]) {
				t.Errorf("open a=%d m=%d with changed a passed", tt.alen, tt.mlen)
			}
		}
	}
}

func TestNonce(t *testing.T) {
	n := Nonce(0x0102030405060708, 0x0a0b0c0d, 5)
	if hex.EncodeToString(n[:]) != "01020304050607080a0b0c0d05" {
		t.Fatalf("nonce %x", n)
	}
}

func TestSendSecured(t *testing.T) {
	var key [KeySize]byte
	copy(key[:], seq(16, 3, 1))
	b := NewSoftBlock(&key)
	for _, level := range []uint8{2, 5, 6, 7} {
		r := &mockRadio{}
		m := New(r, 0x1122334455667788, testConfig())
		h := Header{Type: FrameData, AckRequest: true, PANIDCompression: true, Version: Version2006,
			Dst: ShortAddress(1, 0), Src: ExtAddress(1, 0x1122334455667788),
			Security: Security{Level: level, KeyIDMode: 1, FrameCounter: 42, KeyIndex: 1}}
		if err := m.SendSecured(&h, []byte("hello thread"), b); err != nil {
			t.Fatal(err)
		}
		frame := r.sent[0]
		if encrypts(level) && bytes.Contains(frame, []byte("hello")) {
			t.Fatalf("level %d payload not encrypted % x", level, frame)
		}
		var f Frame
		if err := f.Decode(frame); err != nil {
			t.Fatal(err)
		}
		if f.Security.FrameCounter != 42 || f.Security.KeyIndex != 1 {
			t.Fatalf("security header %+v", f.Security)
		}
		if err := f.Unsecure(b, 0x1122334455667788); err != nil || string(f.Payload) != "hello thread" {
			t.Fatalf("level %d unsecure %q %v", level, f.Payload, err)
		}

		f.Decode(append([]byte(nil), r.sent[0]...))
		if err := f.Unsecure(b, 1); err != ErrMIC {
			t.Fatalf("level %d wrong source got %v", level, err)
		}
	}

	m := New(&mockRadio{}, 1, testConfig())
	h := Header{Type: FrameData, Security: Security{Level: 5}}
	if err := m.SendSecured(&h, nil, b); err != ErrSecurityLevel {
		t.Fatalf("2003 frame got %v", err)
	}
	h = Header{Type: FrameData, Version: Version2006, Security: Security{Level: 5}}
	if err := m.SendSecured(&h, make([]byte, 120), b); err != ErrFrameTooLong {
		t.Fatalf("long frame got %v", err)
	}
}
