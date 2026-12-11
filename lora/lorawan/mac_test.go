package lorawan

import (
	"bytes"
	"testing"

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
		t.Errorf("full queue = %d bytes, want 14", len(got))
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
	d, _ := newABPDevice(t, &region.EU868Plan{})
	d.Session.DataRate = 0
	d.mac.add(cidLinkCheck)
	if _, err := d.Send(1, make([]byte, 51)); err != ErrFrmPayloadTooLarge {
		t.Errorf("Send() = %v", err)
	}
	if _, err := d.Send(1, make([]byte, 50)); err != nil {
		t.Errorf("Send() = %v", err)
	}
}

func TestHandleMACUnknown(t *testing.T) {
	d, _ := newABPDevice(t, &region.EU868Plan{})
	// An unknown CID or a short command stops parsing without a panic.
	d.handleMAC([]byte{0x80, cidDevStatus})
	d.handleMAC([]byte{cidLinkADR, 1, 2})
	d.handleMAC(nil)
}
