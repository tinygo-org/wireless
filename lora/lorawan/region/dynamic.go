package region

// dynamicParams describes a region with up to 16 channels set by the network,
// such as EU868 and WW2G4.
type dynamicParams struct {
	dataRates     []DataRate
	maxPayload    []uint8
	defaults      []uint32
	defaultMaxDR  uint8
	defaultDR     uint8
	joinDRs       []uint8
	rx2Freq       uint32
	rx2DR         uint8
	maxEIRP       int8
	maxPowerIndex uint8
	freqFactor    uint32
	freqMin       uint32
	freqMax       uint32
	txParamSetup  bool
	bands         []band
}

type band struct {
	min, max uint32
	divisor  uint16
}

type dynamicChannel struct {
	freq, dlFreq uint32
	minDR, maxDR uint8
}

type dynamicPlan struct {
	p       *dynamicParams
	ch      [16]dynamicChannel
	mask    ChannelMask
	r       rng
	maxEIRP int8
	up      int
}

func (d *dynamicPlan) init(p *dynamicParams) {
	d.p = p
	d.maxEIRP = p.maxEIRP
	d.ch = [16]dynamicChannel{}
	d.mask = ChannelMask{}
	d.up = 0
	for i, f := range p.defaults {
		d.ch[i] = dynamicChannel{freq: f, maxDR: p.defaultMaxDR}
		d.mask.Set(i, true)
	}
	d.r.seed()
}

func (d *dynamicPlan) DataRate(dr uint8) (DataRate, bool) {
	if int(dr) >= len(d.p.dataRates) {
		return DataRate{}, false
	}
	return d.p.dataRates[dr], true
}

func (d *dynamicPlan) DownlinkDataRate(dr uint8) bool {
	_, ok := d.DataRate(dr)
	return ok
}

func (d *dynamicPlan) MaxPayload(dr uint8) uint8 {
	if int(dr) >= len(d.p.maxPayload) {
		return 0
	}
	return d.p.maxPayload[dr]
}

func (d *dynamicPlan) DefaultDataRate() uint8 { return d.p.defaultDR }
func (d *dynamicPlan) MinDataRate() uint8     { return 0 }

func (d *dynamicPlan) TxPower(index uint8) (int8, bool) {
	if index > d.p.maxPowerIndex {
		return 0, false
	}
	return d.maxEIRP - 2*int8(index), true
}

func (d *dynamicPlan) Freq(raw uint32) (uint32, bool) {
	f := raw * d.p.freqFactor
	return f, f >= d.p.freqMin && f <= d.p.freqMax
}

func (d *dynamicPlan) JoinChannel(attempt int) (uint32, uint8) {
	d.up = d.r.intn(len(d.p.defaults))
	return d.p.defaults[d.up], d.p.joinDRs[attempt%len(d.p.joinDRs)]
}

func (d *dynamicPlan) usable(i int, m *ChannelMask, dr uint8) bool {
	c := &d.ch[i]
	return m.Has(i) && c.freq != 0 && dr >= c.minDR && dr <= c.maxDR
}

func (d *dynamicPlan) UplinkChannel(dr uint8) (uint32, bool) {
	n := 0
	for i := range d.ch {
		if d.usable(i, &d.mask, dr) {
			n++
		}
	}
	if n == 0 {
		return 0, false
	}
	k := d.r.intn(n)
	for i := range d.ch {
		if d.usable(i, &d.mask, dr) {
			if k == 0 {
				d.up = i
				return d.ch[i].freq, true
			}
			k--
		}
	}
	return 0, false
}

// RX1 uses the uplink channel and DR minus offset, as datarate_offsets_eu_868
// in Semtech LoRa Basics Modem. It prefers the last chosen channel, since two
// channels can share a frequency.
func (d *dynamicPlan) RX1(upFreq uint32, dr, offset uint8) (uint32, uint8) {
	f := upFreq
	if c := &d.ch[d.up]; c.freq == upFreq {
		if c.dlFreq != 0 {
			f = c.dlFreq
		}
	} else {
		for i := range d.ch {
			if d.ch[i].freq == upFreq && d.ch[i].dlFreq != 0 {
				f = d.ch[i].dlFreq
				break
			}
		}
	}
	if offset > dr {
		return f, 0
	}
	return f, dr - offset
}

func (d *dynamicPlan) MaxRX1DROffset() uint8 { return 5 }

func (d *dynamicPlan) RX2() (uint32, uint8) { return d.p.rx2Freq, d.p.rx2DR }

// ApplyCFList adds channels 3 to 7 from a type 0 CFList, TS001-1.0.4 section 6.2.5.
func (d *dynamicPlan) ApplyCFList(cf *[16]byte) {
	if cf[15] != 0 {
		return
	}
	for i := range 5 {
		raw := uint32(cf[3*i]) | uint32(cf[3*i+1])<<8 | uint32(cf[3*i+2])<<16
		ch := len(d.p.defaults) + i
		f, ok := d.Freq(raw)
		if raw == 0 || !ok {
			d.ch[ch] = dynamicChannel{}
			d.mask.Set(ch, false)
			continue
		}
		d.ch[ch] = dynamicChannel{freq: f, maxDR: d.p.defaultMaxDR}
		d.mask.Set(ch, true)
	}
}

func (d *dynamicPlan) Mask() ChannelMask { return d.mask }

func (d *dynamicPlan) defined() uint16 {
	var m uint16
	for i := range d.ch {
		if d.ch[i].freq != 0 {
			m |= 1 << i
		}
	}
	return m
}

// ApplyChMask handles ChMaskCntl 0 and 6, RP002-1.0.4 EU863-870 LinkAdrReq.
func (d *dynamicPlan) ApplyChMask(m *ChannelMask, cntl uint8, mask uint16) bool {
	switch cntl {
	case 0:
		*m = ChannelMask{mask}
	case 6:
		*m = ChannelMask{d.defined()}
	default:
		return false
	}
	return true
}

func (d *dynamicPlan) CheckMask(m *ChannelMask, dr uint8) (maskOK, drOK bool) {
	maskOK = m[0] != 0 && m[0]&^d.defined() == 0 && m[1]|m[2]|m[3]|m[4] == 0
	if d.MaxPayload(dr) == 0 {
		return maskOK, false
	}
	for i := range d.ch {
		if d.usable(i, m, dr) {
			return maskOK, true
		}
	}
	return maskOK, false
}

func (d *dynamicPlan) SetMask(m *ChannelMask) { d.mask = *m }

func (d *dynamicPlan) DefaultChannels() {
	for i := range d.p.defaults {
		d.mask.Set(i, true)
	}
}

// NewChannel can not change the default channels, RP002-1.0.4 EU863-870
// NewChannelReq.
func (d *dynamicPlan) NewChannel(index uint8, raw uint32, minDR, maxDR uint8) (freqOK, drOK bool) {
	if int(index) < len(d.p.defaults) || int(index) >= len(d.ch) {
		return false, false
	}
	drOK = minDR <= maxDR && int(maxDR) < len(d.p.dataRates)
	if raw == 0 {
		if drOK {
			d.ch[index] = dynamicChannel{}
			d.mask.Set(int(index), false)
		}
		return true, drOK
	}
	f, freqOK := d.Freq(raw)
	if freqOK && drOK {
		d.ch[index] = dynamicChannel{freq: f, minDR: minDR, maxDR: maxDR}
		d.mask.Set(int(index), true)
	}
	return freqOK, drOK
}

func (d *dynamicPlan) DlChannel(index uint8, raw uint32) (freqOK, exists bool) {
	exists = int(index) < len(d.ch) && d.ch[index].freq != 0
	f, freqOK := d.Freq(raw)
	if freqOK && exists {
		d.ch[index].dlFreq = f
	}
	return freqOK, exists
}

// TxParamSetup sets the max EIRP. The dwell time does not apply to these regions.
func (d *dynamicPlan) TxParamSetup(param uint8) bool {
	if !d.p.txParamSetup {
		return false
	}
	d.maxEIRP = maxEIRPs[param&0x0f]
	return true
}

func (d *dynamicPlan) Band(freq uint32) (int, uint16) {
	for i, b := range d.p.bands {
		if freq >= b.min && freq < b.max {
			return i, b.divisor
		}
	}
	return 0, 0
}
