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

// addSticky queues a sticky answer, and replaces an earlier one with the same CID.
func (q *macQueue) addSticky(cmd ...byte) {
	for i := 0; i < q.stickyLen; {
		n := macAnsLen(q.sticky[i])
		if q.sticky[i] == cmd[0] {
			copy(q.sticky[i:], q.sticky[i+n:q.stickyLen])
			q.stickyLen -= n
			continue
		}
		i += n
	}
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
		d.macCommand(b[0], b[1:1+n])
		b = b[1+n:]
	}
}

func (d *Device) macCommand(cid byte, p []byte) {
	switch cid {
	case cidLinkCheck:
		d.linkCheck = LinkCheck{Margin: p[0], Gateways: p[1]}
		d.linkCheckOK = true
	case cidDeviceTime:
		d.gpsTime = time.Duration(binary.LittleEndian.Uint32(p))*time.Second + time.Duration(p[4])*time.Second/256
		d.gpsTimeAt = d.txEnd
		d.gpsTimeOK = true
	}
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
