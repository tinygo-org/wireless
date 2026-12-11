package lorawan

import (
	"encoding/binary"
)

func newCmac(key [16]uint8) *cmac {
	b := &SoftBlock{}
	b.SetKey(key[:])
	c := &cmac{}
	c.init(b)
	return c
}

// genPayloadMIC computes MIC given the payload and the key
func genPayloadMIC(payload []uint8, key [16]uint8) [4]uint8 {
	var mic [4]uint8
	c := newCmac(key)
	c.write(payload)
	hb := c.sum()
	copy(mic[:], hb[0:4])
	return mic
}

func calcMessageMIC(payload []uint8, key [16]uint8, dir uint8, addr []byte, fCnt uint32, lenMessage uint8) [4]uint8 {
	var b0 [16]byte
	b0[0] = 0x49
	b0[5] = dir
	copy(b0[6:10], addr)
	binary.LittleEndian.PutUint32(b0[10:14], fCnt)
	b0[15] = lenMessage

	var mic [4]uint8
	c := newCmac(key)
	c.write(b0[:])
	c.write(payload)
	hb := c.sum()
	copy(mic[:], hb[0:4])
	return mic
}
