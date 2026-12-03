package region

import (
	"testing"

	"tinygo.org/x/drivers/lora"
)

func TestWW2G4(t *testing.T) {
	s := WW2G4()
	for _, ch := range []Channel{s.JoinRequestChannel(), s.JoinAcceptChannel(), s.UplinkChannel()} {
		if ch.Frequency() != 2403000000 {
			t.Errorf("Frequency() = %d, want 2403000000", ch.Frequency())
		}
		if ch.Bandwidth() != lora.Bandwidth_812_5 {
			t.Errorf("Bandwidth() = %d, want Bandwidth_812_5", ch.Bandwidth())
		}
		if ch.SpreadingFactor() != lora.SpreadingFactor9 {
			t.Errorf("SpreadingFactor() = %d, want 9", ch.SpreadingFactor())
		}
		if ch.TxPowerDBm() != 10 {
			t.Errorf("TxPowerDBm() = %d, want 10", ch.TxPowerDBm())
		}
		if ch.Next() {
			t.Error("Next() = true, want false")
		}
	}
	s.UplinkChannel().SetFrequency(2425000000)
	if s.JoinRequestChannel().Frequency() != 2403000000 {
		t.Error("channels share state")
	}
}
