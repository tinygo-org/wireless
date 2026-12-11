package lorawan

import "crypto/aes"

// cmac is AES-CMAC from RFC 4493. It does not allocate.
type cmac struct {
	b      Block
	k1, k2 [aes.BlockSize]byte
	x      [aes.BlockSize]byte
	buf    [aes.BlockSize]byte
	tmp    [aes.BlockSize]byte
	n      int
}

// init derives the subkeys from b, RFC 4493 section 2.3. Call it again after
// the key of b changes.
func (c *cmac) init(b Block) {
	c.b = b
	c.tmp = [aes.BlockSize]byte{}
	b.Encrypt(&c.tmp, &c.tmp)
	c.k1 = subkey(c.tmp)
	c.k2 = subkey(c.k1)
	c.reset()
}

func subkey(l [aes.BlockSize]byte) [aes.BlockSize]byte {
	msb := l[0] >> 7
	var k [aes.BlockSize]byte
	for i := 0; i < aes.BlockSize-1; i++ {
		k[i] = l[i]<<1 | l[i+1]>>7
	}
	k[aes.BlockSize-1] = l[aes.BlockSize-1] << 1
	k[aes.BlockSize-1] ^= 0x87 * msb
	return k
}

func (c *cmac) reset() {
	c.x = [aes.BlockSize]byte{}
	c.n = 0
}

func (c *cmac) write(p []byte) {
	for len(p) > 0 {
		if c.n == aes.BlockSize {
			xorBlock(&c.x, &c.buf)
			c.b.Encrypt(&c.x, &c.x)
			c.n = 0
		}
		k := copy(c.buf[c.n:], p)
		c.n += k
		p = p[k:]
	}
}

// sum returns the MAC of all data written since reset. A local array passed to
// Block.Encrypt escapes, so it uses c.tmp.
func (c *cmac) sum() [aes.BlockSize]byte {
	c.tmp = c.buf
	if c.n == aes.BlockSize {
		xorBlock(&c.tmp, &c.k1)
	} else {
		c.tmp[c.n] = 0x80
		clear(c.tmp[c.n+1:])
		xorBlock(&c.tmp, &c.k2)
	}
	xorBlock(&c.tmp, &c.x)
	c.b.Encrypt(&c.tmp, &c.tmp)
	return c.tmp
}

func xorBlock(dst, src *[aes.BlockSize]byte) {
	for i := range dst {
		dst[i] ^= src[i]
	}
}
