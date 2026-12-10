package ieee802154

import (
	"errors"
	"time"
)

var (
	ErrChannelAccessFailure = errors.New("ieee802154: channel access failure")
	ErrNoData               = errors.New("ieee802154: no data")
	ErrNoAssocResponse      = errors.New("ieee802154: no association response")
)

const (
	// symbolTime is one O-QPSK symbol at 2.4 GHz, section 12.2.
	symbolTime = 16 * time.Microsecond
	// unitBackoff is aUnitBackoffPeriod, section 8.4.2.
	unitBackoff = 20 * symbolTime
	// baseSuperframe is aBaseSuperframeDuration, section 8.4.2.
	baseSuperframe = 960 * symbolTime

	MaxBeaconPayload = 52
)

// Config holds MAC attributes from section 8.4.3. Start from DefaultConfig.
type Config struct {
	MaxFrameRetries uint8
	MaxCSMABackoffs uint8
	MinBE           uint8
	MaxBE           uint8
	// ResponseWaitTime is macResponseWaitTime, the wait before the poll for an
	// association response.
	ResponseWaitTime time.Duration
	// FrameWaitTime is how long to wait for data after an ACK with the frame
	// pending bit set.
	FrameWaitTime time.Duration
}

// DefaultConfig returns the default MAC attributes from table 8-94.
func DefaultConfig() Config {
	return Config{
		MaxFrameRetries:  3,
		MaxCSMABackoffs:  4,
		MinBE:            3,
		MaxBE:            5,
		ResponseWaitTime: 32 * baseSuperframe,
		FrameWaitTime:    50 * time.Millisecond,
	}
}

// PANDescriptor describes a PAN found by ActiveScan, section 8.2.10.2.
type PANDescriptor struct {
	Channel    uint8
	Coord      Address
	Superframe Superframe
	RSSI       int8
	LQI        uint8
	Payload    [MaxBeaconPayload]byte
	PayloadLen uint8
}

// BeaconPayload returns the beacon payload, which holds the Zigbee or Thread
// network information.
func (d *PANDescriptor) BeaconPayload() []byte {
	return d.Payload[:d.PayloadLen]
}

// MAC is the MAC layer of a device on one radio. It is not safe for use by
// more than one goroutine.
type MAC struct {
	radio   Radio
	cfg     Config
	channel uint8
	panID   uint16
	short   uint16
	ext     uint64
	seq     uint8
	rnd     uint32
	tx      [MaxFrame]byte
	rx      [MaxPSDU]byte
}

// New returns a MAC with extended address ext and no PAN.
func New(r Radio, ext uint64, cfg Config) *MAC {
	m := &MAC{radio: r, cfg: cfg, ext: ext, rnd: uint32(ext) ^ uint32(ext>>32) | 1}
	m.seq = uint8(m.random())
	r.SetExtAddr(ext)
	m.SetPANID(BroadcastPANID)
	m.SetShortAddr(BroadcastShort)
	return m
}

// ExtAddr returns the 64 bit extended address.
func (m *MAC) ExtAddr() uint64 { return m.ext }

// ShortAddr returns the 16 bit short address, or BroadcastShort before one is set.
func (m *MAC) ShortAddr() uint16 { return m.short }

// PANID returns the PAN ID, or BroadcastPANID when not in a PAN.
func (m *MAC) PANID() uint16 { return m.panID }

// Channel returns the current channel, or zero before one is set.
func (m *MAC) Channel() uint8 { return m.channel }

// SetPANID sets the PAN ID on the MAC and the radio.
func (m *MAC) SetPANID(id uint16) {
	m.panID = id
	m.radio.SetPANID(id)
}

// SetShortAddr sets the short address on the MAC and the radio.
func (m *MAC) SetShortAddr(addr uint16) {
	m.short = addr
	m.radio.SetShortAddr(addr)
}

// SetChannel tunes the radio to ch, 11 to 26.
func (m *MAC) SetChannel(ch uint8) error {
	if err := m.radio.SetChannel(ch); err != nil {
		return err
	}
	m.channel = ch
	return nil
}

// SrcAddr returns the address this device sends from, its short address if
// it has one or else its extended address.
func (m *MAC) SrcAddr() Address {
	if m.short < NoShortAddr {
		return ShortAddress(m.panID, m.short)
	}
	return ExtAddress(m.panID, m.ext)
}

// Send sets the sequence number in h, then sends the frame with CSMA-CA and,
// when h asks for an ACK, retries.
func (m *MAC) Send(h *Header, payload []byte) error {
	if !h.NoSequence {
		h.Seq = m.seq
		m.seq++
	}
	n, err := EncodeFrame(m.tx[:], h, payload)
	if err != nil {
		return err
	}
	return m.transmit(m.tx[:n], h.AckRequest)
}

// SendSecured is Send with frame security, section 9.2.1. h.Security holds
// the level, key ID and frame counter, and b holds the key.
func (m *MAC) SendSecured(h *Header, payload []byte, b Block) error {
	h.SecurityEnabled = true
	level := h.Security.Level
	mic := MICLen(level)
	if level == 0 || h.Version == Version2003 {
		return ErrSecurityLevel
	}
	if !h.NoSequence {
		h.Seq = m.seq
		m.seq++
	}
	if h.Len()+len(payload)+mic > MaxFrame {
		return ErrFrameTooLong
	}
	hn, err := h.Encode(m.tx[:])
	if err != nil {
		return err
	}
	end := hn + copy(m.tx[hn:], payload)
	nonce := Nonce(m.ext, h.Security.FrameCounter, level)
	a, c := m.tx[:hn], m.tx[hn:end]
	if !encrypts(level) {
		a, c = m.tx[:end], nil
	}
	SealCCM(b, &nonce, a, c, m.tx[end:end+mic])
	return m.transmit(m.tx[:end+mic], h.AckRequest)
}

// transmit sends frame with CSMA-CA and retries when it asks for an ACK.
func (m *MAC) transmit(frame []byte, ack bool) error {
	retries := 0
	if ack {
		retries = int(m.cfg.MaxFrameRetries)
	}
	for i := 0; ; i++ {
		err := m.csma(frame)
		if err != ErrNoAck || i >= retries {
			return err
		}
	}
}

// csma follows the unslotted CSMA-CA algorithm, section 6.2.5.1.
func (m *MAC) csma(frame []byte) error {
	be := m.cfg.MinBE
	for nb := 0; ; nb++ {
		if n := m.random() & (1<<be - 1); n > 0 {
			time.Sleep(time.Duration(n) * unitBackoff)
		}
		err := m.radio.Transmit(frame, true)
		if err != ErrChannelBusy {
			return err
		}
		if nb >= int(m.cfg.MaxCSMABackoffs) {
			return ErrChannelAccessFailure
		}
		if be < m.cfg.MaxBE {
			be++
		}
	}
}

// Receive waits for a frame and decodes it into f. f.Payload points into a
// buffer that the next Receive reuses. A zero timeout waits forever.
func (m *MAC) Receive(f *Frame, timeout time.Duration) error {
	var deadline time.Time
	if timeout > 0 {
		deadline = time.Now().Add(timeout)
	}
	for {
		left := time.Duration(0)
		if timeout > 0 {
			if left = time.Until(deadline); left <= 0 {
				return ErrTimeout
			}
		}
		info, err := m.radio.Receive(m.rx[:], left)
		if err != nil {
			return err
		}
		if info.Length > len(m.rx) || f.Decode(m.rx[:info.Length]) != nil {
			continue
		}
		f.RSSI, f.LQI = info.RSSI, info.LQI
		return nil
	}
}

// SendCommand sends a MAC command frame in the 2003 frame format, which
// Zigbee uses.
func (m *MAC) SendCommand(dst, src Address, ack bool, payload []byte) error {
	h := Header{
		Type:             FrameCommand,
		AckRequest:       ack,
		PANIDCompression: dst.Mode != AddrNone && src.Mode != AddrNone && dst.PANID == src.PANID,
		Dst:              dst,
		Src:              src,
	}
	return m.Send(&h, payload)
}

// Poll sends a data request to coord, section 6.3.4. When the ACK has the
// frame pending bit set it waits for the frame and returns true.
func (m *MAC) Poll(coord Address, f *Frame) (bool, error) {
	src := m.SrcAddr()
	src.PANID = coord.PANID
	if err := m.SendCommand(coord, src, true, []byte{byte(CmdDataRequest)}); err != nil {
		return false, err
	}
	if !m.radio.AckFramePending() {
		return false, nil
	}
	deadline := time.Now().Add(m.cfg.FrameWaitTime)
	for {
		left := time.Until(deadline)
		if left <= 0 {
			return false, ErrNoData
		}
		if err := m.Receive(f, left); err != nil {
			if err == ErrTimeout {
				return false, ErrNoData
			}
			return false, err
		}
		if (f.Type == FrameData || f.Type == FrameCommand) && m.isForMe(&f.Dst) {
			return true, nil
		}
	}
}

func (m *MAC) isForMe(a *Address) bool {
	switch a.Mode {
	case AddrShort:
		return a.Short == m.short || a.Short == BroadcastShort
	case AddrExt:
		return a.Ext == m.ext
	}
	return false
}

// ActiveScan collects beacons from each channel into out, section 6.3.1.2. It
// listens aBaseSuperframeDuration * (2^scanDuration + 1) per channel.
func (m *MAC) ActiveScan(channels uint32, scanDuration uint8, out []PANDescriptor) (int, error) {
	pan, ch := m.panID, m.channel
	m.SetPANID(BroadcastPANID)
	n, err := m.activeScan(channels, scanDuration, out)
	m.SetPANID(pan)
	if ch != 0 {
		m.SetChannel(ch)
	}
	return n, err
}

func (m *MAC) activeScan(channels uint32, scanDuration uint8, out []PANDescriptor) (int, error) {
	wait := baseSuperframe * time.Duration(1<<scanDuration+1)
	count := 0
	var f Frame
	for c := uint8(11); c <= 26; c++ {
		if channels&(1<<c) == 0 {
			continue
		}
		if err := m.SetChannel(c); err != nil {
			return count, err
		}
		dst := ShortAddress(BroadcastPANID, BroadcastShort)
		err := m.SendCommand(dst, Address{}, false, []byte{byte(CmdBeaconRequest)})
		if err == ErrChannelAccessFailure {
			continue
		}
		if err != nil {
			return count, err
		}
		deadline := time.Now().Add(wait)
		for {
			left := time.Until(deadline)
			if left <= 0 || m.Receive(&f, left) != nil {
				break
			}
			if f.Type != FrameBeacon {
				continue
			}
			sf, payload, err := DecodeBeacon(f.Payload)
			if err != nil || seen(out[:count], c, &f.Src) || count >= len(out) {
				continue
			}
			d := &out[count]
			*d = PANDescriptor{Channel: c, Coord: f.Src, Superframe: sf, RSSI: f.RSSI, LQI: f.LQI}
			d.PayloadLen = uint8(copy(d.Payload[:], payload))
			count++
		}
	}
	return count, nil
}

func seen(ds []PANDescriptor, ch uint8, a *Address) bool {
	for i := range ds {
		if ds[i].Channel == ch && ds[i].Coord == *a {
			return true
		}
	}
	return false
}

// Associate joins the PAN of coord on channel ch, section 6.3.2. On success it
// sets the short address the coordinator gave.
func (m *MAC) Associate(ch uint8, coord Address, capability Capability) (uint16, AssocStatus, error) {
	if err := m.SetChannel(ch); err != nil {
		return 0, 0, err
	}
	m.SetPANID(coord.PANID)
	m.SetShortAddr(BroadcastShort)

	src := ExtAddress(BroadcastPANID, m.ext)
	if err := m.SendCommand(coord, src, true, []byte{byte(CmdAssociationRequest), byte(capability)}); err != nil {
		return 0, 0, err
	}

	// Poll a few times within macResponseWaitTime, since many coordinators
	// answer before it ends.
	var f Frame
	const polls = 4
	for i := 0; i < polls; i++ {
		time.Sleep(m.cfg.ResponseWaitTime / polls)
		got, err := m.Poll(coord, &f)
		if err == ErrNoData || err == ErrNoAck || (err == nil && !got) {
			continue
		}
		if err != nil {
			return 0, 0, err
		}
		if f.Type != FrameCommand {
			continue
		}
		short, status, err := DecodeAssociationResponse(f.Payload)
		if err != nil {
			continue
		}
		if status == AssocSuccess {
			m.SetShortAddr(short)
		}
		return short, status, nil
	}
	return 0, 0, ErrNoAssocResponse
}

// random is a xorshift32 generator for the backoff delays.
func (m *MAC) random() uint32 {
	x := m.rnd
	x ^= x << 13
	x ^= x >> 17
	x ^= x << 5
	m.rnd = x
	return x
}
