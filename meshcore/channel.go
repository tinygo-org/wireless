package meshcore

import (
	"encoding/binary"
	"errors"

	"github.com/soypat/lcrypto/sha256"
)

var ErrKeyLen = errors.New("meshcore: channel key must be 16 or 32 bytes")

// PublicKey is the key of the Public channel, PUBLIC_GROUP_PSK in
// examples/companion_radio/MyMesh.cpp of the firmware.
var PublicKey = [16]byte{0x8b, 0x33, 0x87, 0xe9, 0xc5, 0xcd, 0xea, 0x6a, 0xc9, 0xe5, 0xed, 0xba, 0xa1, 0x15, 0xcd, 0x72}

// Text types in the flags byte of a message, TXT_TYPE_* in the firmware.
const (
	txtPlain    = 0
	textHeadLen = 5             // timestamp and flags
	MaxTextLen  = 10 * blockLen // MAX_TEXT_LEN
)

// Channel is a group channel. Everyone with its key reads its messages, and the
// sender name in a message is not checked.
type Channel struct {
	Name   string
	secret secret
	hash   byte
}

// NewChannel returns a channel with a 16 or 32 byte key. The hash is the first
// byte of the SHA-256 of the key, as BaseChatMesh::addChannel.
func NewChannel(name string, key []byte) (*Channel, error) {
	if len(key) != 16 && len(key) != 32 {
		return nil, ErrKeyLen
	}
	c := &Channel{Name: name}
	if err := c.secret.set(key); err != nil {
		return nil, err
	}
	var d sha256.Digest
	var sum [32]byte
	d.Init()
	d.Write(key)
	d.Sum(sum[:0])
	c.hash = sum[0]
	return c, nil
}

// NewPublicChannel returns the Public channel every MeshCore node has.
func NewPublicChannel() *Channel {
	c, _ := NewChannel("Public", PublicKey[:])
	return c
}

// NewHashtagChannel returns a channel whose key is the first 16 bytes of the
// SHA-256 of its name, such as "#test", see docs/companion_protocol.md.
// Anyone who guesses the name reads it.
func NewHashtagChannel(name string) (*Channel, error) {
	var d sha256.Digest
	var sum [32]byte
	d.Init()
	d.Write([]byte(name))
	d.Sum(sum[:0])
	return NewChannel(name, sum[:16])
}

// Hash returns the channel hash sent with each message.
func (c *Channel) Hash() byte { return c.hash }

// appendText appends the timestamp, a plain text flags byte and the text, as
// BaseChatMesh::sendGroupMessage. The firmware sends "name: text".
func appendText(b []byte, timestamp uint32, flags byte, prefix, text string) []byte {
	b = binary.LittleEndian.AppendUint32(b, timestamp)
	b = append(b, flags)
	b = append(b, prefix...)
	return append(b, text...)
}

// parseText reads a decrypted message: the timestamp, the flags and the text
// up to the first zero byte of the padding.
func parseText(b []byte) (timestamp uint32, flags byte, text []byte, ok bool) {
	if len(b) < textHeadLen {
		return 0, 0, nil, false
	}
	text = b[textHeadLen:]
	for i, c := range text {
		if c == 0 {
			text = text[:i]
			break
		}
	}
	return binary.LittleEndian.Uint32(b), b[4], text, true
}
