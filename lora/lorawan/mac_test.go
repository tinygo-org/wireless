package lorawan

import (
	"bytes"
	"encoding/binary"
	"testing"
	"time"

	"tinygo.org/x/wireless/lora/lorawan/region"
)

func TestMACQueue(t *testing.T) {
	var q macQueue
	q.add(cidLinkCheck)
	q.addSticky(cidRXTimingSetup)
	q.addSticky(cidRXParamSetup, 0x06)
	if got := q.pending(); !bytes.Equal(got, []byte{cidRXTimingSetup, cidRXParamSetup, 0x06, cidLinkCheck}) {
		t.Errorf("pending() = %x", got)
	}
	q.sent()
	if got := q.pending(); !bytes.Equal(got, []byte{cidRXTimingSetup, cidRXParamSetup, 0x06}) {
		t.Errorf("pending() after sent = %x", got)
	}
	q.downlink()
	if got := q.pending(); len(got) != 0 {
		t.Errorf("pending() after downlink = %x", got)
	}
	for range 10 {
		q.add(cidLinkADR, 0x07)
	}
	if got := q.pending(); len(got) != 14 {
		t.Errorf("full FOpts = %d bytes, want 14", len(got))
	}
	q.sent()
	if got := q.pending(); len(got) != 6 {
		t.Errorf("rest = %d bytes, want 6", len(got))
	}
	q.sent()

	// Whole commands go out in the room left by the payload.
	for range 6 {
		q.add(cidDevStatus, 255, 0)
	}
	if got := q.pendingIn(8); len(got) != 6 {
		t.Errorf("pendingIn(8) = %d bytes, want 6", len(got))
	}
	q.sent()
	if q.ansLen != 12 {
		t.Errorf("queue = %d bytes after sent, want 12", q.ansLen)
	}
}

func TestMACOnlyUplink(t *testing.T) {
	d, r := newABPDevice(t, &region.EU868Plan{})
	d.mac.add(cidLinkCheck)
	if _, err := send(d, 0, nil); err != nil {
		t.Fatal(err)
	}
	f := lastUplink(t, r)
	if f.hasPort || !bytes.Equal(f.fopts, []byte{cidLinkCheck}) {
		t.Errorf("uplink = %+v", f)
	}
	send(d, 1, []byte{1})
	if f := lastUplink(t, r); len(f.fopts) != 0 {
		t.Errorf("answers sent twice: %x", f.fopts)
	}
}

func TestMACStickyUntilDownlink(t *testing.T) {
	d, r := newABPDevice(t, &region.EU868Plan{})
	d.mac.addSticky(cidRXTimingSetup)
	send(d, 1, nil)
	send(d, 1, nil)
	if f := lastUplink(t, r); !bytes.Equal(f.fopts, []byte{cidRXTimingSetup}) {
		t.Errorf("fopts = %x", f.fopts)
	}
	r.push(testDownlink(t, dataFrame{}))
	send(d, 1, nil)
	send(d, 1, nil)
	if f := lastUplink(t, r); len(f.fopts) != 0 {
		t.Errorf("fopts after downlink = %x", f.fopts)
	}
}

func TestMACPayloadSize(t *testing.T) {
	d, r := newABPDevice(t, &region.EU868Plan{})
	d.Session.DataRate = 0
	d.mac.add(cidLinkCheck)
	if _, err := send(d, 1, make([]byte, 52)); err != ErrFrmPayloadTooLarge {
		t.Errorf("Send() = %v", err)
	}
	// The answer waits when the payload leaves no room.
	if _, err := send(d, 1, make([]byte, 51)); err != nil || len(lastUplink(t, r).fopts) != 0 {
		t.Errorf("Send() = %v", err)
	}
	if _, err := send(d, 1, make([]byte, 50)); err != nil || len(lastUplink(t, r).fopts) != 1 {
		t.Errorf("Send() = %v", err)
	}

	// US915 DR0 allows 19 bytes, so five DevStatusAns take two uplinks.
	us, ur := newABPDevice(t, &region.US915Plan{})
	us.Session.DataRate = 0
	for range 5 {
		us.mac.add(cidDevStatus, 255, 0)
	}
	for _, want := range []int{12, 3} {
		if _, err := send(us, 0, nil); err != nil || len(lastUplink(t, ur).fopts) != want {
			t.Errorf("Send() = %v, fopts %d, want %d", err, len(lastUplink(t, ur).fopts), want)
		}
	}
}

func TestMACNewSession(t *testing.T) {
	d, _ := newABPDevice(t, &region.EU868Plan{})
	d.mac.addSticky(cidRXTimingSetup)
	d.mac.add(cidDevStatus, 255, 0)
	d.linkCheckOK, d.gpsTimeOK = true, true
	if err := d.ActivateABP(testDevAddr, testNwkSKey, testAppSKey); err != nil {
		t.Fatal(err)
	}
	if got := d.mac.pending(); len(got) != 0 {
		t.Errorf("pending() = %x", got)
	}
	if _, ok := d.LinkCheck(); ok {
		t.Error("LinkCheck() of the old session")
	}
	if _, ok := d.NetworkTime(); ok {
		t.Error("NetworkTime() of the old session")
	}
}

func TestHandleMACUnknown(t *testing.T) {
	d, _ := newABPDevice(t, &region.EU868Plan{})
	// An unknown CID or a short command stops parsing without a panic.
	d.handleMAC([]byte{0x80, cidDevStatus})
	d.handleMAC([]byte{cidLinkADR, 1, 2})
	d.handleMAC(nil)
}

func TestLinkCheck(t *testing.T) {
	d, r := newABPDevice(t, &region.EU868Plan{})
	if _, ok := d.LinkCheck(); ok {
		t.Error("LinkCheck() ok before a request")
	}
	d.RequestLinkCheck()
	r.push(testDownlink(t, dataFrame{fopts: []byte{cidLinkCheck, 12, 3}}))
	send(d, 1, nil)
	if f := lastUplink(t, r); !bytes.Equal(f.fopts, []byte{cidLinkCheck}) {
		t.Errorf("fopts = %x", f.fopts)
	}
	if lc, ok := d.LinkCheck(); !ok || lc.Margin != 12 || lc.Gateways != 3 {
		t.Errorf("LinkCheck() = %+v, %v", lc, ok)
	}
}

func TestDeviceTime(t *testing.T) {
	d, r := newABPDevice(t, &region.EU868Plan{})
	d.RequestDeviceTime()
	// GPS 1400000000.5 s is 2024-05-17 16:53:02.5 UTC.
	ans := []byte{cidDeviceTime, 0, 0, 0, 0, 128}
	binary.LittleEndian.PutUint32(ans[1:], 1400000000)
	r.push(nil)
	r.push(testDownlink(t, dataFrame{hasPort: true, port: 0, payload: ans}))
	send(d, 1, nil)
	if f := lastUplink(t, r); !bytes.Equal(f.fopts, []byte{cidDeviceTime}) {
		t.Errorf("fopts = %x", f.fopts)
	}
	now, ok := d.NetworkTime()
	if !ok {
		t.Fatal("NetworkTime() not ok")
	}
	end := r.txOps()[0].at.Add(100 * time.Millisecond)
	want := time.Date(2024, 5, 17, 16, 53, 2, 500000000, time.UTC).Add(r.now.Sub(end))
	if !now.Equal(want) {
		t.Errorf("NetworkTime() = %v, want %v", now, want)
	}
}

func linkADRReq(dr, power uint8, mask uint16, cntl, nb uint8) []byte {
	return []byte{cidLinkADR, dr<<4 | power, byte(mask), byte(mask >> 8), cntl<<4 | nb}
}

func TestLinkADR(t *testing.T) {
	d, r := newABPDevice(t, &region.EU868Plan{})
	d.ADR = true
	d.handleMAC(linkADRReq(5, 2, 0x0003, 0, 2))
	s := d.Session
	if s.DataRate != 5 || s.TxPower != 2 || s.NbTrans != 2 || d.Plan.Mask()[0] != 3 {
		t.Errorf("session = %+v, mask %x", s, d.Plan.Mask())
	}
	if got := d.mac.pending(); !bytes.Equal(got, []byte{cidLinkADR, 0x07}) {
		t.Errorf("answer = %x", got)
	}
	d.mac.sent()

	// Keep the data rate and TX power. NbTrans 0 is 1, TS001-1.0.4 LinkADRReq.
	d.handleMAC(linkADRReq(15, 15, 0x0007, 0, 0))
	if s := d.Session; s.DataRate != 5 || s.TxPower != 2 || s.NbTrans != 1 || d.Plan.Mask()[0] != 7 {
		t.Errorf("session = %+v", s)
	}
	d.mac.pending()
	d.mac.sent()

	// One bad field rejects all.
	d.handleMAC(linkADRReq(3, 9, 0x0001, 0, 1))
	if got := d.mac.pending(); !bytes.Equal(got, []byte{cidLinkADR, 0x03}) {
		t.Errorf("power NACK answer = %x", got)
	}
	if s := d.Session; s.DataRate != 5 || d.Plan.Mask()[0] != 7 {
		t.Errorf("changed after NACK: %+v", s)
	}
	d.mac.sent()
	d.handleMAC(linkADRReq(6, 0, 0x0007, 0, 1))
	if got := d.mac.pending(); !bytes.Equal(got, []byte{cidLinkADR, 0x05}) {
		t.Errorf("DR NACK answer = %x", got)
	}
	d.mac.sent()
	d.handleMAC(linkADRReq(0, 0, 0x0010, 0, 1))
	if got := d.mac.pending(); !bytes.Equal(got, []byte{cidLinkADR, 0x04}) {
		t.Errorf("mask NACK answer = %x", got)
	}
	d.mac.sent()

	// The answer goes out in the next uplink.
	r.push(testDownlink(t, dataFrame{fopts: linkADRReq(4, 1, 0x0001, 0, 1)}))
	send(d, 1, nil)
	send(d, 1, nil)
	tx := r.txOps()
	if f := lastUplink(t, r); !bytes.Equal(f.fopts, []byte{cidLinkADR, 0x07}) || tx[len(tx)-1].sf != 8 {
		t.Errorf("fopts = %x, sf %d", f.fopts, tx[len(tx)-1].sf)
	}
}

func TestLinkADRBlock(t *testing.T) {
	d, _ := newABPDevice(t, &region.US915Plan{})
	d.ADR = true
	var b []byte
	b = append(b, linkADRReq(0, 0, 0, 7, 0)...)
	b = append(b, linkADRReq(0, 0, 0xff00, 0, 0)...)
	b = append(b, linkADRReq(3, 1, 0x0002, 4, 1)...)
	b = append(b, cidDevStatus)
	d.handleMAC(b)
	if m := d.Plan.Mask(); m != (region.ChannelMask{0xff00, 0, 0, 0, 0x02}) {
		t.Errorf("mask = %x", m)
	}
	if s := d.Session; s.DataRate != 3 || s.TxPower != 1 || s.NbTrans != 1 {
		t.Errorf("session = %+v", s)
	}
	if got := d.mac.pending(); !bytes.Equal(got[:6], []byte{cidLinkADR, 7, cidLinkADR, 7, cidLinkADR, 7}) {
		t.Errorf("answers = %x", got)
	}
}

func TestDutyCycleAndDevStatus(t *testing.T) {
	d, _ := newABPDevice(t, &region.EU868Plan{})
	d.handleMAC([]byte{cidDutyCycle, 0x07, cidDevStatus})
	if d.Session.MaxDutyCycle != 7 {
		t.Errorf("MaxDutyCycle = %d", d.Session.MaxDutyCycle)
	}
	if got := d.mac.pending(); !bytes.Equal(got, []byte{cidDutyCycle, cidDevStatus, 255, 0}) {
		t.Errorf("answers = %x", got)
	}
	d.mac.sent()
	d.Battery = func() uint8 { return 100 }
	d.handleMAC([]byte{cidDevStatus})
	if got := d.mac.pending(); !bytes.Equal(got, []byte{cidDevStatus, 100, 0}) {
		t.Errorf("answer = %x", got)
	}
}

func TestRXParamSetup(t *testing.T) {
	d, r := newABPDevice(t, &region.EU868Plan{})
	// RX1DROffset 2, RX2 DR3 on 869.525 MHz.
	d.handleMAC([]byte{cidRXParamSetup, 0x23, 0xd2, 0xad, 0x84})
	s := d.Session
	if s.RX1DROffset != 2 || s.RX2DataRate != 3 || s.RX2Freq != 869525000 {
		t.Errorf("session = %+v", s)
	}
	if got := d.mac.pending(); !bytes.Equal(got, []byte{cidRXParamSetup, 0x07}) {
		t.Errorf("answer = %x", got)
	}
	d.mac.downlink()
	d.handleMAC([]byte{cidRXParamSetup, 0x61, 0x00, 0x00, 0x00})
	if got := d.mac.pending(); !bytes.Equal(got, []byte{cidRXParamSetup, 0x02}) {
		t.Errorf("NACK answer = %x", got)
	}
	if d.Session.RX2DataRate != 3 {
		t.Error("changed after NACK")
	}
	d.mac.downlink()

	r.push(nil)
	r.push(nil)
	send(d, 1, nil)
	rx := r.rxOps()
	if rx[1].freq != 869525000 || rx[1].sf != 9 {
		t.Errorf("rx2 = %+v", rx[1])
	}

	// US915 RX2 can not use the uplink data rate DR0.
	us, _ := newABPDevice(t, &region.US915Plan{})
	us.handleMAC([]byte{cidRXParamSetup, 0x00, 0x68, 0xe2, 0x8c})
	if got := us.mac.pending(); !bytes.Equal(got, []byte{cidRXParamSetup, 0x05}) {
		t.Errorf("US915 DR0 answer = %x", got)
	}
	us.mac.downlink()
	us.handleMAC([]byte{cidRXParamSetup, 0x08, 0x68, 0xe2, 0x8c})
	if got := us.mac.pending(); !bytes.Equal(got, []byte{cidRXParamSetup, 0x07}) {
		t.Errorf("US915 DR8 answer = %x", got)
	}
}

func TestRXTimingSetup(t *testing.T) {
	d, r := newABPDevice(t, &region.EU868Plan{})
	r.push(testDownlink(t, dataFrame{fopts: []byte{cidRXTimingSetup, 0x03}}))
	send(d, 1, nil)
	if d.Session.RX1Delay != 3 {
		t.Errorf("RX1Delay = %d", d.Session.RX1Delay)
	}
	r.ops = nil
	send(d, 1, nil)
	if f := lastUplink(t, r); !bytes.Equal(f.fopts, []byte{cidRXTimingSetup}) {
		t.Errorf("fopts = %x", f.fopts)
	}
	end := r.txOps()[0].at.Add(100 * time.Millisecond)
	if rx := r.rxOps(); rx[0].at != end.Add(3*time.Second-rxMargin) {
		t.Errorf("rx1 at %v, tx end %v", rx[0].at, end)
	}
}

func TestNewChannelAndDlChannel(t *testing.T) {
	plan := &region.EU868Plan{}
	d, _ := newABPDevice(t, plan)
	// Channel 3 on 867.1 MHz for DR0 to DR5.
	d.handleMAC([]byte{cidNewChannel, 3, 0x18, 0x4f, 0x84, 0x50})
	if m := plan.Mask(); m[0] != 0x0f {
		t.Errorf("mask = %x", m)
	}
	d.handleMAC([]byte{cidNewChannel, 1, 0x18, 0x4f, 0x84, 0x50})
	// Downlink of channel 3 on 869.525 MHz.
	d.handleMAC([]byte{cidDlChannel, 3, 0xd2, 0xad, 0x84})
	d.handleMAC([]byte{cidDlChannel, 9, 0xd2, 0xad, 0x84})
	if got := d.mac.pending(); !bytes.Equal(got, []byte{cidDlChannel, 0x03, cidDlChannel, 0x01, cidNewChannel, 0x03, cidNewChannel, 0x00}) {
		t.Errorf("answers = %x", got)
	}
	if f, _ := plan.RX1(867100000, 0, 0); f != 869525000 {
		t.Errorf("RX1() = %d", f)
	}

	us, _ := newABPDevice(t, &region.US915Plan{})
	us.handleMAC([]byte{cidNewChannel, 3, 0x18, 0x4f, 0x84, 0x50})
	if got := us.mac.pending(); !bytes.Equal(got, []byte{cidNewChannel, 0x00}) {
		t.Errorf("US915 answer = %x", got)
	}
}

func TestTxParamSetup(t *testing.T) {
	d, _ := newABPDevice(t, &region.AU915Plan{})
	d.handleMAC([]byte{cidTxParamSetup, 0x05})
	d.Session.DataRate = 0
	if got := d.mac.pending(); !bytes.Equal(got, []byte{cidTxParamSetup}) {
		t.Errorf("answer = %x", got)
	}
	// The dwell time raises the data rate to DR2.
	d.handleMAC([]byte{cidTxParamSetup, 0x15})
	if d.Session.DataRate != 2 {
		t.Errorf("DataRate = %d, want 2", d.Session.DataRate)
	}

	eu, _ := newABPDevice(t, &region.EU868Plan{})
	eu.handleMAC([]byte{cidTxParamSetup, 0x05})
	if got := eu.mac.pending(); len(got) != 0 {
		t.Errorf("EU868 answer = %x", got)
	}
}

func TestMACAllocs(t *testing.T) {
	d, _ := newABPDevice(t, &region.EU868Plan{})
	cmds := append(linkADRReq(3, 1, 0x0007, 0, 1),
		cidDutyCycle, 0, cidDevStatus, cidRXTimingSetup, 1,
		cidRXParamSetup, 0x00, 0xd2, 0xad, 0x84,
		cidNewChannel, 3, 0x18, 0x4f, 0x84, 0x50,
		cidLinkCheck, 1, 1)
	n := testing.AllocsPerRun(10, func() {
		d.mac.sent()
		d.mac.downlink()
		d.handleMAC(cmds)
	})
	if n != 0 {
		t.Errorf("allocs = %v, want 0", n)
	}
}
