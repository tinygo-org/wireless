package region

import (
	"testing"

	"tinygo.org/x/drivers/lora"
)

var _ Plan = (*US915Plan)(nil)

func TestUS915DataRates(t *testing.T) {
	p := &US915Plan{}
	p.Reset()
	if dr, ok := p.DataRate(4); !ok || dr.SpreadingFactor != lora.SpreadingFactor8 || dr.Bandwidth != lora.Bandwidth_500_0 {
		t.Errorf("DataRate(4) = %+v", dr)
	}
	if _, ok := p.DataRate(5); ok {
		t.Error("DataRate(5) ok")
	}
	if dr, ok := p.DataRate(8); !ok || dr.SpreadingFactor != lora.SpreadingFactor12 {
		t.Errorf("DataRate(8) = %+v", dr)
	}
	if p.DownlinkDataRate(0) || !p.DownlinkDataRate(8) || !p.DownlinkDataRate(13) || p.DownlinkDataRate(14) {
		t.Error("DownlinkDataRate() wrong")
	}
	if p.MaxPayload(0) != 19 || p.MaxPayload(4) != 250 || p.MaxPayload(8) != 0 {
		t.Error("MaxPayload() wrong")
	}
	if f, _ := p.TxPower(0); f != 30 {
		t.Errorf("TxPower(0) = %d", f)
	}
	if f, ok := p.TxPower(14); !ok || f != 2 {
		t.Errorf("TxPower(14) = %d", f)
	}
}

func TestUS915SubBand(t *testing.T) {
	p := &US915Plan{SubBand: 2}
	p.Reset()
	if m := p.Mask(); m != (ChannelMask{0xff00, 0, 0, 0, 0x02}) {
		t.Errorf("mask = %x", m)
	}
	for range 100 {
		f, ok := p.UplinkChannel(0)
		if !ok || f < 903900000 || f > 905300000 {
			t.Fatalf("UplinkChannel(0) = %d", f)
		}
	}
	if f, ok := p.UplinkChannel(4); !ok || f != 904600000 {
		t.Errorf("UplinkChannel(4) = %d", f)
	}
	if f, dr := p.JoinChannel(0); f < 903900000 || f > 905300000 || dr != 0 {
		t.Errorf("JoinChannel(0) = %d, %d", f, dr)
	}
	if f, dr := p.JoinChannel(3); f != 904600000 || dr != 4 {
		t.Errorf("JoinChannel(3) = %d, %d", f, dr)
	}
	if n := testing.AllocsPerRun(10, func() { p.UplinkChannel(0) }); n != 0 {
		t.Errorf("allocs = %v, want 0", n)
	}
}

func TestUS915JoinSweep(t *testing.T) {
	p := &US915Plan{}
	p.Reset()
	if f, _ := p.JoinChannel(2); f < 903900000 || f > 905300000 {
		t.Errorf("JoinChannel(2) = %d, want sub-band 2", f)
	}
	if f, _ := p.JoinChannel(15); f != 903000000+7*1600000 {
		t.Errorf("JoinChannel(15) = %d", f)
	}

	// SubBand 9 does not exist, so the join goes through all sub-bands.
	p = &US915Plan{SubBand: 9}
	p.Reset()
	for i := range 16 {
		if f, _ := p.JoinChannel(i); f > 903000000+7*1600000 && i%2 == 1 {
			t.Errorf("JoinChannel(%d) = %d, past channel 71", i, f)
		}
	}
}

func TestUS915RX(t *testing.T) {
	p := &US915Plan{}
	p.Reset()
	// Channel 9 maps to downlink channel 1.
	if f, dr := p.RX1(904100000, 0, 0); f != 923900000 || dr != 10 {
		t.Errorf("RX1() = %d, %d", f, dr)
	}
	// Channel 65 maps to downlink channel 1.
	if f, dr := p.RX1(904600000, 4, 3); f != 923900000 || dr != 11 {
		t.Errorf("RX1() = %d, %d", f, dr)
	}
	if f, dr := p.RX2(); f != 923300000 || dr != 8 {
		t.Errorf("RX2() = %d, %d", f, dr)
	}
}

func TestUS915CFList(t *testing.T) {
	p := &US915Plan{}
	p.Reset()
	cf := [16]byte{0x00, 0xff, 0, 0, 0, 0, 0, 0, 0x02, 0, 15: 1}
	p.ApplyCFList(&cf)
	if m := p.Mask(); m != (ChannelMask{0xff00, 0, 0, 0, 0x02}) {
		t.Errorf("mask = %x", m)
	}
}

func TestUS915ChMask(t *testing.T) {
	p := &US915Plan{}
	p.Reset()
	var m ChannelMask
	p.ApplyChMask(&m, 7, 0)
	p.ApplyChMask(&m, 0, 0xff00)
	p.ApplyChMask(&m, 4, 0x0002)
	if m != (ChannelMask{0xff00, 0, 0, 0, 0x02}) {
		t.Errorf("mask = %x", m)
	}
	if maskOK, drOK := p.CheckMask(&m, 4); !maskOK || !drOK {
		t.Errorf("CheckMask() = %v, %v", maskOK, drOK)
	}
	m = ChannelMask{}
	p.ApplyChMask(&m, 5, 0x0002)
	if m != (ChannelMask{0xff00, 0, 0, 0, 0x02}) {
		t.Errorf("ChMaskCntl 5 mask = %x", m)
	}
	p.ApplyChMask(&m, 6, 0x00ff)
	if m != (ChannelMask{0xffff, 0xffff, 0xffff, 0xffff, 0xff}) {
		t.Errorf("ChMaskCntl 6 mask = %x", m)
	}
	p.ApplyChMask(&m, 7, 0)
	if maskOK, _ := p.CheckMask(&m, 0); maskOK {
		t.Error("empty mask ok")
	}
	m = ChannelMask{0, 0, 0, 0, 1}
	if _, drOK := p.CheckMask(&m, 0); drOK {
		t.Error("DR0 ok with only 500 kHz channels")
	}
	m = ChannelMask{1}
	if _, drOK := p.CheckMask(&m, 0); drOK {
		t.Error("DR0 ok with one 125 kHz channel")
	}
	m = ChannelMask{3}
	if _, drOK := p.CheckMask(&m, 0); !drOK {
		t.Error("DR0 not ok with two 125 kHz channels")
	}
	for _, cntl := range []uint8{4, 6, 7} {
		m = ChannelMask{1, 0, 0, 0, 0}
		p.ApplyChMask(&m, cntl, 0x0102)
		if maskOK, _ := p.CheckMask(&m, 4); maskOK {
			t.Errorf("ChMaskCntl %d with channel 72 ok", cntl)
		}
	}
	if f, d := p.NewChannel(3, 9030000, 0, 3); f || d {
		t.Error("NewChannel() ok")
	}
}
