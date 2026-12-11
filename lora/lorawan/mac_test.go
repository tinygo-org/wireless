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
	q.addSticky(cidRXParamSetup, 0x07)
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
	if _, err := d.Send(0, nil); err != nil {
		t.Fatal(err)
	}
	f := lastUplink(t, r)
	if f.hasPort || !bytes.Equal(f.fopts, []byte{cidLinkCheck}) {
		t.Errorf("uplink = %+v", f)
	}
	d.Send(1, []byte{1})
	if f := lastUplink(t, r); len(f.fopts) != 0 {
		t.Errorf("answers sent twice: %x", f.fopts)
	}
}

func TestMACStickyUntilDownlink(t *testing.T) {
	d, r := newABPDevice(t, &region.EU868Plan{})
	d.mac.addSticky(cidRXTimingSetup)
	d.Send(1, nil)
	d.Send(1, nil)
	if f := lastUplink(t, r); !bytes.Equal(f.fopts, []byte{cidRXTimingSetup}) {
		t.Errorf("fopts = %x", f.fopts)
	}
	r.push(testDownlink(t, dataFrame{}))
	d.Send(1, nil)
	d.Send(1, nil)
	if f := lastUplink(t, r); len(f.fopts) != 0 {
		t.Errorf("fopts after downlink = %x", f.fopts)
	}
}

func TestMACPayloadSize(t *testing.T) {
	d, r := newABPDevice(t, &region.EU868Plan{})
	d.Session.DataRate = 0
	d.mac.add(cidLinkCheck)
	if _, err := d.Send(1, make([]byte, 52)); err != ErrFrmPayloadTooLarge {
		t.Errorf("Send() = %v", err)
	}
	// The answer waits when the payload leaves no room.
	if _, err := d.Send(1, make([]byte, 51)); err != nil || len(lastUplink(t, r).fopts) != 0 {
		t.Errorf("Send() = %v", err)
	}
	if _, err := d.Send(1, make([]byte, 50)); err != nil || len(lastUplink(t, r).fopts) != 1 {
		t.Errorf("Send() = %v", err)
	}

	// US915 DR0 allows 19 bytes, so five DevStatusAns take two uplinks.
	us, ur := newABPDevice(t, &region.US915Plan{})
	us.Session.DataRate = 0
	for range 5 {
		us.mac.add(cidDevStatus, 255, 0)
	}
	for _, want := range []int{12, 3} {
		if _, err := us.Send(0, nil); err != nil || len(lastUplink(t, ur).fopts) != want {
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
	d.Send(1, nil)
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
	d.Send(1, nil)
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
