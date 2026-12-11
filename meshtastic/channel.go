package meshtastic

import (
	"crypto/aes"
	"encoding/binary"
	"errors"
)

var ErrKey = errors.New("meshtastic: key longer than 32 bytes")

// DefaultPSK is the short form of the default channel key.
var DefaultPSK = []byte{1}

// defaultKey is the key that the short PSK forms expand to, from Channels.h of
// the firmware.
var defaultKey = [16]byte{0xd4, 0xf1, 0xbb, 0x3a, 0x20, 0x29, 0x07, 0x59,
	0xf0, 0xbc, 0xff, 0xab, 0xcf, 0x4e, 0x69, 0x01}

// Channel is a channel name and key. The default channel uses the preset name
// such as LongFast and DefaultPSK.
type Channel struct {
	Name  string
	key   [32]byte
	n     int
	hash  uint8
	block Block
}

// NewChannel returns a channel that uses crypto/aes. The PSK expands as
// Channels::getKey does in the firmware. An empty PSK or the single byte 0 turns
// off encryption.
func NewChannel(name string, psk []byte) (*Channel, error) {
	return NewChannelBlock(name, psk, &SoftBlock{})
}

// NewChannelBlock returns a channel that encrypts with b, such as a hardware AES.
func NewChannelBlock(name string, psk []byte, b Block) (*Channel, error) {
	c := &Channel{Name: name}
	switch n := len(psk); {
	case n == 1:
		if psk[0] != 0 {
			copy(c.key[:], defaultKey[:])
			c.key[15] += psk[0] - 1
			c.n = 16
		}
	case n > 32:
		return nil, ErrKey
	case n > 16:
		copy(c.key[:], psk)
		c.n = 32
	case n > 0:
		copy(c.key[:], psk)
		c.n = 16
	}
	c.hash = xorHash([]byte(name)) ^ xorHash(c.key[:c.n])
	if c.n > 0 {
		if err := b.SetKey(c.key[:c.n]); err != nil {
			return nil, err
		}
		c.block = b
	}
	return c, nil
}

// Hash returns the channel hash sent in the packet header.
func (c *Channel) Hash() uint8 {
	return c.hash
}

// Encrypted reports whether the channel has a key.
func (c *Channel) Encrypted() bool {
	return c.n > 0
}

// Crypt encrypts or decrypts b in place with AES-CTR. The nonce is the packet ID
// as a uint64 then the sender, both little endian, from CryptoEngine::initNonce.
func (c *Channel) Crypt(from, id uint32, b []byte) {
	if c.block == nil {
		return
	}
	var ctr, ks [aes.BlockSize]byte
	binary.LittleEndian.PutUint32(ctr[0:], id)
	binary.LittleEndian.PutUint32(ctr[8:], from)
	for i := 0; i < len(b); i += aes.BlockSize {
		binary.BigEndian.PutUint32(ctr[12:], uint32(i/aes.BlockSize))
		c.block.Encrypt(&ks, &ctr)
		for j := 0; j < aes.BlockSize && i+j < len(b); j++ {
			b[i+j] ^= ks[j]
		}
	}
}

func xorHash(b []byte) uint8 {
	var h uint8
	for _, v := range b {
		h ^= v
	}
	return h
}
