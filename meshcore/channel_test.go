package meshcore

import (
	"bytes"
	"testing"
)

func TestHashtagChannel(t *testing.T) {
	// Keys from docs/companion_protocol.md and the #bot key of
	// https://github.com/michaelhart/meshcore-decoder/blob/main/tests/grouptext-decryption.test.ts
	for name, key := range map[string]string{
		"#test": "9cd8fcf22a47333b591d96a2b848b73f",
		"#bot":  "eb50a1bcb3e4e5d7bf69a57c9dada211",
	} {
		c, err := NewHashtagChannel(name)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(c.secret.key[:16], unhex(key)) || c.secret.key[16] != 0 {
			t.Errorf("%s key %x, want %s", name, c.secret.key, key)
		}
	}
}

func TestNewChannel(t *testing.T) {
	if _, err := NewChannel("x", make([]byte, 24)); err != ErrKeyLen {
		t.Errorf("got %v", err)
	}
	c, err := NewChannel("x", make([]byte, 32))
	if err != nil || c.Name != "x" {
		t.Fatal(err)
	}
	if NewPublicChannel().Name != "Public" {
		t.Error("public channel name")
	}
}

// TestGroupTextCapture decodes a GroupText received on air, from
// https://github.com/michaelhart/meshcore-decoder/blob/main/tests/grouptext-decryption.test.ts
func TestGroupTextCapture(t *testing.T) {
	var p Packet
	if err := p.Parse(unhex("15833fa002860ccae0eed9ca78b9ab0775d477c1f6490a398bf4edc75240")); err != nil {
		t.Fatal(err)
	}
	if p.Type != PayloadGroupText || !p.IsFlood() || p.Hops() != 3 || p.HashSize() != 3 ||
		!bytes.Equal(p.PathBytes(), unhex("3fa002860ccae0eed9")) {
		t.Fatalf("got %+v", p)
	}
	c, _ := NewHashtagChannel("#bot")
	if p.Payload[0] != c.Hash() {
		t.Fatalf("hash %x, want %x", p.Payload[0], c.Hash())
	}
	var buf [MaxPayloadLen]byte
	plain, ok := c.secret.open(buf[:], p.Payload[1:])
	if !ok {
		t.Fatal("MAC rejected")
	}
	_, flags, text, ok := parseText(plain)
	if !ok || flags != txtPlain || string(text) != "Roy B V4: P" {
		t.Errorf("got %v %d %q", ok, flags, text)
	}
}

func TestTextRoundTrip(t *testing.T) {
	c := NewPublicChannel()
	plain := appendText(nil, 1700000000, txtPlain, "me: ", "hello")
	sealed := c.secret.seal(nil, plain)
	var buf [MaxPayloadLen]byte
	out, ok := c.secret.open(buf[:], sealed)
	if !ok {
		t.Fatal("MAC rejected")
	}
	ts, flags, text, ok := parseText(out)
	if !ok || ts != 1700000000 || flags != txtPlain || string(text) != "me: hello" {
		t.Errorf("got %v %d %d %q", ok, ts, flags, text)
	}
	if _, _, _, ok := parseText([]byte{1, 2, 3, 4}); ok {
		t.Error("parsed a short message")
	}
}
