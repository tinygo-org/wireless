// Package mle reads and writes Thread Mesh Link Establishment messages, from
// the Thread 1.1 specification chapter 4.
package mle

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"errors"

	"tinygo.org/x/wireless/ieee802154"
)

var (
	ErrInvalid  = errors.New("mle: invalid message")
	ErrSecurity = errors.New("mle: bad MIC")
	ErrShort    = errors.New("mle: buffer too short")
)

const (
	Port     = 19788
	HopLimit = 255

	// SuiteSecured and SuiteNone are the first byte of a message.
	SuiteSecured = 0
	SuiteNone    = 255

	// HeaderLen is the suite byte and the security header with key ID mode 2.
	HeaderLen = 11
	MICLen    = 4
	// securityControl is level ENC-MIC-32 and key ID mode 2.
	securityControl = 5 | 2<<3
	securityLevel   = 5
)

// Command is the MLE command type.
type Command uint8

const (
	CmdLinkRequest         Command = 0
	CmdLinkAccept          Command = 1
	CmdLinkAcceptRequest   Command = 2
	CmdLinkReject          Command = 3
	CmdAdvertisement       Command = 4
	CmdDataRequest         Command = 7
	CmdDataResponse        Command = 8
	CmdParentRequest       Command = 9
	CmdParentResponse      Command = 10
	CmdChildIDRequest      Command = 11
	CmdChildIDResponse     Command = 12
	CmdChildUpdateRequest  Command = 13
	CmdChildUpdateResponse Command = 14
	CmdAnnounce            Command = 15
	CmdDiscoveryRequest    Command = 16
	CmdDiscoveryResponse   Command = 17
)

// TLV types.
const (
	TLVSourceAddress       = 0
	TLVMode                = 1
	TLVTimeout             = 2
	TLVChallenge           = 3
	TLVResponse            = 4
	TLVLinkFrameCounter    = 5
	TLVMLEFrameCounter     = 8
	TLVRoute64             = 9
	TLVAddress16           = 10
	TLVLeaderData          = 11
	TLVNetworkData         = 12
	TLVRequest             = 13
	TLVScanMask            = 14
	TLVConnectivity        = 15
	TLVLinkMargin          = 16
	TLVStatus              = 17
	TLVVersion             = 18
	TLVAddressRegistration = 19
	TLVChannel             = 20
	TLVPANID               = 21
	TLVActiveTimestamp     = 22
	TLVPendingTimestamp    = 23
	TLVActiveDataset       = 24
	TLVPendingDataset      = 25
)

// Mode TLV bits.
const (
	ModeRxOnWhenIdle    = 1 << 3
	ModeReserved        = 1 << 2
	ModeFullThread      = 1 << 1
	ModeFullNetworkData = 1 << 0
)

// Scan Mask TLV bits.
const (
	ScanRouters    = 0x80
	ScanEndDevices = 0x40
)

// Version is the Version TLV value of Thread 1.1.
const Version = 2

// LeaderData is the Leader Data TLV.
type LeaderData struct {
	PartitionID       uint32
	Weighting         uint8
	DataVersion       uint8
	StableDataVersion uint8
	LeaderRouterID    uint8
}

// DecodeLeaderData reads a Leader Data TLV value.
func DecodeLeaderData(v []byte) (LeaderData, bool) {
	if len(v) < 8 {
		return LeaderData{}, false
	}
	return LeaderData{binary.BigEndian.Uint32(v), v[4], v[5], v[6], v[7]}, true
}

// Append adds the leader data as a TLV to b.
func (l *LeaderData) Append(b []byte) []byte {
	b = append(b, TLVLeaderData, 8)
	b = binary.BigEndian.AppendUint32(b, l.PartitionID)
	return append(b, l.Weighting, l.DataVersion, l.StableDataVersion, l.LeaderRouterID)
}

// AppendTLV adds a TLV to b.
func AppendTLV(b []byte, typ uint8, value ...byte) []byte {
	b = append(b, typ, byte(len(value)))
	return append(b, value...)
}

// AppendU16 adds a TLV with a 16 bit value.
func AppendU16(b []byte, typ uint8, v uint16) []byte {
	return append(b, typ, 2, byte(v>>8), byte(v))
}

// AppendU32 adds a TLV with a 32 bit value.
func AppendU32(b []byte, typ uint8, v uint32) []byte {
	b = append(b, typ, 4)
	return binary.BigEndian.AppendUint32(b, v)
}

// Find returns the value of the first TLV of typ in tlvs.
func Find(tlvs []byte, typ uint8) ([]byte, bool) {
	for len(tlvs) >= 2 {
		l := int(tlvs[1])
		if len(tlvs) < 2+l {
			return nil, false
		}
		if tlvs[0] == typ {
			return tlvs[2 : 2+l], true
		}
		tlvs = tlvs[2+l:]
	}
	return nil, false
}

// FindU16 returns a TLV with a 16 bit value.
func FindU16(tlvs []byte, typ uint8) (uint16, bool) {
	v, ok := Find(tlvs, typ)
	if !ok || len(v) < 2 {
		return 0, false
	}
	return binary.BigEndian.Uint16(v), true
}

// FindU32 returns a TLV with a 32 bit value.
func FindU32(tlvs []byte, typ uint8) (uint32, bool) {
	v, ok := Find(tlvs, typ)
	if !ok || len(v) < 4 {
		return 0, false
	}
	return binary.BigEndian.Uint32(v), true
}

// Keys derives the MLE key and the MAC key from the network key, Thread
// specification section 7.1.4.
func Keys(networkKey *[16]byte, keySeq uint32) (mleKey, macKey [16]byte) {
	h := hmac.New(sha256.New, networkKey[:])
	var seq [4]byte
	binary.BigEndian.PutUint32(seq[:], keySeq)
	h.Write(seq[:])
	h.Write([]byte("Thread"))
	var sum [32]byte
	h.Sum(sum[:0])
	return [16]byte(sum[:16]), [16]byte(sum[16:])
}

// KeyIndex is the key index of a key sequence in MAC and MLE frames.
func KeyIndex(keySeq uint32) uint8 {
	return uint8(keySeq&0x7f) + 1
}

// Header is the security header of a secured message.
type Header struct {
	FrameCounter uint32
	KeySeq       uint32
}

// AppendHeader adds the suite byte and the security header to b.
func (h *Header) AppendHeader(b []byte) []byte {
	b = append(b, SuiteSecured, securityControl)
	b = binary.LittleEndian.AppendUint32(b, h.FrameCounter)
	b = binary.BigEndian.AppendUint32(b, h.KeySeq)
	return append(b, KeyIndex(h.KeySeq))
}

// DecodeHeader reads the header of a secured message.
func DecodeHeader(msg []byte) (Header, error) {
	if len(msg) < HeaderLen+1+MICLen || msg[0] != SuiteSecured || msg[1] != securityControl {
		return Header{}, ErrInvalid
	}
	return Header{binary.LittleEndian.Uint32(msg[2:]), binary.BigEndian.Uint32(msg[6:])}, nil
}

// authData is the IPv6 source, the IPv6 destination and the security header.
func authData(a *[42]byte, msg []byte, src, dst *[16]byte) {
	copy(a[:16], src[:])
	copy(a[16:32], dst[:])
	copy(a[32:], msg[1:HeaderLen])
}

// Seal encrypts msg after its header in place and appends the MIC. ext is the
// extended address of this device, and msg needs MICLen spare capacity.
func Seal(b ieee802154.Block, msg []byte, src, dst *[16]byte, ext uint64) ([]byte, error) {
	if len(msg) <= HeaderLen || msg[0] != SuiteSecured || msg[1] != securityControl || cap(msg)-len(msg) < MICLen {
		return nil, ErrShort
	}
	var a [42]byte
	authData(&a, msg, src, dst)
	n := ieee802154.Nonce(ext, binary.LittleEndian.Uint32(msg[2:]), securityLevel)
	out := msg[:len(msg)+MICLen]
	ieee802154.SealCCM(b, &n, a[:], msg[HeaderLen:], out[len(msg):])
	return out, nil
}

// Open checks the MIC of msg from the sender with extended address ext and
// decrypts it in place. It returns the command and its TLVs.
func Open(b ieee802154.Block, msg []byte, src, dst *[16]byte, ext uint64) (Command, []byte, error) {
	h, err := DecodeHeader(msg)
	if err != nil {
		return 0, nil, err
	}
	var a [42]byte
	authData(&a, msg, src, dst)
	n := ieee802154.Nonce(ext, h.FrameCounter, securityLevel)
	end := len(msg) - MICLen
	if !ieee802154.OpenCCM(b, &n, a[:], msg[HeaderLen:end], msg[end:]) {
		return 0, nil, ErrSecurity
	}
	return Command(msg[HeaderLen]), msg[HeaderLen+1 : end], nil
}
