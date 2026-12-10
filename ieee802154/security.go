package ieee802154

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/subtle"
	"errors"
)

var ErrMIC = errors.New("ieee802154: bad MIC")

const (
	KeySize   = 16
	BlockSize = 16
)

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

// MICLen returns the MIC length of a security level, table 9-6.
func MICLen(level uint8) int {
	return [8]int{0, 4, 8, 16, 0, 4, 8, 16}[level&7]
}

// encrypts reports whether a security level encrypts the payload, table 9-6.
func encrypts(level uint8) bool {
	return level&4 != 0
}

// Nonce returns the CCM* nonce of section 9.3.2.2. The address and the frame
// counter are big endian.
func Nonce(ext uint64, counter uint32, level uint8) [13]byte {
	var n [13]byte
	for i := range 8 {
		n[i] = byte(ext >> (56 - 8*i))
	}
	n[8], n[9], n[10], n[11] = byte(counter>>24), byte(counter>>16), byte(counter>>8), byte(counter)
	n[12] = level
	return n
}

// SealCCM authenticates a and m, encrypts m in place and writes the MIC to
// mic, which is 0, 4, 8 or 16 bytes. This is CCM* from annex B with L = 2.
func SealCCM(b Block, n *[13]byte, a, m, mic []byte) {
	if len(mic) > 0 {
		t := ccmMAC(b, n, a, m, len(mic))
		ccmTag(b, n, &t, len(mic))
		copy(mic, t[:len(mic)])
	}
	ccmCTR(b, n, m)
}

// OpenCCM decrypts c in place and checks the MIC. On a bad MIC it leaves c
// as it was and returns false.
func OpenCCM(b Block, n *[13]byte, a, c, mic []byte) bool {
	ccmCTR(b, n, c)
	if len(mic) == 0 {
		return true
	}
	t := ccmMAC(b, n, a, c, len(mic))
	ccmTag(b, n, &t, len(mic))
	if subtle.ConstantTimeCompare(t[:len(mic)], mic) != 1 {
		ccmCTR(b, n, c)
		return false
	}
	return true
}

// xorBytes is subtle.XORBytes, which puts its arguments on the heap.
func xorBytes(dst, a, b []byte) int {
	n := min(len(a), len(b))
	for i := range n {
		dst[i] = a[i] ^ b[i]
	}
	return n
}

func ccmBlock(n *[13]byte, flags byte, ctr int) [16]byte {
	var blk [16]byte
	blk[0] = flags
	copy(blk[1:14], n[:])
	blk[14], blk[15] = byte(ctr>>8), byte(ctr)
	return blk
}

// ccmMAC computes the CBC-MAC over B0, the length of a, a and m.
func ccmMAC(b Block, n *[13]byte, a, m []byte, micLen int) [16]byte {
	flags := byte((micLen-2)/2)<<3 | 1
	if len(a) > 0 {
		flags |= 0x40
	}
	x := ccmBlock(n, flags, len(m))
	b.Encrypt(&x, &x)

	var blk [16]byte
	i := 0
	if len(a) > 0 {
		blk[0], blk[1] = byte(len(a)>>8), byte(len(a))
		i = 2
	}
	for _, data := range [2][]byte{a, m} {
		for len(data) > 0 {
			c := copy(blk[i:], data)
			data = data[c:]
			i += c
			if i == 16 {
				xorBytes(x[:], x[:], blk[:])
				b.Encrypt(&x, &x)
				blk, i = [16]byte{}, 0
			}
		}
		if i > 0 {
			xorBytes(x[:], x[:], blk[:])
			b.Encrypt(&x, &x)
			blk, i = [16]byte{}, 0
		}
	}
	return x
}

// ccmCTR encrypts or decrypts m in place with counters starting at 1.
func ccmCTR(b Block, n *[13]byte, m []byte) {
	for ctr := 1; len(m) > 0; ctr++ {
		s := ccmBlock(n, 1, ctr)
		b.Encrypt(&s, &s)
		k := xorBytes(m, m, s[:])
		m = m[k:]
	}
}

func ccmTag(b Block, n *[13]byte, t *[16]byte, micLen int) {
	s := ccmBlock(n, 1, 0)
	b.Encrypt(&s, &s)
	xorBytes(t[:micLen], t[:micLen], s[:micLen])
}

// Unsecure checks and decrypts f in place, section 9.2.3, and removes the MIC.
// src is the extended address of the sender.
func (f *Frame) Unsecure(b Block, src uint64) error {
	if !f.SecurityEnabled {
		return nil
	}
	level := f.Security.Level
	mic := MICLen(level)
	if level == 0 || len(f.Payload) < mic {
		return ErrSecurityLevel
	}
	payOff := len(f.raw) - len(f.Payload)
	end := len(f.raw) - mic
	n := Nonce(src, f.Security.FrameCounter, level)
	a, c := f.raw[:payOff], f.raw[payOff:end]
	if !encrypts(level) {
		a, c = f.raw[:end], nil
	}
	if !OpenCCM(b, &n, a, c, f.raw[end:]) {
		return ErrMIC
	}
	f.Payload = f.raw[payOff:end]
	return nil
}
