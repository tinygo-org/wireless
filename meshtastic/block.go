package meshtastic

import (
	"crypto/aes"
	"crypto/cipher"
)

// Block is an AES block cipher with a 16 or 32 byte key. Implement it to use a
// hardware AES. Only encryption is needed, for CTR and CCM.
type Block interface {
	// SetKey changes the key. It is called only when a key changes.
	SetKey(key []byte) error
	// Encrypt encrypts src into dst. They may be the same array.
	Encrypt(dst, src *[aes.BlockSize]byte)
}

// SoftBlock is a Block that uses crypto/aes. SetKey allocates.
type SoftBlock struct {
	c cipher.Block
}

// SetKey sets the key. It allocates a new crypto/aes cipher.
func (s *SoftBlock) SetKey(key []byte) error {
	c, err := aes.NewCipher(key)
	if err != nil {
		return err
	}
	s.c = c
	return nil
}

// Encrypt encrypts src into dst.
func (s *SoftBlock) Encrypt(dst, src *[aes.BlockSize]byte) {
	s.c.Encrypt(dst[:], src[:])
}
