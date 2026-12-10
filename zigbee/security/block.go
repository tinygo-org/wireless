package security

import (
	"crypto/aes"
	"crypto/cipher"
)

const BlockSize = 16

// Block is an AES-128 block cipher. Implement it to use a hardware AES.
type Block interface {
	// SetKey changes the key. It is called only when a key changes.
	SetKey(key *[KeySize]byte)
	// Encrypt encrypts src into dst. They may be the same array.
	Encrypt(dst, src *[BlockSize]byte)
}

// SoftBlock is a Block that uses crypto/aes. SetKey allocates.
type SoftBlock struct {
	c cipher.Block
}

// SetKey sets the key. It allocates a new crypto/aes cipher.
func (s *SoftBlock) SetKey(key *[KeySize]byte) {
	s.c, _ = aes.NewCipher(key[:])
}

// Encrypt encrypts src into dst.
func (s *SoftBlock) Encrypt(dst, src *[BlockSize]byte) {
	s.c.Encrypt(dst[:], src[:])
}

// NewSoftBlock returns a SoftBlock with key.
func NewSoftBlock(key *[KeySize]byte) *SoftBlock {
	s := &SoftBlock{}
	s.SetKey(key)
	return s
}
