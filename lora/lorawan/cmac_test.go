package lorawan

import (
	"bytes"
	"encoding/hex"
	"testing"
)

func mustHex(s string) []byte {
	b, err := hex.DecodeString(s)
	if err != nil {
		panic(err)
	}
	return b
}

// RFC 4493 section 4 test vectors.
var cmacTests = []struct {
	msg string
	mac string
}{
	{"", "bb1d6929e95937287fa37d129b756746"},
	{"6bc1bee22e409f96e93d7e117393172a", "070a16b46b4d4144f79bdd9dd04a287c"},
	{"6bc1bee22e409f96e93d7e117393172aae2d8a571e03ac9c9eb76fac45af8e5130c81c46a35ce411", "dfa66747de9ae63030ca32611497c827"},
	{"6bc1bee22e409f96e93d7e117393172aae2d8a571e03ac9c9eb76fac45af8e5130c81c46a35ce411e5fbc1191a0a52eff69f2445df4f9b17ad2b417be66c3710", "51f0bebf7e3b9d92fc49741779363cfe"},
}

func newTestCmac(t testing.TB) *cmac {
	var b SoftBlock
	if err := b.SetKey(mustHex("2b7e151628aed2a6abf7158809cf4f3c")); err != nil {
		t.Fatal(err)
	}
	c := &cmac{}
	c.init(&b)
	return c
}

func TestCmac(t *testing.T) {
	c := newTestCmac(t)
	for _, tt := range cmacTests {
		msg := mustHex(tt.msg)
		c.reset()
		c.write(msg)
		if got := c.sum(); !bytes.Equal(got[:], mustHex(tt.mac)) {
			t.Errorf("cmac(%s) = %x, want %s", tt.msg, got, tt.mac)
		}

		// The same data written one byte at a time gives the same MAC.
		c.reset()
		for i := range msg {
			c.write(msg[i : i+1])
		}
		if got := c.sum(); !bytes.Equal(got[:], mustHex(tt.mac)) {
			t.Errorf("bytewise cmac(%s) = %x, want %s", tt.msg, got, tt.mac)
		}
	}
}

func TestCmacSubkeys(t *testing.T) {
	c := newTestCmac(t)
	if !bytes.Equal(c.k1[:], mustHex("fbeed618357133667c85e08f7236a8de")) {
		t.Errorf("k1 = %x", c.k1)
	}
	if !bytes.Equal(c.k2[:], mustHex("f7ddac306ae266ccf90bc11ee46d513b")) {
		t.Errorf("k2 = %x", c.k2)
	}
}

func TestCmacAllocs(t *testing.T) {
	c := newTestCmac(t)
	msg := mustHex(cmacTests[3].msg)
	n := testing.AllocsPerRun(10, func() {
		c.reset()
		c.write(msg)
		c.sum()
	})
	if n != 0 {
		t.Errorf("allocs = %v, want 0", n)
	}
}
