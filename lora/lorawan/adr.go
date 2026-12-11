package lorawan

// ADR backoff, TS001-1.0.4 section 4.3.1.1 with the values of RP002-1.0.4.
const (
	adrAckLimit = 64
	adrAckDelay = 32
)

// adrUplink sets ADRACKReq after ADR_ACK_LIMIT uplinks without a downlink and
// backs off every ADR_ACK_DELAY uplinks after that. Send counts the uplinks.
func (d *Device) adrUplink(f *dataFrame) {
	if !d.ADR {
		return
	}
	s := &d.Session
	if s.ADRAckCnt >= adrAckLimit+adrAckDelay {
		d.adrBackoff()
		s.ADRAckCnt = adrAckLimit
	}
	if s.ADRAckCnt >= adrAckLimit {
		f.fctrl |= fctrlADRACKReq
	}
}

// adrBackoff sets the max TX power, then lowers the data rate while a channel
// allows it, then resets NbTrans and the channels, as smtc_real_decrement_dr in LBM.
func (d *Device) adrBackoff() {
	s := &d.Session
	switch {
	case s.TxPower != 0:
		s.TxPower = 0
	case s.DataRate > d.Plan.MinDataRate() && d.maskAllows(s.DataRate-1):
		s.DataRate--
	default:
		s.NbTrans = 1
		d.Plan.DefaultChannels()
	}
}

// maskAllows reports if an enabled channel allows dr.
func (d *Device) maskAllows(dr uint8) bool {
	d.chMask = d.Plan.Mask()
	_, ok := d.Plan.CheckMask(&d.chMask, dr)
	return ok
}
