package lorawan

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

// macQueue holds MAC commands for the next uplink. Sticky answers are sent in
// every uplink until a downlink arrives, as TS001-1.0.4 says for
// RXParamSetupAns, RXTimingSetupAns and DlChannelAns.
type macQueue struct {
	ans       [maxFOpts]byte
	ansLen    int
	sticky    [maxFOpts]byte
	stickyLen int
	fopts     [maxFOpts]byte
}

// add queues a command. It is dropped when FOpts is full.
func (q *macQueue) add(cmd ...byte) {
	if q.stickyLen+q.ansLen+len(cmd) <= maxFOpts {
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
	if q.stickyLen+q.ansLen+len(cmd) <= maxFOpts {
		q.stickyLen += copy(q.sticky[q.stickyLen:], cmd)
	}
}

// pending returns the FOpts for the next uplink.
func (q *macQueue) pending() []byte {
	n := copy(q.fopts[:], q.sticky[:q.stickyLen])
	n += copy(q.fopts[n:], q.ans[:q.ansLen])
	return q.fopts[:n]
}

// sent drops the answers that went out in an uplink.
func (q *macQueue) sent() { q.ansLen = 0 }

// downlink drops sticky answers once a downlink arrives.
func (q *macQueue) downlink() { q.stickyLen = 0 }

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
	}
}
