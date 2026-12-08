package security

// mmo is the Matyas-Meyer-Oseas hash with AES-128, Zigbee specification
// annex B.6. Messages must be shorter than 8192 bytes.
type mmo struct {
	b      Block
	h, blk [BlockSize]byte
	i, n   int
}

func (m *mmo) write(p []byte) {
	m.n += len(p)
	for len(p) > 0 {
		c := copy(m.blk[m.i:], p)
		p = p[c:]
		m.i += c
		if m.i == BlockSize {
			m.step()
		}
	}
}

func (m *mmo) step() {
	m.b.SetKey(&m.h)
	var e [BlockSize]byte
	m.b.Encrypt(&e, &m.blk)
	for i := range m.h {
		m.h[i] = e[i] ^ m.blk[i]
	}
	m.blk, m.i = [BlockSize]byte{}, 0
}

// sum adds the padding of a 1 bit, zeros, and the 16 bit length so the total
// is a multiple of the block size, annex B.6 step 2.
func (m *mmo) sum() [BlockSize]byte {
	bits := m.n * 8
	m.blk[m.i] = 0x80
	m.i++
	if m.i > 14 {
		m.step()
	}
	m.blk[14], m.blk[15] = byte(bits>>8), byte(bits)
	m.step()
	return m.h
}

// Hash is the Matyas-Meyer-Oseas hash of msg. It changes the key of b.
func Hash(b Block, msg []byte) [BlockSize]byte {
	m := mmo{b: b}
	m.write(msg)
	return m.sum()
}

// HMAC is the keyed hash function from annex B.1.4 with the block size of
// Hash. It changes the key of b.
func HMAC(b Block, key *[KeySize]byte, msg []byte) [BlockSize]byte {
	var pad [KeySize]byte
	for i := range key {
		pad[i] = key[i] ^ 0x36
	}
	m := mmo{b: b}
	m.write(pad[:])
	m.write(msg)
	inner := m.sum()
	for i := range key {
		pad[i] = key[i] ^ 0x5c
	}
	m = mmo{b: b}
	m.write(pad[:])
	m.write(inner[:])
	return m.sum()
}
