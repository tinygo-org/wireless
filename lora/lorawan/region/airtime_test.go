package region

import (
	"testing"
	"time"

	"tinygo.org/x/drivers/lora"
)

// The 13 byte times match the airtime calculator of The Things Network, and
// all match a Python version of the formula.
func TestTimeOnAir(t *testing.T) {
	for _, tt := range []struct {
		dr   DataRate
		n    int
		want time.Duration
	}{
		{DataRate{lora.SpreadingFactor7, lora.Bandwidth_125_0, lora.CodingRate4_5}, 13, 46336 * time.Microsecond},
		{DataRate{lora.SpreadingFactor12, lora.Bandwidth_125_0, lora.CodingRate4_5}, 13, 1155072 * time.Microsecond},
		{DataRate{lora.SpreadingFactor9, lora.Bandwidth_125_0, lora.CodingRate4_5}, 64, 390144 * time.Microsecond},
		{DataRate{lora.SpreadingFactor8, lora.Bandwidth_500_0, lora.CodingRate4_5}, 13, 20608 * time.Microsecond},
	} {
		if got := tt.dr.TimeOnAir(tt.n); got != tt.want {
			t.Errorf("TimeOnAir(%+v, %d) = %v, want %v", tt.dr, tt.n, got, tt.want)
		}
	}

	// WW2G4 with long interleaving 4/8 is at most 10% over sx128x.c in Semtech
	// LoRa Basics Modem.
	for _, tt := range []struct {
		sf   uint8
		n    int
		want time.Duration
	}{
		{lora.SpreadingFactor5, 59, 8596 * time.Microsecond},
		{lora.SpreadingFactor9, 228, 269863 * time.Microsecond},
		{lora.SpreadingFactor11, 228, 1074412 * time.Microsecond},
		{lora.SpreadingFactor12, 59, 581002 * time.Microsecond},
	} {
		got := DataRate{tt.sf, lora.Bandwidth_812_5, codingRateLI4_8}.TimeOnAir(tt.n)
		if got < tt.want || got > tt.want*11/10 {
			t.Errorf("TimeOnAir(SF%d, %d) = %v, want %v", tt.sf, tt.n, got, tt.want)
		}
	}
	if got := (DataRate{}).TimeOnAir(10); got != 0 {
		t.Errorf("TimeOnAir() of no data rate = %v", got)
	}
}
