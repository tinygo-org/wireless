package meshtastic

import (
	"bytes"
	"encoding/hex"
	"testing"
)

func TestChannelHash(t *testing.T) {
	// LongFast with the default key has hash 8 in the firmware and on MQTT.
	c, err := NewChannel("LongFast", DefaultPSK)
	if err != nil {
		t.Fatal(err)
	}
	if c.Hash() != 8 {
		t.Errorf("got %d want 8", c.Hash())
	}
	if !c.Encrypted() {
		t.Error("not encrypted")
	}
}

func TestChannelKeys(t *testing.T) {
	c, _ := NewChannel("x", []byte{2})
	if c.key[15] != defaultKey[15]+1 || c.n != 16 {
		t.Errorf("short PSK 2: %x", c.key[:c.n])
	}
	for _, psk := range [][]byte{nil, {0}} {
		c, _ = NewChannel("x", psk)
		if c.Encrypted() || c.Hash() != 'x' {
			t.Errorf("PSK %v: encrypted %v hash %d", psk, c.Encrypted(), c.Hash())
		}
		b := []byte{1, 2}
		c.Crypt(1, 2, b)
		if b[0] != 1 || b[1] != 2 {
			t.Error("plaintext changed")
		}
	}
	if c, _ = NewChannel("x", make([]byte, 5)); c.n != 16 {
		t.Errorf("5 byte PSK: %d", c.n)
	}
	if c, _ = NewChannel("x", make([]byte, 20)); c.n != 32 {
		t.Errorf("20 byte PSK: %d", c.n)
	}
	if _, err := NewChannel("x", make([]byte, 33)); err != ErrKey {
		t.Errorf("got %v want ErrKey", err)
	}
}

func TestCrypt(t *testing.T) {
	// Vectors from AES CTR in the Python cryptography package with nonce
	// struct.pack('<QI', id, from) + 4 zero bytes.
	tests := []struct {
		psk  []byte
		want string
	}{
		{DefaultPSK, "a3a2399282716f39a1dd9a095bc7fd85ea119ef6ac5379af3a70a40f4d1b0ec14e6e2309499b918a"},
		{seq(32), "016ae625fec2edea20993862dca4c5ab9bd6dfc2cca940e537c3cad17095c3160eaa0cc81545e7e5"},
	}
	for _, tt := range tests {
		c, _ := NewChannel("LongFast", tt.psk)
		b := seq(40)
		c.Crypt(0xdeadbeef, 0x12345678, b)
		if got := hex.EncodeToString(b); got != tt.want {
			t.Errorf("got %s want %s", got, tt.want)
		}
		c.Crypt(0xdeadbeef, 0x12345678, b)
		if !bytes.Equal(b, seq(40)) {
			t.Error("decrypt")
		}
	}
}

func seq(n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(i)
	}
	return b
}
