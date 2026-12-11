package lorawan

import (
	"bytes"
	"encoding/hex"
	"testing"
)

// FIPS-197 appendix C.1 AES-128 vector.
func TestSoftBlock(t *testing.T) {
	key, _ := hex.DecodeString("000102030405060708090a0b0c0d0e0f")
	var in, out [16]byte
	src, _ := hex.DecodeString("00112233445566778899aabbccddeeff")
	copy(in[:], src)
	want, _ := hex.DecodeString("69c4e0d86a7b0430d8cdb78070b4c55a")

	var b SoftBlock
	if err := b.SetKey(key); err != nil {
		t.Fatal(err)
	}
	b.Encrypt(&out, &in)
	if !bytes.Equal(out[:], want) {
		t.Errorf("Encrypt() = %x, want %x", out, want)
	}
	b.Encrypt(&in, &in)
	if in != out {
		t.Errorf("in place Encrypt() = %x, want %x", in, out)
	}
	if n := testing.AllocsPerRun(10, func() { b.Encrypt(&out, &in) }); n != 0 {
		t.Errorf("Encrypt() allocs = %v, want 0", n)
	}
}

func TestSoftBlockBadKey(t *testing.T) {
	var b SoftBlock
	if err := b.SetKey(make([]byte, 5)); err == nil {
		t.Error("SetKey() with 5 byte key, want error")
	}
}
