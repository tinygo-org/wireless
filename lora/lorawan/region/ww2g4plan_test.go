package region

import (
	"testing"

	"tinygo.org/x/drivers/lora"
)

var _ Plan = (*WW2G4Plan)(nil)

func TestWW2G4Plan(t *testing.T) {
	p := &WW2G4Plan{}
	p.Reset()
	if dr, ok := p.DataRate(7); !ok || dr.SpreadingFactor != lora.SpreadingFactor5 || dr.Bandwidth != lora.Bandwidth_812_5 {
		t.Errorf("DataRate(7) = %+v", dr)
	}
	if dr, _ := p.DataRate(0); dr.CodingRate != 0x07 {
		t.Errorf("DataRate(0) coding rate = %d, want LI 4/8", dr.CodingRate)
	}
	if p.MaxPayload(0) != 59 || p.MaxPayload(2) != 228 {
		t.Error("MaxPayload() wrong")
	}
	seen := map[uint32]bool{}
	for range 200 {
		f, _ := p.UplinkChannel(3)
		seen[f] = true
	}
	if len(seen) != 3 || !seen[2403000000] || !seen[2425000000] || !seen[2479000000] {
		t.Errorf("channels = %v", seen)
	}
	if f, dr := p.RX2(); f != 2423000000 || dr != 0 {
		t.Errorf("RX2() = %d, %d", f, dr)
	}
	// Frequencies are in steps of 200 Hz.
	if f, ok := p.Freq(12000000); !ok || f != 2400000000 {
		t.Errorf("Freq() = %d, %v", f, ok)
	}
	if f, _ := p.TxPower(0); f != 10 {
		t.Errorf("TxPower(0) = %d", f)
	}
	if !p.TxParamSetup(0x02) {
		t.Fatal("TxParamSetup() not ok")
	}
	if f, _ := p.TxPower(0); f != 12 {
		t.Errorf("TxPower(0) = %d, want 12", f)
	}
	eu := &EU868Plan{}
	eu.Reset()
	if eu.TxParamSetup(0x02) {
		t.Error("EU868 TxParamSetup() ok")
	}
}
