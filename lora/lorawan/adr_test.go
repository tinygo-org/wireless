package lorawan

import (
	"bytes"
	"testing"

	"tinygo.org/x/wireless/lora/lorawan/region"
)

func TestADRBit(t *testing.T) {
	d, r := newABPDevice(t, &region.EU868Plan{})
	send(d, 1, nil)
	if f := lastUplink(t, r); f.fctrl&fctrlADR != 0 || d.Session.ADRAckCnt != 0 {
		t.Errorf("ADR off: fctrl %x, count %d", f.fctrl, d.Session.ADRAckCnt)
	}
	d.ADR = true
	send(d, 1, nil)
	if f := lastUplink(t, r); f.fctrl&fctrlADR == 0 || d.Session.ADRAckCnt != 1 {
		t.Errorf("ADR on: fctrl %x, count %d", f.fctrl, d.Session.ADRAckCnt)
	}
	r.push(testDownlink(t, dataFrame{}))
	send(d, 1, nil)
	if d.Session.ADRAckCnt != 0 {
		t.Errorf("count after downlink = %d", d.Session.ADRAckCnt)
	}
}

func TestADRBackoff(t *testing.T) {
	plan := &region.EU868Plan{}
	d, r := newABPDevice(t, plan)
	d.ADR = true
	d.Session.DataRate = 1
	d.Session.TxPower = 3
	d.Session.NbTrans = 3
	m := region.ChannelMask{0x01}
	plan.SetMask(&m)

	for i := range adrAckLimit {
		send(d, 1, nil)
		if f := lastUplink(t, r); f.fctrl&fctrlADRACKReq != 0 {
			t.Fatalf("ADRACKReq on uplink %d", i)
		}
	}
	send(d, 1, nil)
	if f := lastUplink(t, r); f.fctrl&fctrlADRACKReq == 0 {
		t.Error("no ADRACKReq after ADR_ACK_LIMIT")
	}
	step := func(n int) {
		for range n {
			send(d, 1, nil)
		}
	}
	step(adrAckDelay)
	if d.Session.TxPower != 0 || d.Session.DataRate != 1 {
		t.Errorf("first backoff: %+v", d.Session)
	}
	step(adrAckDelay)
	if d.Session.DataRate != 0 {
		t.Errorf("second backoff: DataRate %d", d.Session.DataRate)
	}
	step(adrAckDelay)
	if plan.Mask()[0] != 0x07 || d.Session.NbTrans != 1 {
		t.Errorf("third backoff: mask %x, NbTrans %d", plan.Mask(), d.Session.NbTrans)
	}
	if f := lastUplink(t, r); f.fctrl&fctrlADRACKReq == 0 {
		t.Error("no ADRACKReq while backing off")
	}
}

// A lower data rate that no enabled channel allows is skipped for the default
// channels, as smtc_real_decrement_dr in Semtech LoRa Basics Modem.
func TestADRBackoffChannels(t *testing.T) {
	plan := &region.US915Plan{SubBand: 2}
	d, _ := newABPDevice(t, plan)
	d.ADR = true
	d.Session.DataRate = 4
	m := region.ChannelMask{0, 0, 0, 0, 0x02}
	plan.SetMask(&m)
	d.adrBackoff()
	if d.Session.DataRate != 4 || plan.Mask() != (region.ChannelMask{0xff00, 0, 0, 0, 0x02}) {
		t.Errorf("backoff: DataRate %d, mask %x", d.Session.DataRate, plan.Mask())
	}
	d.adrBackoff()
	if d.Session.DataRate != 3 {
		t.Errorf("second backoff: DataRate %d", d.Session.DataRate)
	}
}

func TestLinkADRWithoutADR(t *testing.T) {
	d, _ := newABPDevice(t, &region.EU868Plan{})
	d.handleMAC(linkADRReq(5, 2, 0x0003, 0, 2))
	if got := d.mac.pending(); !bytes.Equal(got, []byte{cidLinkADR, 0x01}) {
		t.Errorf("answer = %x", got)
	}
	if s := d.Session; s.DataRate != 3 || s.TxPower != 0 {
		t.Errorf("session = %+v", s)
	}
	d.mac.sent()
	d.handleMAC(linkADRReq(15, 15, 0x0003, 0, 2))
	if got := d.mac.pending(); !bytes.Equal(got, []byte{cidLinkADR, 0x07}) {
		t.Errorf("answer = %x", got)
	}
	if s := d.Session; s.DataRate != 3 || s.NbTrans != 2 || d.Plan.Mask()[0] != 3 {
		t.Errorf("session = %+v, mask %x", s, d.Plan.Mask())
	}
}
