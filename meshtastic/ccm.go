package meshtastic

import (
	"crypto/aes"
	"crypto/subtle"
	"encoding/binary"
)

// AES-CCM with an 8 byte tag and a 13 byte nonce, so L is 2. The format is
// NIST SP 800-38C appendix A, as aes_ccm_ae in the firmware uses it.
const (
	ccmTagLen   = 8
	ccmNonceLen = 13
)

// ccmSeal encrypts b in place and returns the tag.
func ccmSeal(c Block, nonce *[ccmNonceLen]byte, b []byte) (tag [ccmTagLen]byte) {
	mac := ccmMAC(c, nonce, b)
	ccmCTR(c, nonce, b)
	s0 := ccmCounter(c, nonce, 0)
	for i := range tag {
		tag[i] = mac[i] ^ s0[i]
	}
	return tag
}

// ccmOpen decrypts b in place and reports whether the tag is right. When it is
// not, b holds garbage.
func ccmOpen(c Block, nonce *[ccmNonceLen]byte, b []byte, tag *[ccmTagLen]byte) bool {
	ccmCTR(c, nonce, b)
	mac := ccmMAC(c, nonce, b)
	s0 := ccmCounter(c, nonce, 0)
	for i := range mac[:ccmTagLen] {
		mac[i] ^= s0[i]
	}
	return subtle.ConstantTimeCompare(mac[:ccmTagLen], tag[:]) == 1
}

// ccmMAC is the CBC-MAC of the plaintext b with no associated data.
func ccmMAC(c Block, nonce *[ccmNonceLen]byte, b []byte) [aes.BlockSize]byte {
	var x [aes.BlockSize]byte
	x[0] = (ccmTagLen-2)/2<<3 | (15 - ccmNonceLen - 1)
	copy(x[1:], nonce[:])
	binary.BigEndian.PutUint16(x[14:], uint16(len(b)))
	c.Encrypt(&x, &x)
	for i := 0; i < len(b); i += aes.BlockSize {
		for j := 0; j < aes.BlockSize && i+j < len(b); j++ {
			x[j] ^= b[i+j]
		}
		c.Encrypt(&x, &x)
	}
	return x
}

// ccmCTR xors b with the key stream from counter 1.
func ccmCTR(c Block, nonce *[ccmNonceLen]byte, b []byte) {
	for i := 0; i < len(b); i += aes.BlockSize {
		s := ccmCounter(c, nonce, uint16(i/aes.BlockSize+1))
		for j := 0; j < aes.BlockSize && i+j < len(b); j++ {
			b[i+j] ^= s[j]
		}
	}
}

func ccmCounter(c Block, nonce *[ccmNonceLen]byte, i uint16) [aes.BlockSize]byte {
	var a [aes.BlockSize]byte
	a[0] = 15 - ccmNonceLen - 1
	copy(a[1:], nonce[:])
	binary.BigEndian.PutUint16(a[14:], i)
	c.Encrypt(&a, &a)
	return a
}
