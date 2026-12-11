package lorawan

import (
	"encoding/binary"
	"time"
)

// MAC command identifiers, TS001-1.0.4 section 5.
const (
	cidLinkCheck     = 0x02
	cidLinkADR       = 0x03
	cidDutyCycle     = 0x04
	cidRXParamSetup  = 0x05
	cidDevStatus     = 0x06
	cidNewChannel    = 0x07
	cidRXTimingSetup = 0x08
	cidTxParamSetup  = 0x09
	cidDlChannel     = 0x0a
	cidDeviceTime    = 0x0d
)

// maxFOpts is the largest FOpts field.
const maxFOpts = 15

// maxMACAns holds the answers to a full FOpts of DevStatusReq.
const maxMACAns = 48

// macQueue holds MAC commands for the next uplinks. Sticky answers are sent in
// every uplink until a downlink arrives, as TS001-1.0.4 says for
// RXParamSetupAns, RXTimingSetupAns and DlChannelAns.
type macQueue struct {
	ans       [maxMACAns]byte
	ansLen    int
	sticky    [maxFOpts]byte
	stickyLen int
	fopts     [maxFOpts]byte
	foptsLen  int
}

// add queues a command. It is dropped when the queue is full.
func (q *macQueue) add(cmd ...byte) {
	if q.ansLen+len(cmd) <= len(q.ans) {
		q.ansLen += copy(q.ans[q.ansLen:], cmd)
	}
}

// addSticky queues a sticky answer.
func (q *macQueue) addSticky(cmd ...byte) {
	if q.stickyLen+len(cmd) <= len(q.sticky) {
		q.stickyLen += copy(q.sticky[q.stickyLen:], cmd)
	}
}

// pending returns the FOpts for the next uplink.
func (q *macQueue) pending() []byte { return q.pendingIn(maxFOpts) }

// pendingIn returns the FOpts for the next uplink, with the whole commands
// that fit in room bytes. The rest waits for a later uplink.
func (q *macQueue) pendingIn(room int) []byte {
	room = min(room, maxFOpts)
	n := macFit(q.sticky[:q.stickyLen], room)
	copy(q.fopts[:], q.sticky[:n])
	if n == q.stickyLen {
		n += copy(q.fopts[n:], q.ans[:macFit(q.ans[:q.ansLen], room-n)])
	}
	q.foptsLen = n
	return q.fopts[:n]
}

// sent drops the answers in the FOpts that pending last returned.
func (q *macQueue) sent() {
	n := max(q.foptsLen-q.stickyLen, 0)
	q.ansLen = copy(q.ans[:], q.ans[n:q.ansLen])
	q.foptsLen = 0
}

// downlink drops sticky answers once a downlink arrives.
func (q *macQueue) downlink() { q.stickyLen = 0 }

// macFit returns the length of the whole commands at the start of b that fit
// in room bytes.
func macFit(b []byte, room int) int {
	n := 0
	for n < len(b) && n+macAnsLen(b[n]) <= room {
		n += macAnsLen(b[n])
	}
	return n
}

// macAnsLen returns the length of an uplink command with its CID.
func macAnsLen(cid byte) int {
	switch cid {
	case cidLinkADR, cidRXParamSetup, cidNewChannel, cidDlChannel:
		return 2
	case cidDevStatus:
		return 3
	}
	return 1
}

// macReqLen returns the payload length of a downlink command, or -1 when it
// is not known.
func macReqLen(cid byte) int {
	switch cid {
	case cidLinkCheck:
		return 2
	case cidLinkADR, cidRXParamSetup, cidDlChannel:
		return 4
	case cidDutyCycle, cidRXTimingSetup, cidTxParamSetup:
		return 1
	case cidDevStatus:
		return 0
	case cidNewChannel, cidDeviceTime:
		return 5
	}
	return -1
}

// handleMAC runs the downlink MAC commands in b. It stops at an unknown
// command, since its length is not known, TS001-1.0.4 section 5.
func (d *Device) handleMAC(b []byte) {
	for len(b) > 0 {
		n := macReqLen(b[0])
		if n < 0 || 1+n > len(b) {
			return
		}
		if b[0] == cidLinkADR {
			k := 5
			for k+5 <= len(b) && b[k] == cidLinkADR {
				k += 5
			}
			d.linkADR(b[:k])
			b = b[k:]
			continue
		}
		d.macCommand(b[0], b[1:1+n])
		b = b[1+n:]
	}
}

func (d *Device) macCommand(cid byte, p []byte) {
	switch cid {
	case cidTxParamSetup:
		// Only regions with TxParamSetupReq answer it, TS001-1.0.4 TxParamSetupReq.
		if d.Plan.TxParamSetup(p[0]) {
			d.Session.DataRate = max(d.Session.DataRate, d.Plan.MinDataRate())
			d.mac.add(cidTxParamSetup)
		}
	case cidNewChannel:
		raw := uint32(p[1]) | uint32(p[2])<<8 | uint32(p[3])<<16
		freqOK, drOK := d.Plan.NewChannel(p[0], raw, p[4]&0x0f, p[4]>>4)
		d.mac.add(cidNewChannel, status2(drOK, freqOK))
	case cidDlChannel:
		raw := uint32(p[1]) | uint32(p[2])<<8 | uint32(p[3])<<16
		freqOK, exists := d.Plan.DlChannel(p[0], raw)
		d.mac.addSticky(cidDlChannel, status2(exists, freqOK))
	case cidRXParamSetup:
		d.rxParamSetup(p)
	case cidRXTimingSetup:
		d.Session.RX1Delay = p[0] & 0x0f
		d.mac.addSticky(cidRXTimingSetup)
	case cidDutyCycle:
		d.Session.MaxDutyCycle = p[0] & 0x0f
		d.mac.add(cidDutyCycle)
	case cidDevStatus:
		battery := byte(255)
		if d.Battery != nil {
			battery = d.Battery()
		}
		// The radio API has no SNR, so the margin is 0.
		d.mac.add(cidDevStatus, battery, 0)
	case cidLinkCheck:
		d.linkCheck = LinkCheck{Margin: p[0], Gateways: p[1]}
		d.linkCheckOK = true
	case cidDeviceTime:
		d.gpsTime = time.Duration(binary.LittleEndian.Uint32(p))*time.Second + time.Duration(p[4])*time.Second/256
		d.gpsTimeAt = d.txEnd
		d.gpsTimeOK = true
	}
}

// linkADR runs a block of LinkADRReq commands. The channel masks add up and
// the last command gives the data rate, TX power and NbTrans. Nothing changes
// unless all of it is accepted, TS001-1.0.4 LinkADRReq.
func (d *Device) linkADR(block []byte) {
	// A local mask passed to Plan escapes, so it is a field.
	m := &d.chMask
	*m = d.Plan.Mask()
	maskOK := true
	for i := 0; i < len(block); i += 5 {
		mask := binary.LittleEndian.Uint16(block[i+2:])
		cntl := block[i+4] >> 4 & 0x07
		if !d.Plan.ApplyChMask(m, cntl, mask) {
			maskOK = false
		}
	}
	last := block[len(block)-5:]
	dr, power, nb := last[1]>>4, last[1]&0x0f, last[4]&0x0f
	if dr == 0x0f {
		dr = d.Session.DataRate
	}
	mOK, drOK := d.Plan.CheckMask(m, dr)
	maskOK = maskOK && mOK
	powerOK := power == 0x0f
	if !powerOK {
		_, powerOK = d.Plan.TxPower(power)
	}
	// Without ADR only 0xF is accepted for the data rate and TX power, as
	// lr1_stack_mac_layer.c in Semtech LoRa Basics Modem.
	if !d.ADR {
		drOK = drOK && last[1]>>4 == 0x0f
		powerOK = powerOK && power == 0x0f
	}
	var status byte
	if powerOK {
		status |= 0x04
	}
	if drOK {
		status |= 0x02
	}
	if maskOK {
		status |= 0x01
	}
	if status == 0x07 {
		d.Plan.SetMask(m)
		d.Session.DataRate = dr
		if power != 0x0f {
			d.Session.TxPower = power
		}
		d.Session.NbTrans = max(nb, 1)
	}
	for i := 0; i < len(block); i += 5 {
		d.mac.add(cidLinkADR, status)
	}
}

// rxParamSetup changes RX1DROffset and RX2 if all of them are valid,
// TS001-1.0.4 RXParamSetupReq.
func (d *Device) rxParamSetup(p []byte) {
	offset, dr := p[0]>>4&0x07, p[0]&0x0f
	freq, freqOK := d.Plan.Freq(uint32(p[1]) | uint32(p[2])<<8 | uint32(p[3])<<16)
	drOK := d.Plan.DownlinkDataRate(dr)
	var status byte
	if offset <= d.Plan.MaxRX1DROffset() {
		status |= 0x04
	}
	if drOK {
		status |= 0x02
	}
	if freqOK {
		status |= 0x01
	}
	if status == 0x07 {
		d.Session.RX1DROffset = offset
		d.Session.RX2DataRate = dr
		d.Session.RX2Freq = freq
	}
	d.mac.addSticky(cidRXParamSetup, status)
}

func status2(bit1, bit0 bool) byte {
	var s byte
	if bit1 {
		s |= 0x02
	}
	if bit0 {
		s |= 0x01
	}
	return s
}

// LinkCheck is the answer to a link check.
type LinkCheck struct {
	Margin   uint8 // dB above the demodulation floor of the last uplink
	Gateways uint8 // gateways that received the last uplink
}

// RequestLinkCheck asks the network for a link check in the next uplink.
func (d *Device) RequestLinkCheck() {
	d.linkCheckOK = false
	d.mac.add(cidLinkCheck)
}

// LinkCheck returns the last link check answer.
func (d *Device) LinkCheck() (LinkCheck, bool) {
	return d.linkCheck, d.linkCheckOK
}

// RequestDeviceTime asks the network for the time in the next uplink.
func (d *Device) RequestDeviceTime() {
	d.gpsTimeOK = false
	d.mac.add(cidDeviceTime)
}

var gpsEpoch = time.Date(1980, 1, 6, 0, 0, 0, 0, time.UTC)

// gpsLeapSeconds is GPS time minus UTC since 2017, IERS Bulletin C.
const gpsLeapSeconds = 18 * time.Second

// NetworkTime returns the UTC time now from the last DeviceTimeAns, which
// gives the GPS time at the end of the uplink, TS001-1.0.4 DeviceTimeAns.
func (d *Device) NetworkTime() (time.Time, bool) {
	if !d.gpsTimeOK {
		return time.Time{}, false
	}
	return gpsEpoch.Add(d.gpsTime - gpsLeapSeconds + d.now().Sub(d.gpsTimeAt)), true
}
