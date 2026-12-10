package security

import "tinygo.org/x/wireless/ieee802154"

const BlockSize = ieee802154.BlockSize

// Block is an AES-128 block cipher. Implement it to use a hardware AES.
type Block = ieee802154.Block

// SoftBlock is a Block that uses crypto/aes. SetKey allocates.
type SoftBlock = ieee802154.SoftBlock

// NewSoftBlock returns a SoftBlock with key.
func NewSoftBlock(key *[KeySize]byte) *SoftBlock {
	return ieee802154.NewSoftBlock(key)
}
