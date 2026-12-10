package security

import "crypto/subtle"

// xorBytes is subtle.XORBytes, which puts its arguments on the heap.
func xorBytes(dst, a, b []byte) int {
	n := min(len(a), len(b))
	for i := range n {
		dst[i] = a[i] ^ b[i]
	}
	return n
}

// CCM* with a 13 byte nonce and a 4 byte MIC, from Zigbee specification annex
// A and RFC 3610. The length field size L is 2.

func ccmBlock(b Block, n *[13]byte, flags byte, ctr int) [16]byte {
	var blk [16]byte
	blk[0] = flags
	copy(blk[1:14], n[:])
	blk[14], blk[15] = byte(ctr>>8), byte(ctr)
	return blk
}

// ccmMAC computes the CBC-MAC over B0, the length of a, a and m.
func ccmMAC(b Block, n *[13]byte, a, m []byte) [16]byte {
	flags := byte((MICLen-2)/2)<<3 | 1
	if len(a) > 0 {
		flags |= 0x40
	}
	x := ccmBlock(b, n, flags, len(m))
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
		s := ccmBlock(b, n, 1, ctr)
		b.Encrypt(&s, &s)
		k := xorBytes(m, m, s[:])
		m = m[k:]
	}
}

func ccmTag(b Block, n *[13]byte, t *[16]byte) {
	s := ccmBlock(b, n, 1, 0)
	b.Encrypt(&s, &s)
	xorBytes(t[:MICLen], t[:MICLen], s[:MICLen])
}

func ccmSeal(b Block, n *[13]byte, a, m, mic []byte) {
	t := ccmMAC(b, n, a, m)
	ccmTag(b, n, &t)
	copy(mic, t[:MICLen])
	ccmCTR(b, n, m)
}

func ccmOpen(b Block, n *[13]byte, a, c, mic []byte) bool {
	ccmCTR(b, n, c)
	t := ccmMAC(b, n, a, c)
	ccmTag(b, n, &t)
	if subtle.ConstantTimeCompare(t[:MICLen], mic) != 1 {
		ccmCTR(b, n, c)
		return false
	}
	return true
}
