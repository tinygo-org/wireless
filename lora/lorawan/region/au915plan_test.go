package region

import (
	"testing"

	"tinygo.org/x/drivers/lora"
)

var _ Plan = (*AU915Plan)(nil)

func TestAU915(t *testing.T) {
	p := &AU915Plan{SubBand: 2}
	p.Reset()
	if dr, ok := p.DataRate(6); !ok || dr.SpreadingFactor != lora.SpreadingFactor8 || dr.Bandwidth != lora.Bandwidth_500_0 {
		t.Errorf("DataRate(6) = %+v", dr)
	}
	if _, ok := p.DataRate(7); ok {
		t.Error("DataRate(7) ok")
	}
	for range 100 {
		f, ok := p.UplinkChannel(5)
		if !ok || f < 916800000 || f > 918200000 {
			t.Fatalf("UplinkChannel(5) = %d", f)
		}
	}
	if f, dr := p.JoinChannel(0); f < 916800000 || f > 918200000 || dr != 2 {
		t.Errorf("JoinChannel(0) = %d, %d", f, dr)
	}
	if f, dr := p.JoinChannel(1); f != 917500000 || dr != 6 {
		t.Errorf("JoinChannel(1) = %d, %d", f, dr)
	}
	if f, dr := p.RX1(917500000, 6, 5); f != 923900000 || dr != 9 {
		t.Errorf("RX1() = %d, %d", f, dr)
	}
	if f, dr := p.RX2(); f != 923300000 || dr != 8 {
		t.Errorf("RX2() = %d, %d", f, dr)
	}
}

func TestAU915DwellTime(t *testing.T) {
	p := &AU915Plan{}
	p.Reset()
	if p.MaxPayload(0) != 0 || p.MaxPayload(2) != 19 || p.MinDataRate() != 2 {
		t.Error("dwell time is not on by default")
	}
	var m ChannelMask
	p.ApplyChMask(&m, 6, 0xff)
	if _, drOK := p.CheckMask(&m, 1); drOK {
		t.Error("DR1 ok with dwell time")
	}
	if !p.TxParamSetup(0x05) {
		t.Fatal("TxParamSetup() not ok")
	}
	if p.MaxPayload(0) != 59 || p.MinDataRate() != 0 {
		t.Error("dwell time still on")
	}
	if f, _ := p.TxPower(0); f != 16 {
		t.Errorf("TxPower(0) = %d, want 16", f)
	}
	p.TxParamSetup(0x1d)
	if p.MinDataRate() != 2 {
		t.Error("dwell time off")
	}
	if f, _ := p.TxPower(1); f != 28 {
		t.Errorf("TxPower(1) = %d, want 28", f)
	}
	us := &US915Plan{}
	us.Reset()
	if us.TxParamSetup(0) {
		t.Error("US915 TxParamSetup() ok")
	}
}
