package meshcore

import (
	"bytes"
	"crypto/aes"
	"crypto/hmac"
	stdsha256 "crypto/sha256"
	"testing"
)

// refSeal is Utils::encryptThenMAC from src/Utils.cpp with the standard library.
func refSeal(key [32]byte, plain []byte) []byte {
	b, _ := aes.NewCipher(key[:16])
	padded := make([]byte, (len(plain)+15)/16*16)
	copy(padded, plain)
	ct := make([]byte, len(padded))
	for i := 0; i < len(padded); i += 16 {
		b.Encrypt(ct[i:], padded[i:i+16])
	}
	h := hmac.New(stdsha256.New, key[:])
	h.Write(ct)
	return append(h.Sum(nil)[:2], ct...)
}

func TestSealOpen(t *testing.T) {
	var s secret
	var key [32]byte
	for i := range key {
		key[i] = byte(i * 7)
	}
	if err := s.set(key[:]); err != nil {
		t.Fatal(err)
	}
	for _, n := range []int{1, 15, 16, 17, 100, 160} {
		plain := bytes.Repeat([]byte{byte(n)}, n)
		got := s.seal(nil, plain)
		if want := refSeal(key, plain); !bytes.Equal(got, want) {
			t.Fatalf("%d: got %x, want %x", n, got, want)
		}
		if len(got) != sealedLen(n) {
			t.Errorf("%d: sealed %d bytes, want %d", n, len(got), sealedLen(n))
		}
		out, ok := s.open(got[macLen:], got)
		if !ok || !bytes.Equal(out[:n], plain) || len(out) != sealedLen(n)-macLen {
			t.Fatalf("%d: open %v %x", n, ok, out)
		}
		for i := n; i < len(out); i++ {
			if out[i] != 0 {
				t.Fatalf("%d: padding %x", n, out)
			}
		}
	}
}

func TestOpenRejects(t *testing.T) {
	var s secret
	s.set([]byte("0123456789abcdef"))
	good := s.seal(nil, []byte("hello"))
	buf := make([]byte, 64)
	for i := range good {
		bad := append([]byte(nil), good...)
		bad[i] ^= 1
		if _, ok := s.open(buf, bad); ok {
			t.Errorf("opened with byte %d changed", i)
		}
	}
	for _, src := range [][]byte{nil, good[:2], good[:10], append(good, 0)} {
		if _, ok := s.open(buf, src); ok {
			t.Errorf("opened %x", src)
		}
	}
	var other secret
	other.set([]byte("0123456789abcdeF"))
	if _, ok := other.open(buf, good); ok {
		t.Error("opened with another key")
	}
}

func TestShortKeyPadding(t *testing.T) {
	// A 16 byte channel key is zero padded to 32 for the HMAC.
	var s secret
	key := []byte("0123456789abcdef")
	s.set(key)
	var full [32]byte
	copy(full[:], key)
	if got, want := s.seal(nil, []byte("x")), refSeal(full, []byte("x")); !bytes.Equal(got, want) {
		t.Errorf("got %x, want %x", got, want)
	}
}
