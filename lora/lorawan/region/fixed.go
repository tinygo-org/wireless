package region

// fixedParams describes a region with 64 channels of 125 kHz and 8 of 500 kHz,
// such as US915 and AU915.
type fixedParams struct {
	dataRates            []DataRate
	maxPayload           []uint8
	up125Start, up125Stp uint32
	up500Start, up500Stp uint32
	downStart, downStp   uint32
	max125DR             uint8
	dr500                uint8
	join125DR            uint8
	defaultDR            uint8
	rx1DR                [][6]uint8
	maxRX1DROffset       uint8
	rx2Freq              uint32
	rx2DR                uint8
	maxEIRP              int8
	maxPowerIndex        uint8
	freqMin, freqMax     uint32

	// Uplink dwell time limits for regions with TxParamSetupReq.
	txParamSetup    bool
	dwell           bool
	maxPayloadDwell []uint8
	minDRDwell      uint8
}

const fixedChannels = 72

type fixedPlan struct {
	p       *fixedParams
	subBand uint8
	mask    ChannelMask
	r       rng
	dwell   bool
	maxEIRP int8
}

func (f *fixedPlan) init(p *fixedParams, subBand uint8) {
	f.p = p
	if subBand > 8 {
		subBand = 0
	}
	f.subBand = subBand
	f.dwell = p.dwell
	f.maxEIRP = p.maxEIRP
	f.r.seed()
	f.DefaultChannels()
}

func (f *fixedPlan) DataRate(dr uint8) (DataRate, bool) {
	if int(dr) >= len(f.p.dataRates) || f.p.dataRates[dr].SpreadingFactor == 0 {
		return DataRate{}, false
	}
	return f.p.dataRates[dr], true
}

// DownlinkDataRate allows DR8 to DR13, RP002-1.0.4 US902-928 and AU915-928
// data rates.
func (f *fixedPlan) DownlinkDataRate(dr uint8) bool {
	_, ok := f.DataRate(dr)
	return ok && dr >= 8
}

func (f *fixedPlan) MaxPayload(dr uint8) uint8 {
	m := f.p.maxPayload
	if f.dwell {
		m = f.p.maxPayloadDwell
	}
	if int(dr) >= len(m) {
		return 0
	}
	return m[dr]
}

func (f *fixedPlan) DefaultDataRate() uint8 { return f.p.defaultDR }

func (f *fixedPlan) MinDataRate() uint8 {
	if f.dwell {
		return f.p.minDRDwell
	}
	return 0
}

func (f *fixedPlan) TxPower(index uint8) (int8, bool) {
	if index > f.p.maxPowerIndex {
		return 0, false
	}
	return f.maxEIRP - 2*int8(index), true
}

func (f *fixedPlan) Freq(raw uint32) (uint32, bool) {
	hz := raw * 100
	return hz, hz >= f.p.freqMin && hz <= f.p.freqMax
}

func (f *fixedPlan) freq(ch int) uint32 {
	if ch < 64 {
		return f.p.up125Start + uint32(ch)*f.p.up125Stp
	}
	return f.p.up500Start + uint32(ch-64)*f.p.up500Stp
}

func (f *fixedPlan) usable(ch int, m *ChannelMask, dr uint8) bool {
	if !m.Has(ch) {
		return false
	}
	if ch < 64 {
		return dr <= f.p.max125DR
	}
	return dr == f.p.dr500
}

// JoinChannel alternates a random 125 kHz channel and the 500 kHz channel of a
// sub-band, and goes through all sub-bands unless one is set, RP002-1.0.4
// US902-928 join-request.
func (f *fixedPlan) JoinChannel(attempt int) (uint32, uint8) {
	sb := (attempt / 2) % 8
	if f.subBand > 0 {
		sb = int(f.subBand - 1)
	}
	if attempt%2 == 0 {
		return f.freq(sb*8 + f.r.intn(8)), f.p.join125DR
	}
	return f.freq(64 + sb), f.p.dr500
}

func (f *fixedPlan) UplinkChannel(dr uint8) (uint32, bool) {
	n := 0
	for ch := range fixedChannels {
		if f.usable(ch, &f.mask, dr) {
			n++
		}
	}
	if n == 0 {
		return 0, false
	}
	k := f.r.intn(n)
	for ch := range fixedChannels {
		if f.usable(ch, &f.mask, dr) {
			if k == 0 {
				return f.freq(ch), true
			}
			k--
		}
	}
	return 0, false
}

// channel returns the channel number of an uplink frequency.
func (f *fixedPlan) channel(freq uint32) int {
	if freq >= f.p.up125Start && (freq-f.p.up125Start)%f.p.up125Stp == 0 {
		if ch := int((freq - f.p.up125Start) / f.p.up125Stp); ch < 64 {
			return ch
		}
	}
	return 64 + int((freq-f.p.up500Start)/f.p.up500Stp)
}

// RX1 uses downlink channel (uplink channel mod 8) and the RX1 data rate table.
func (f *fixedPlan) RX1(upFreq uint32, dr, offset uint8) (uint32, uint8) {
	freq := f.p.downStart + uint32(f.channel(upFreq)%8)*f.p.downStp
	if int(dr) >= len(f.p.rx1DR) || offset > f.p.maxRX1DROffset {
		return freq, f.p.rx2DR
	}
	return freq, f.p.rx1DR[dr][offset]
}

func (f *fixedPlan) MaxRX1DROffset() uint8 { return f.p.maxRX1DROffset }

func (f *fixedPlan) RX2() (uint32, uint8) { return f.p.rx2Freq, f.p.rx2DR }

// ApplyCFList sets the channel mask from a type 1 CFList, TS001-1.0.4 section 6.2.5.
func (f *fixedPlan) ApplyCFList(cf *[16]byte) {
	if cf[15] != 1 {
		return
	}
	var m ChannelMask
	for i := range m {
		m[i] = uint16(cf[2*i]) | uint16(cf[2*i+1])<<8
	}
	m[4] &= 0xff
	f.mask = m
}

func (f *fixedPlan) Mask() ChannelMask { return f.mask }

// ApplyChMask handles ChMaskCntl 0 to 7, RP002-1.0.4 US902-928 LinkAdrReq. Bits
// for channels 72 to 79 stay in m, so CheckMask rejects them.
func (f *fixedPlan) ApplyChMask(m *ChannelMask, cntl uint8, mask uint16) bool {
	switch cntl {
	case 0, 1, 2, 3:
		m[cntl] = mask
	case 4:
		m[4] = mask
	case 5:
		for b := range 8 {
			on := mask&(1<<b) != 0
			for ch := b * 8; ch < b*8+8; ch++ {
				m.Set(ch, on)
			}
			m.Set(64+b, on)
		}
	case 6, 7:
		var v uint16
		if cntl == 6 {
			v = 0xffff
		}
		*m = ChannelMask{v, v, v, v, mask}
	default:
		return false
	}
	return true
}

func (f *fixedPlan) CheckMask(m *ChannelMask, dr uint8) (maskOK, drOK bool) {
	maskOK = m[0]|m[1]|m[2]|m[3]|m[4] != 0 && m[4]&0xff00 == 0
	if f.MaxPayload(dr) == 0 {
		return maskOK, false
	}
	n := 0
	for ch := range fixedChannels {
		if f.usable(ch, m, dr) {
			n++
		}
	}
	// FCC 15.247(f) needs at least two 125 kHz channels, as region_us_915.c in
	// Semtech LoRa Basics Modem.
	if dr <= f.p.max125DR {
		return maskOK, n >= 2
	}
	return maskOK, n > 0
}

func (f *fixedPlan) SetMask(m *ChannelMask) { f.mask = *m }

// DefaultChannels enables the sub-band, or all channels when none is set.
func (f *fixedPlan) DefaultChannels() {
	if f.subBand == 0 {
		f.mask = ChannelMask{0xffff, 0xffff, 0xffff, 0xffff, 0xff}
		return
	}
	f.mask = ChannelMask{}
	sb := int(f.subBand - 1)
	for ch := sb * 8; ch < sb*8+8; ch++ {
		f.mask.Set(ch, true)
	}
	f.mask.Set(64+sb, true)
}

func (f *fixedPlan) NewChannel(index uint8, raw uint32, minDR, maxDR uint8) (bool, bool) {
	return false, false
}

func (f *fixedPlan) DlChannel(index uint8, raw uint32) (bool, bool) { return false, false }

// maxEIRPs maps the MaxEIRP field of TxParamSetupReq to dBm, TS001-1.0.4
// TxParamSetupReq.
var maxEIRPs = [16]int8{8, 10, 12, 13, 14, 16, 18, 20, 21, 24, 26, 27, 29, 30, 33, 36}

// TxParamSetup sets the uplink dwell time and the max EIRP.
func (f *fixedPlan) TxParamSetup(param uint8) bool {
	if !f.p.txParamSetup {
		return false
	}
	f.dwell = param&0x10 != 0
	f.maxEIRP = maxEIRPs[param&0x0f]
	return true
}

func (f *fixedPlan) Band(freq uint32) (int, uint16) { return 0, 0 }
