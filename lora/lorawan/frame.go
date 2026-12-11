package lorawan

import (
	"encoding/binary"
	"errors"
)

var (
	ErrInvalidFrame = errors.New("invalid frame")
	ErrFCntOverflow = errors.New("frame counter overflow")
)

// MaxPHYPayload is the largest LoRa packet.
const MaxPHYPayload = 255

// MType values, TS001-1.0.4 section 4.2.1.
const (
	mtypeJoinRequest     = 0
	mtypeJoinAccept      = 1
	mtypeUnconfirmedUp   = 2
	mtypeUnconfirmedDown = 3
	mtypeConfirmedUp     = 4
	mtypeConfirmedDown   = 5
)

// FCtrl bits, TS001-1.0.4 section 4.3.1.
const (
	fctrlADR       = 0x80
	fctrlADRACKReq = 0x40
	fctrlACK       = 0x20
	fctrlFPending  = 0x10
)

// dataFrame is a data frame with its payload in plain text.
type dataFrame struct {
	mtype   uint8
	devAddr uint32
	fctrl   uint8
	fCnt    uint32
	fopts   []byte
	hasPort bool
	port    uint8
	payload []byte
}

func (f *dataFrame) dir() uint8 {
	if f.mtype == mtypeUnconfirmedDown || f.mtype == mtypeConfirmedDown {
		return dirDown
	}
	return dirUp
}

// encodeData writes f to dst and returns its length. FRMPayload is encrypted
// with nwk for port 0 and with app for others.
func encodeData(dst []byte, f *dataFrame, nwk, app *cipherKey) (int, error) {
	if len(f.fopts) > 15 || len(f.fopts) > 0 && f.hasPort && f.port == 0 {
		return 0, ErrInvalidFrame
	}
	n := 8 + len(f.fopts) + 4
	if f.hasPort {
		n += 1 + len(f.payload)
	} else if len(f.payload) > 0 {
		return 0, ErrInvalidFrame
	}
	if n > len(dst) || n > MaxPHYPayload {
		return 0, ErrFrmPayloadTooLarge
	}
	dst[0] = f.mtype << 5
	binary.LittleEndian.PutUint32(dst[1:], f.devAddr)
	dst[5] = f.fctrl&^0x0f | uint8(len(f.fopts))
	binary.LittleEndian.PutUint16(dst[6:], uint16(f.fCnt))
	i := 8 + copy(dst[8:], f.fopts)
	if f.hasPort {
		dst[i] = f.port
		i++
		copy(dst[i:], f.payload)
		k := app
		if f.port == 0 {
			k = nwk
		}
		k.crypt(f.dir(), f.devAddr, f.fCnt, dst[i:i+len(f.payload)])
		i += len(f.payload)
	}
	mic := nwk.dataMIC(f.dir(), f.devAddr, f.fCnt, dst[:i])
	copy(dst[i:], mic[:])
	return i + 4, nil
}

// decodeData decodes and decrypts the data frame b in place. next is the lowest
// frame counter to accept. f.payload points into b.
func decodeData(b []byte, f *dataFrame, nwk, app *cipherKey, next uint32) error {
	if len(b) < 12 || len(b) > MaxPHYPayload {
		return ErrInvalidPacketLength
	}
	mhdr := b[0]
	if mhdr&0x03 != 0 {
		return ErrInvalidFrame
	}
	f.mtype = mhdr >> 5
	switch f.mtype {
	case mtypeUnconfirmedUp, mtypeUnconfirmedDown, mtypeConfirmedUp, mtypeConfirmedDown:
	default:
		return ErrInvalidFrame
	}
	f.devAddr = binary.LittleEndian.Uint32(b[1:])
	f.fctrl = b[5]
	i := 8 + int(f.fctrl&0x0f)
	fCnt, ok := fullFCnt(next, binary.LittleEndian.Uint16(b[6:]))
	if !ok {
		return ErrFCntOverflow
	}
	f.fCnt = fCnt
	n := len(b) - 4
	if i > n {
		return ErrInvalidPacketLength
	}
	if [4]byte(b[n:]) != nwk.dataMIC(f.dir(), f.devAddr, f.fCnt, b[:n]) {
		return ErrInvalidMic
	}
	f.fopts = b[8:i]
	f.hasPort = i < n
	f.port = 0
	f.payload = nil
	if f.hasPort {
		f.port = b[i]
		if f.port == 0 && len(f.fopts) > 0 {
			return ErrInvalidFrame
		}
		f.payload = b[i+1 : n]
		k := app
		if f.port == 0 {
			k = nwk
		}
		k.crypt(f.dir(), f.devAddr, f.fCnt, f.payload)
	}
	return nil
}

// fullFCnt returns the 32 bit frame counter from its low 16 bits. It is the
// first value from next on, so a replayed frame gets a counter that fails the
// MIC, TS001-1.0.4 section 4.3.1.5.
func fullFCnt(next uint32, low uint16) (uint32, bool) {
	f := next&0xffff0000 | uint32(low)
	if f < next {
		f += 0x10000
		if f < next {
			return 0, false
		}
	}
	return f, true
}

const (
	joinRequestLen = 23
	joinAcceptLen  = 17
	cfListLen      = 16
)

// encodeJoinRequest writes a join request to dst, TS001-1.0.4 section 6.2.4.
// The EUIs are in the usual order, most significant byte first.
func encodeJoinRequest(dst []byte, joinEUI, devEUI *[8]byte, devNonce uint16, appKey *cipherKey) (int, error) {
	if len(dst) < joinRequestLen {
		return 0, ErrFrmPayloadTooLarge
	}
	dst[0] = mtypeJoinRequest << 5
	for i := range 8 {
		dst[1+i] = joinEUI[7-i]
		dst[9+i] = devEUI[7-i]
	}
	binary.LittleEndian.PutUint16(dst[17:], devNonce)
	mic := appKey.joinMIC(dst[:19])
	copy(dst[19:], mic[:])
	return joinRequestLen, nil
}

// joinAccept is a decoded join accept.
type joinAccept struct {
	joinNonceNetID [6]byte
	netID          uint32
	devAddr        uint32
	dlSettings     uint8
	rxDelay        uint8
	hasCFList      bool
	cfList         [cfListLen]byte
}

// decodeJoinAccept decrypts and checks the join accept b in place, TS001-1.0.4
// section 6.2.5.
func decodeJoinAccept(b []byte, appKey *cipherKey, ja *joinAccept) error {
	if len(b) != joinAcceptLen && len(b) != joinAcceptLen+cfListLen {
		return ErrInvalidPacketLength
	}
	if b[0] != mtypeJoinAccept<<5 {
		return ErrInvalidFrame
	}
	appKey.decryptJoinAccept(b[1:])
	n := len(b) - 4
	if [4]byte(b[n:]) != appKey.joinMIC(b[:n]) {
		return ErrInvalidMic
	}
	copy(ja.joinNonceNetID[:], b[1:7])
	ja.netID = uint32(b[4]) | uint32(b[5])<<8 | uint32(b[6])<<16
	ja.devAddr = binary.LittleEndian.Uint32(b[7:])
	ja.dlSettings = b[11]
	ja.rxDelay = b[12]
	ja.hasCFList = n > 13
	ja.cfList = [cfListLen]byte{}
	if ja.hasCFList {
		copy(ja.cfList[:], b[13:n])
	}
	return nil
}
