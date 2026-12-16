package meshcore

import (
	"testing"

	"tinygo.org/x/drivers/lora"
)

func TestPresetByName(t *testing.T) {
	if p := PresetByName("EU/UK (Narrow)"); p != &EUNarrow {
		t.Errorf("got %v", p)
	}
	if PresetByName("Mars") != nil {
		t.Error("found an unknown preset")
	}
}

func TestPreset(t *testing.T) {
	for _, tc := range []struct {
		p        *Preset
		preamble uint16
		ldr      uint8
		hash     uint8
	}{
		{&USA, 32, lora.LowDataRateOptimizeOff, 1},
		{&Canada, 32, lora.LowDataRateOptimizeOff, 3},
		{&Australia, 16, lora.LowDataRateOptimizeOff, 2},
		{&Preset{BandwidthHz: 62500, SpreadingFactor: 11}, 16, lora.LowDataRateOptimizeOn, 1},
		{&Preset{BandwidthHz: 125000, SpreadingFactor: 7, PathHashSize: 4}, 32, lora.LowDataRateOptimizeOff, 1},
	} {
		if got := tc.p.Preamble(); got != tc.preamble {
			t.Errorf("%s preamble %d, want %d", tc.p.Name, got, tc.preamble)
		}
		if got := tc.p.lowDataRate(); got != tc.ldr {
			t.Errorf("%s low data rate %d, want %d", tc.p.Name, got, tc.ldr)
		}
		if got := tc.p.pathHashSize(); got != tc.hash {
			t.Errorf("%s path hash size %d, want %d", tc.p.Name, got, tc.hash)
		}
	}
}
