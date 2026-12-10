// Package ieee802154 implements the IEEE 802.15.4 MAC frame format and the MAC
// services that Zigbee and Thread use. Section numbers refer to IEEE 802.15.4-2020.
package ieee802154

import "errors"

var (
	ErrInvalidFrame  = errors.New("ieee802154: invalid frame")
	ErrShortBuffer   = errors.New("ieee802154: buffer too short")
	ErrFrameTooLong  = errors.New("ieee802154: frame too long")
	ErrFrameVersion  = errors.New("ieee802154: unsupported frame version")
	ErrAddressMode   = errors.New("ieee802154: invalid address mode")
	ErrSecurityLevel = errors.New("ieee802154: invalid security header")
)

const (
	// MaxPSDU is aMaxPhyPacketSize, section 11.3.
	MaxPSDU = 127
	// FCSLength is the length of the frame check sequence that the radio adds.
	FCSLength = 2
	// MaxFrame is the largest frame without the FCS.
	MaxFrame = MaxPSDU - FCSLength

	BroadcastPANID = 0xffff
	BroadcastShort = 0xffff
	// NoShortAddr is the short address of a device that uses its extended address only.
	NoShortAddr = 0xfffe
)

// FrameType is the frame type field of the frame control, section 7.2.2.2.
type FrameType uint8

const (
	FrameBeacon  FrameType = 0
	FrameData    FrameType = 1
	FrameAck     FrameType = 2
	FrameCommand FrameType = 3
)

// AddrMode is the addressing mode field of the frame control, section 7.2.2.9.
type AddrMode uint8

const (
	AddrNone  AddrMode = 0
	AddrShort AddrMode = 2
	AddrExt   AddrMode = 3
)

// FrameVersion is the frame version field of the frame control, section 7.2.2.10.
type FrameVersion uint8

const (
	Version2003 FrameVersion = 0
	Version2006 FrameVersion = 1
	Version2015 FrameVersion = 2
)

// Address is a device address with its PAN ID.
type Address struct {
	Mode  AddrMode
	PANID uint16
	Short uint16
	Ext   uint64
}

// ShortAddress returns a short address on a PAN.
func ShortAddress(pan, short uint16) Address {
	return Address{Mode: AddrShort, PANID: pan, Short: short}
}

// ExtAddress returns an extended address on a PAN.
func ExtAddress(pan uint16, ext uint64) Address {
	return Address{Mode: AddrExt, PANID: pan, Ext: ext}
}

// Security is the auxiliary security header, section 9.4. The MAC does not
// encrypt or decrypt, it only reads and writes this header.
type Security struct {
	Level        uint8
	KeyIDMode    uint8
	NoCounter    bool
	FrameCounter uint32
	KeySource    uint64
	KeyIndex     uint8
}

// Header is the MAC header, section 7.2.
type Header struct {
	Type             FrameType
	SecurityEnabled  bool
	FramePending     bool
	AckRequest       bool
	PANIDCompression bool
	NoSequence       bool
	IEPresent        bool
	Version          FrameVersion
	Seq              uint8
	Dst              Address
	Src              Address
	Security         Security
	// HeaderIEs holds the raw header IEs of a decoded frame. Encode does not write it.
	HeaderIEs []byte
}

// panIDs reports which PAN ID fields are present, from section 7.2.2.6 and
// table 7-2 for 2015 frames.
func (h *Header) panIDs() (dst, src bool) {
	d, s := h.Dst.Mode != AddrNone, h.Src.Mode != AddrNone
	c := h.PANIDCompression
	if h.Version < Version2015 {
		switch {
		case d && s:
			return true, !c
		case d:
			return true, false
		case s:
			return false, true
		}
		return false, false
	}
	switch {
	case !d && !s:
		return c, false
	case d && !s:
		return !c, false
	case !d && s:
		return false, !c
	case h.Dst.Mode == AddrExt && h.Src.Mode == AddrExt:
		return !c, false
	}
	return true, !c
}

func addrLen(m AddrMode) int {
	switch m {
	case AddrShort:
		return 2
	case AddrExt:
		return 8
	}
	return 0
}

func (s *Security) keyIDLen() int {
	return [4]int{0, 1, 5, 9}[s.KeyIDMode&3]
}

// Len returns the encoded length of the header.
func (h *Header) Len() int {
	n := 2
	if !h.NoSequence {
		n++
	}
	dp, sp := h.panIDs()
	if dp {
		n += 2
	}
	if sp {
		n += 2
	}
	n += addrLen(h.Dst.Mode) + addrLen(h.Src.Mode)
	if h.SecurityEnabled {
		n++
		if !h.Security.NoCounter {
			n += 4
		}
		n += h.Security.keyIDLen()
	}
	return n
}

// Encode writes the header to b and returns its length.
func (h *Header) Encode(b []byte) (int, error) {
	if h.Version > Version2015 {
		return 0, ErrFrameVersion
	}
	if h.Dst.Mode == 1 || h.Src.Mode == 1 || h.Dst.Mode > AddrExt || h.Src.Mode > AddrExt {
		return 0, ErrAddressMode
	}
	if (h.NoSequence || h.IEPresent) && h.Version != Version2015 {
		return 0, ErrFrameVersion
	}
	n := h.Len()
	if len(b) < n {
		return 0, ErrShortBuffer
	}
	fc := uint16(h.Type&7) |
		uint16(h.Dst.Mode)<<10 | uint16(h.Version)<<12 | uint16(h.Src.Mode)<<14
	fc |= flag(h.SecurityEnabled, 1<<3) | flag(h.FramePending, 1<<4) |
		flag(h.AckRequest, 1<<5) | flag(h.PANIDCompression, 1<<6) |
		flag(h.NoSequence, 1<<8) | flag(h.IEPresent, 1<<9)
	putU16(b, fc)
	i := 2
	if !h.NoSequence {
		b[i] = h.Seq
		i++
	}
	dp, sp := h.panIDs()
	if dp {
		putU16(b[i:], h.Dst.PANID)
		i += 2
	}
	i += putAddr(b[i:], &h.Dst)
	if sp {
		putU16(b[i:], h.Src.PANID)
		i += 2
	}
	i += putAddr(b[i:], &h.Src)
	if h.SecurityEnabled {
		s := &h.Security
		b[i] = s.Level&7 | (s.KeyIDMode&3)<<3 | byte(flag(s.NoCounter, 1<<5))
		i++
		if !s.NoCounter {
			putU32(b[i:], s.FrameCounter)
			i += 4
		}
		switch s.KeyIDMode & 3 {
		case 2:
			putU32(b[i:], uint32(s.KeySource))
			i += 4
		case 3:
			putU64(b[i:], s.KeySource)
			i += 8
		}
		if s.KeyIDMode&3 != 0 {
			b[i] = s.KeyIndex
			i++
		}
	}
	return i, nil
}

// Decode reads the header from frame b, which has no FCS, and returns its
// length. The payload follows it.
func (h *Header) Decode(b []byte) (int, error) {
	if len(b) < 2 {
		return 0, ErrInvalidFrame
	}
	fc := getU16(b)
	*h = Header{
		Type:             FrameType(fc & 7),
		SecurityEnabled:  fc&(1<<3) != 0,
		FramePending:     fc&(1<<4) != 0,
		AckRequest:       fc&(1<<5) != 0,
		PANIDCompression: fc&(1<<6) != 0,
		Version:          FrameVersion(fc>>12) & 3,
		Dst:              Address{Mode: AddrMode(fc>>10) & 3},
		Src:              Address{Mode: AddrMode(fc>>14) & 3},
	}
	if h.Version > Version2015 {
		return 0, ErrFrameVersion
	}
	if h.Dst.Mode == 1 || h.Src.Mode == 1 {
		return 0, ErrAddressMode
	}
	if h.Version == Version2015 {
		h.NoSequence = fc&(1<<8) != 0
		h.IEPresent = fc&(1<<9) != 0
	}
	sec := h.SecurityEnabled
	h.SecurityEnabled = false
	n := h.Len()
	h.SecurityEnabled = sec
	if len(b) < n+boolInt(sec) {
		return 0, ErrInvalidFrame
	}
	i := 2
	if !h.NoSequence {
		h.Seq = b[i]
		i++
	}
	dp, sp := h.panIDs()
	if dp {
		h.Dst.PANID = getU16(b[i:])
		i += 2
	}
	i += getAddr(b[i:], &h.Dst)
	if sp {
		h.Src.PANID = getU16(b[i:])
		i += 2
	} else if h.Src.Mode != AddrNone {
		h.Src.PANID = h.Dst.PANID
	}
	i += getAddr(b[i:], &h.Src)
	if h.SecurityEnabled {
		s := &h.Security
		sc := b[i]
		s.Level = sc & 7
		s.KeyIDMode = (sc >> 3) & 3
		s.NoCounter = sc&(1<<5) != 0
		i++
		if extra := s.keyIDLen() + 4 - 4*boolInt(s.NoCounter); len(b) < i+extra {
			return 0, ErrSecurityLevel
		}
		if !s.NoCounter {
			s.FrameCounter = getU32(b[i:])
			i += 4
		}
		switch s.KeyIDMode {
		case 2:
			s.KeySource = uint64(getU32(b[i:]))
			i += 4
		case 3:
			s.KeySource = getU64(b[i:])
			i += 8
		}
		if s.KeyIDMode != 0 {
			s.KeyIndex = b[i]
			i++
		}
	}
	if h.IEPresent {
		start := i
		for {
			// Header IE descriptor, section 7.4.2.1.
			if len(b) < i+2 {
				return 0, ErrInvalidFrame
			}
			d := getU16(b[i:])
			l, id := int(d&0x7f), (d>>7)&0xff
			i += 2 + l
			if len(b) < i {
				return 0, ErrInvalidFrame
			}
			// HT1 and HT2 end the header IEs.
			if id == 0x7e || id == 0x7f {
				break
			}
		}
		h.HeaderIEs = b[start:i]
	}
	return i, nil
}

// Frame is a decoded frame. Payload points into the buffer it was decoded from.
type Frame struct {
	Header
	Payload []byte
	RSSI    int8
	LQI     uint8
}

// Decode reads a frame without its FCS.
func (f *Frame) Decode(b []byte) error {
	n, err := f.Header.Decode(b)
	if err != nil {
		return err
	}
	f.Payload = b[n:]
	return nil
}

// EncodeFrame writes header h and payload to b and returns the frame length,
// without the FCS.
func EncodeFrame(b []byte, h *Header, payload []byte) (int, error) {
	if h.Len()+len(payload) > MaxFrame {
		return 0, ErrFrameTooLong
	}
	n, err := h.Encode(b)
	if err != nil {
		return 0, err
	}
	if len(b) < n+len(payload) {
		return 0, ErrShortBuffer
	}
	return n + copy(b[n:], payload), nil
}

func putAddr(b []byte, a *Address) int {
	switch a.Mode {
	case AddrShort:
		putU16(b, a.Short)
		return 2
	case AddrExt:
		putU64(b, a.Ext)
		return 8
	}
	return 0
}

func getAddr(b []byte, a *Address) int {
	switch a.Mode {
	case AddrShort:
		a.Short = getU16(b)
		return 2
	case AddrExt:
		a.Ext = getU64(b)
		return 8
	}
	return 0
}

func flag(b bool, v uint16) uint16 {
	if b {
		return v
	}
	return 0
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func putU16(b []byte, v uint16) {
	b[0], b[1] = byte(v), byte(v>>8)
}

func putU32(b []byte, v uint32) {
	b[0], b[1], b[2], b[3] = byte(v), byte(v>>8), byte(v>>16), byte(v>>24)
}

func putU64(b []byte, v uint64) {
	putU32(b, uint32(v))
	putU32(b[4:], uint32(v>>32))
}

func getU16(b []byte) uint16 {
	return uint16(b[0]) | uint16(b[1])<<8
}

func getU32(b []byte) uint32 {
	return uint32(b[0]) | uint32(b[1])<<8 | uint32(b[2])<<16 | uint32(b[3])<<24
}

func getU64(b []byte) uint64 {
	return uint64(getU32(b)) | uint64(getU32(b[4:]))<<32
}
