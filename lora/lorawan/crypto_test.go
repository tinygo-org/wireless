package lorawan

import (
	"bytes"
	"testing"
)

var (
	testNwkSKey = [16]byte(mustHex("44024241ed4ce9a68c6a8bc055233fd3"))
	testAppSKey = [16]byte(mustHex("ec925802ae430ca77fd3dd73cb2cc588"))
)

func testKey(t testing.TB, key [16]byte) *cipherKey {
	k := &cipherKey{}
	if err := k.set(&key); err != nil {
		t.Fatal(err)
	}
	return k
}

// Frames from a Python reference using the cryptography package. The first is
// the example from the lora-packet README.
var frameCryptoTests = []struct {
	name    string
	frame   string
	dir     uint8
	devAddr uint32
	fCnt    uint32
	port    uint8
	hdrLen  int
	payload []byte
}{
	{"lora-packet", "40f17dbe4900020001954378762b11ff0d", dirUp, 0x49be7df1, 2, 1, 9, []byte("test")},
	{"uplink 40 bytes", "80341201268003020a210337d7db7f5d5120ee4b54659f0d371ab628426519a92272e798b434a39234f992aa1c787a818f155aa79d",
		dirUp, 0x26011234, 0x10203, 10, 9, func() []byte {
			b := make([]byte, 40)
			for i := range b {
				b[i] = byte(i)
			}
			return b
		}()},
	{"downlink with fopts", "6034120126230500020501035f77f81d6ceb25b791032e2e3a5a50dc74c6", dirDown, 0x26011234, 0x10005, 3, 12, []byte("hello downlink")},
	{"downlink port 0", "603412012600070000651329235776", dirDown, 0x26011234, 7, 0, 9, mustHex("0603")},
}

func TestFrameCrypto(t *testing.T) {
	nwk := testKey(t, testNwkSKey)
	app := testKey(t, testAppSKey)
	for _, tt := range frameCryptoTests {
		t.Run(tt.name, func(t *testing.T) {
			frame := mustHex(tt.frame)
			msg := frame[:len(frame)-4]
			if got := nwk.dataMIC(tt.dir, tt.devAddr, tt.fCnt, msg); !bytes.Equal(got[:], frame[len(frame)-4:]) {
				t.Errorf("dataMIC() = %x, want %x", got, frame[len(frame)-4:])
			}
			k := app
			if tt.port == 0 {
				k = nwk
			}
			data := append([]byte{}, msg[tt.hdrLen:]...)
			k.crypt(tt.dir, tt.devAddr, tt.fCnt, data)
			if !bytes.Equal(data, tt.payload) {
				t.Errorf("crypt() = %x, want %x", data, tt.payload)
			}
		})
	}
}

func TestCryptoAllocs(t *testing.T) {
	nwk := testKey(t, testNwkSKey)
	data := make([]byte, 64)
	n := testing.AllocsPerRun(10, func() {
		nwk.crypt(dirUp, 1, 2, data)
		nwk.dataMIC(dirUp, 1, 2, data)
		nwk.joinMIC(data)
	})
	if n != 0 {
		t.Errorf("allocs = %v, want 0", n)
	}
}

type countBlock struct {
	SoftBlock
	keys int
}

func (c *countBlock) SetKey(key []byte) error {
	c.keys++
	return c.SoftBlock.SetKey(key)
}

func TestCipherKeyUsesGivenBlock(t *testing.T) {
	b := &countBlock{}
	k := &cipherKey{b: b}
	if err := k.set(&testNwkSKey); err != nil {
		t.Fatal(err)
	}
	if b.keys != 1 {
		t.Errorf("SetKey calls = %d, want 1", b.keys)
	}
	frame := mustHex(frameCryptoTests[0].frame)
	if got := k.dataMIC(dirUp, 0x49be7df1, 2, frame[:len(frame)-4]); !bytes.Equal(got[:], frame[len(frame)-4:]) {
		t.Errorf("dataMIC() = %x", got)
	}
}
