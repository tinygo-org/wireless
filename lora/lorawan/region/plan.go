package region

import "math/rand/v2"

// DataRate is the LoRa modulation of a LoRaWAN data rate.
type DataRate struct {
	SpreadingFactor uint8
	Bandwidth       uint8
	CodingRate      uint8
}

// ChannelMask has one bit for each uplink channel. Bit i of word i/16 is
// channel i.
type ChannelMask [5]uint16

func (m *ChannelMask) Has(ch int) bool { return m[ch/16]&(1<<(ch%16)) != 0 }

func (m *ChannelMask) Set(ch int, on bool) {
	if on {
		m[ch/16] |= 1 << (ch % 16)
	} else {
		m[ch/16] &^= 1 << (ch % 16)
	}
}

// Plan is the channel plan of a region, from RP002-1.0.4. Frequencies are in
// Hz. Raw frequencies come from MAC commands and CFList. A Plan does not
// allocate after Reset.
type Plan interface {
	// Reset sets the default channels.
	Reset()
	// DataRate returns the modulation of an uplink or downlink data rate.
	DataRate(dr uint8) (DataRate, bool)
	// DownlinkDataRate reports if dr can be used for a downlink.
	DownlinkDataRate(dr uint8) bool
	// MaxPayload returns the largest MACPayload for an uplink data rate, or 0.
	MaxPayload(dr uint8) uint8
	// DefaultDataRate is the uplink data rate after a join.
	DefaultDataRate() uint8
	// MinDataRate is the lowest uplink data rate in use.
	MinDataRate() uint8
	// TxPower returns the EIRP in dBm for a TXPower index.
	TxPower(index uint8) (int8, bool)
	// Freq converts and checks a raw frequency.
	Freq(raw uint32) (uint32, bool)
	// JoinChannel returns the channel and data rate of a join attempt.
	JoinChannel(attempt int) (freq uint32, dr uint8)
	// UplinkChannel returns a random enabled channel for dr.
	UplinkChannel(dr uint8) (uint32, bool)
	// RX1 returns the RX1 frequency and data rate for an uplink.
	RX1(upFreq uint32, dr, offset uint8) (uint32, uint8)
	// MaxRX1DROffset is the largest RX1DROffset.
	MaxRX1DROffset() uint8
	// RX2 returns the default RX2 frequency and data rate.
	RX2() (uint32, uint8)
	// ApplyCFList applies the CFList of a join accept.
	ApplyCFList(cf *[16]byte)
	// Mask returns the enabled channels.
	Mask() ChannelMask
	// ApplyChMask changes m as a LinkADRReq ChMaskCntl and ChMask say.
	ApplyChMask(m *ChannelMask, cntl uint8, mask uint16) bool
	// CheckMask reports if m enables defined channels and one of them allows dr.
	CheckMask(m *ChannelMask, dr uint8) (maskOK, drOK bool)
	// SetMask enables the channels in m.
	SetMask(m *ChannelMask)
	// DefaultChannels enables the default channels again.
	DefaultChannels()
	// NewChannel adds, changes or removes a channel for a NewChannelReq.
	NewChannel(index uint8, raw uint32, minDR, maxDR uint8) (freqOK, drOK bool)
	// DlChannel sets the RX1 frequency of a channel for a DlChannelReq.
	DlChannel(index uint8, raw uint32) (freqOK, exists bool)
	// TxParamSetup applies a TxParamSetupReq. It is false when the region
	// does not support it.
	TxParamSetup(param uint8) bool
	// Band returns the sub-band of a frequency, below MaxBands, and its duty
	// cycle as 1/divisor. A divisor of 0 is no limit.
	Band(freq uint32) (band int, divisor uint16)
}

// MaxBands is the most sub-bands of a region.
const MaxBands = 8

// rng is a xorshift32 generator for channel selection.
type rng uint32

// seed does not use crypto/rand, which panics on chips such as rp2040. See
// src/crypto/rand/rand_baremetal.go and src/runtime/rand_hwrng.go in TinyGo.
func (r *rng) seed() {
	*r = rng(rand.Uint32() | 1)
}

func (r *rng) intn(n int) int {
	x := uint32(*r)
	x ^= x << 13
	x ^= x >> 17
	x ^= x << 5
	*r = rng(x)
	return int(x % uint32(n))
}
