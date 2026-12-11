package lorawan

import (
	"crypto/aes"
	"encoding/binary"
)

// Frame directions for encryption and MIC.
const (
	dirUp   = 0
	dirDown = 1
)

// cipherKey is an AES key with its CMAC. It does not allocate after set. The
// scratch arrays are fields, since a local array passed to Block.Encrypt escapes.
type cipherKey struct {
	b    Block
	soft SoftBlock
	mac  cmac
	a, s [aes.BlockSize]byte
}

// set changes the key. It uses SoftBlock when no Block was given.
func (k *cipherKey) set(key *[16]byte) error {
	if k.b == nil {
		k.b = &k.soft
	}
	if err := k.b.SetKey(key[:]); err != nil {
		return err
	}
	k.mac.init(k.b)
	return nil
}

// crypt encrypts or decrypts a FRMPayload in place, TS001-1.0.4 section 4.3.3.
func (k *cipherKey) crypt(dir uint8, devAddr, fCnt uint32, data []byte) {
	k.a = [aes.BlockSize]byte{0: 0x01, 5: dir}
	binary.LittleEndian.PutUint32(k.a[6:], devAddr)
	binary.LittleEndian.PutUint32(k.a[10:], fCnt)
	for i := 0; i < len(data); i += aes.BlockSize {
		k.a[15] = uint8(i/aes.BlockSize + 1)
		k.b.Encrypt(&k.s, &k.a)
		for j := 0; j < aes.BlockSize && i+j < len(data); j++ {
			data[i+j] ^= k.s[j]
		}
	}
}

// dataMIC returns the MIC of a data frame, TS001-1.0.4 section 4.4.
func (k *cipherKey) dataMIC(dir uint8, devAddr, fCnt uint32, msg []byte) [4]byte {
	k.a = [aes.BlockSize]byte{0: 0x49, 5: dir, 15: uint8(len(msg))}
	binary.LittleEndian.PutUint32(k.a[6:], devAddr)
	binary.LittleEndian.PutUint32(k.a[10:], fCnt)
	k.mac.reset()
	k.mac.write(k.a[:])
	k.mac.write(msg)
	return k.mic()
}

// joinMIC returns the MIC of a join frame, TS001-1.0.4 sections 6.2.4 and 6.2.5.
func (k *cipherKey) joinMIC(msg []byte) [4]byte {
	k.mac.reset()
	k.mac.write(msg)
	return k.mic()
}

func (k *cipherKey) mic() [4]byte {
	s := k.mac.sum()
	return [4]byte(s[:4])
}

// decryptJoinAccept decrypts a join accept after its MHDR in place. The server
// encrypts with AES decrypt, so the device uses AES encrypt, TS001-1.0.4
// section 6.2.5. The length must be a multiple of 16.
func (k *cipherKey) decryptJoinAccept(data []byte) {
	for i := 0; i+aes.BlockSize <= len(data); i += aes.BlockSize {
		copy(k.a[:], data[i:])
		k.b.Encrypt(&k.s, &k.a)
		copy(data[i:], k.s[:])
	}
}

// deriveKey returns NwkSKey for typ 1 or AppSKey for typ 2 from the JoinNonce
// and NetID of a join accept, TS001-1.0.4 section 6.2.5.
func (k *cipherKey) deriveKey(typ uint8, joinNonceNetID []byte, devNonce uint16) [16]byte {
	k.a = [aes.BlockSize]byte{0: typ}
	copy(k.a[1:7], joinNonceNetID)
	binary.LittleEndian.PutUint16(k.a[7:], devNonce)
	k.b.Encrypt(&k.s, &k.a)
	return k.s
}
