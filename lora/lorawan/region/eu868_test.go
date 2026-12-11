package region

import (
	"testing"

	"tinygo.org/x/drivers/lora"
)

func TestEU868CodingRate(t *testing.T) {
	s := EU868()
	for _, ch := range []Channel{s.JoinRequestChannel(), s.JoinAcceptChannel(), s.UplinkChannel()} {
		if ch.CodingRate() != lora.CodingRate4_5 {
			t.Errorf("CodingRate() = %d, want CodingRate4_5", ch.CodingRate())
		}
	}
}
