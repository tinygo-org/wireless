package meshcore

import (
	"crypto/aes"
	"crypto/cipher"

	"github.com/soypat/lcrypto/sha256"
)

const (
	secretLen = 32 // PUB_KEY_SIZE, the HMAC key
	keyLen    = 16 // CIPHER_KEY_SIZE, the AES-128 key
	macLen    = 2  // CIPHER_MAC_SIZE
	blockLen  = aes.BlockSize
)

// secret is the key of a peer or a channel. AES-128 takes its first 16 bytes
// and HMAC-SHA256 all 32, as Utils::encryptThenMAC in src/Utils.cpp.
type secret struct {
	key   [secretLen]byte
	block cipher.Block
}

// set copies key, zero padded to 32 bytes. It allocates the AES cipher.
func (s *secret) set(key []byte) error {
	clear(s.key[:])
	copy(s.key[:], key)
	b, err := aes.NewCipher(s.key[:keyLen])
	if err != nil {
		return err
	}
	s.block = b
	return nil
}

// mac returns the HMAC-SHA256 of data truncated to 2 bytes, RFC 2104.
func (s *secret) mac(data []byte) [macLen]byte {
	var d sha256.Digest
	var pad [64]byte
	var sum [32]byte
	for i := range pad {
		pad[i] = 0x36
		if i < secretLen {
			pad[i] ^= s.key[i]
		}
	}
	d.Init()
	d.Write(pad[:])
	d.Write(data)
	d.Sum(sum[:0])
	for i := range pad {
		pad[i] ^= 0x36 ^ 0x5c
	}
	d.Init()
	d.Write(pad[:])
	d.Write(sum[:])
	d.Sum(sum[:0])
	return [macLen]byte(sum[:macLen])
}

// sealedLen returns the length of n bytes after seal.
func sealedLen(n int) int {
	return macLen + (n+blockLen-1)/blockLen*blockLen
}

// seal appends the MAC and the AES-128-ECB ciphertext of plain to dst. The last
// block is zero padded.
func (s *secret) seal(dst, plain []byte) []byte {
	start := len(dst)
	dst = append(dst, 0, 0)
	for len(plain) > 0 {
		var in [blockLen]byte
		n := copy(in[:], plain)
		plain = plain[n:]
		k := len(dst)
		dst = append(dst, in[:]...)
		s.block.Encrypt(dst[k:], in[:])
	}
	m := s.mac(dst[start+macLen:])
	copy(dst[start:], m[:])
	return dst
}

// open checks the MAC of src and decrypts it into dst, which may be src[macLen:].
// The plaintext keeps its zero padding.
func (s *secret) open(dst, src []byte) ([]byte, bool) {
	n := len(src) - macLen
	if n <= 0 || n%blockLen != 0 || len(dst) < n {
		return nil, false
	}
	// Check both bytes before the branch, so the time does not tell how much matched.
	if m := s.mac(src[macLen:]); m[0]^src[0]|m[1]^src[1] != 0 {
		return nil, false
	}
	for i := 0; i < n; i += blockLen {
		s.block.Decrypt(dst[i:i+blockLen], src[macLen+i:macLen+i+blockLen])
	}
	return dst[:n], true
}
