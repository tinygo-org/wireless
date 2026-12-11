package lorawan

import (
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
	if plan.Mask()[0] != 0x07 {
		t.Errorf("third backoff: mask %x", plan.Mask())
	}
	if f := lastUplink(t, r); f.fctrl&fctrlADRACKReq == 0 {
		t.Error("no ADRACKReq while backing off")
	}
}
