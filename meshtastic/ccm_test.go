package meshtastic

import (
	"bytes"
	"encoding/hex"
	"testing"
)

func TestCCM(t *testing.T) {
	// Vectors from AESCCM(key, tag_length=8) in the Python cryptography package.
	tests := []struct {
		key  []byte
		n    int
		want string
	}{
		{seq(32), 1, "6cdd702e1dfc925273"},
		{seq(32), 5, "6c2567d4b2ca028294067c5cb8"},
		{seq(32), 16, "6c2567d4b2d8754c98c86793c0c2f491fd2402ee7899f065"},
		{seq(32), 40, "6c2567d4b2d8754c98c86793c0c2f4914b1c6bf9a9f949072c13caa4432a9d6b54f895e68c927de7e87c996535684e28"},
		{seq(16), 20, "997b971778a8277dba37680e0b30c65e76673ec10247574974459a70"},
	}
	var nonce [ccmNonceLen]byte
	for i := range nonce {
		nonce[i] = byte(100 + i)
	}
	for _, tt := range tests {
		var c SoftBlock
		if err := c.SetKey(tt.key); err != nil {
			t.Fatal(err)
		}
		b := seq(tt.n)
		tag := ccmSeal(&c, &nonce, b)
		if got := hex.EncodeToString(append(b, tag[:]...)); got != tt.want {
			t.Errorf("%d: got %s want %s", tt.n, got, tt.want)
		}
		if !ccmOpen(&c, &nonce, b, &tag) || !bytes.Equal(b, seq(tt.n)) {
			t.Errorf("%d: open failed", tt.n)
		}
		ccmSeal(&c, &nonce, b)
		b[0] ^= 1
		if ccmOpen(&c, &nonce, b, &tag) {
			t.Errorf("%d: opened a changed message", tt.n)
		}
	}
	var c SoftBlock
	if err := c.SetKey(make([]byte, 5)); err == nil {
		t.Error("5 byte key")
	}
}
