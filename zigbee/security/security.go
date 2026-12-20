// Package security implements Zigbee frame security, from Zigbee specification
// 05-3474-23 chapter 4.5 and annexes A and B.
package security

import (
	"errors"

	"tinygo.org/x/wireless/ieee802154"
)

var (
	ErrMIC      = errors.New("zigbee: bad MIC")
	ErrHeader   = errors.New("zigbee: bad security header")
	ErrTooShort = errors.New("zigbee: secured frame too short")
)

const (
	KeySize = 16
	// Level is the security level that Zigbee PRO uses, ENC-MIC-32, section 4.5.1.1.1.
	Level  = 5
	MICLen = 4
)

// Key identifiers, section 4.5.1.1.2.
const (
	KeyData         = 0
	KeyNetwork      = 1
	KeyKeyTransport = 2
	KeyKeyLoad      = 3
)

// DefaultTCLinkKey is ZigBeeAlliance09, the default trust center link key from
// the Zigbee Base Device Behavior specification 13-0402 section 6.3.
var DefaultTCLinkKey = [KeySize]byte{'Z', 'i', 'g', 'B', 'e', 'e', 'A', 'l', 'l', 'i', 'a', 'n', 'c', 'e', '0', '9'}

// DistributedLinkKey is the distributed security global link key from the Zigbee
// Base Device Behavior specification 13-0402 section 6.3.
var DistributedLinkKey = [KeySize]byte{0xd0, 0xd1, 0xd2, 0xd3, 0xd4, 0xd5, 0xd6, 0xd7, 0xd8, 0xd9, 0xda, 0xdb, 0xdc, 0xdd, 0xde, 0xdf}

// AuxHeader is the auxiliary security header, section 4.5.1.
type AuxHeader struct {
	KeyID        uint8
	ExtNonce     bool
	FrameCounter uint32
	Source       uint64
	KeySeq       uint8
}

// Len returns the encoded length.
func (h *AuxHeader) Len() int {
	n := 5
	if h.ExtNonce {
		n += 8
	}
	if h.KeyID == KeyNetwork {
		n++
	}
	return n
}

// Encode writes the header with security level 0, as frames go on air with
// it, section 4.3.1.1.
func (h *AuxHeader) Encode(b []byte) (int, error) {
	n := h.Len()
	if len(b) < n {
		return 0, ErrHeader
	}
	b[0] = (h.KeyID&3)<<3 | byte(boolInt(h.ExtNonce))<<5
	putU32(b[1:], h.FrameCounter)
	i := 5
	if h.ExtNonce {
		putU64(b[i:], h.Source)
		i += 8
	}
	if h.KeyID == KeyNetwork {
		b[i] = h.KeySeq
		i++
	}
	return i, nil
}

// Decode reads the header and returns its length.
func (h *AuxHeader) Decode(b []byte) (int, error) {
	if len(b) < 5 {
		return 0, ErrHeader
	}
	*h = AuxHeader{KeyID: (b[0] >> 3) & 3, ExtNonce: b[0]&(1<<5) != 0, FrameCounter: getU32(b[1:])}
	n := h.Len()
	if len(b) < n {
		return 0, ErrHeader
	}
	i := 5
	if h.ExtNonce {
		h.Source = getU64(b[i:])
		i += 8
	}
	if h.KeyID == KeyNetwork {
		h.KeySeq = b[i]
		i++
	}
	return i, nil
}

// nonce builds the CCM* nonce from section 4.5.2.2. It uses security level 5
// because the frame on air carries level 0.
func nonce(n *[13]byte, src uint64, counter uint32, ctrl byte) {
	putU64(n[:], src)
	putU32(n[8:], counter)
	n[12] = ctrl&^7 | Level
}

// Seal encrypts frame[payOff:] in place and appends the MIC, so frame needs MICLen
// spare capacity. The aux header is at frame[auxOff], src is the sender address.
func Seal(b Block, frame []byte, auxOff, payOff int, src uint64) ([]byte, error) {
	if auxOff+5 > payOff || payOff > len(frame) || cap(frame)-len(frame) < MICLen {
		return nil, ErrTooShort
	}
	ctrl := frame[auxOff]
	var n [13]byte
	nonce(&n, src, getU32(frame[auxOff+1:]), ctrl)
	frame[auxOff] = ctrl&^7 | Level
	out := frame[:len(frame)+MICLen]
	ieee802154.SealCCM(b, &n, frame[:payOff], frame[payOff:], out[len(frame):])
	frame[auxOff] = ctrl &^ 7
	return out, nil
}

// Open checks the MIC of a secured frame and decrypts it in place. It returns
// the frame without the MIC.
func Open(b Block, frame []byte, auxOff, payOff int, src uint64) ([]byte, error) {
	if auxOff+5 > payOff || payOff+MICLen > len(frame) {
		return nil, ErrTooShort
	}
	ctrl := frame[auxOff]
	var n [13]byte
	nonce(&n, src, getU32(frame[auxOff+1:]), ctrl)
	frame[auxOff] = ctrl&^7 | Level
	end := len(frame) - MICLen
	ok := ieee802154.OpenCCM(b, &n, frame[:payOff], frame[payOff:end], frame[end:])
	frame[auxOff] = ctrl
	if !ok {
		return nil, ErrMIC
	}
	return frame[:end], nil
}

// KeyTransportKey derives the key that protects a transport key command from a
// link key, section 4.5.3. It changes the key of b.
func KeyTransportKey(b Block, linkKey *[KeySize]byte) [KeySize]byte {
	return HMAC(b, linkKey, []byte{0x00})
}

// KeyLoadKey derives the key that protects a key load from a link key, section
// 4.5.3. It changes the key of b.
func KeyLoadKey(b Block, linkKey *[KeySize]byte) [KeySize]byte {
	return HMAC(b, linkKey, []byte{0x02})
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func putU32(b []byte, v uint32) {
	b[0], b[1], b[2], b[3] = byte(v), byte(v>>8), byte(v>>16), byte(v>>24)
}

func putU64(b []byte, v uint64) {
	putU32(b, uint32(v))
	putU32(b[4:], uint32(v>>32))
}

func getU32(b []byte) uint32 {
	return uint32(b[0]) | uint32(b[1])<<8 | uint32(b[2])<<16 | uint32(b[3])<<24
}

func getU64(b []byte) uint64 {
	return uint64(getU32(b)) | uint64(getU32(b[4:]))<<32
}
