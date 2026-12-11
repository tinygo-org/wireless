package region

import (
	"time"

	"tinygo.org/x/drivers/lora"
)

var bandwidthHz = [...]uint32{
	lora.Bandwidth_7_8:     7810,
	lora.Bandwidth_10_4:    10420,
	lora.Bandwidth_15_6:    15630,
	lora.Bandwidth_20_8:    20830,
	lora.Bandwidth_31_25:   31250,
	lora.Bandwidth_41_7:    41670,
	lora.Bandwidth_62_5:    62500,
	lora.Bandwidth_125_0:   125000,
	lora.Bandwidth_203_125: 203125,
	lora.Bandwidth_250_0:   250000,
	lora.Bandwidth_406_25:  406250,
	lora.Bandwidth_500_0:   500000,
	lora.Bandwidth_812_5:   812500,
	lora.Bandwidth_1625_0:  1625000,
}

// TimeOnAir returns the time on air of an uplink of n bytes with an 8 symbol
// preamble, explicit header and CRC, from Semtech AN1200.13 section 4. Low
// data rate optimization is on for symbols of 16 ms or more.
func (dr DataRate) TimeOnAir(n int) time.Duration {
	if int(dr.Bandwidth) >= len(bandwidthHz) || dr.SpreadingFactor == 0 {
		return 0
	}
	sf := int64(dr.SpreadingFactor)
	tsym := int64(time.Second) * (1 << sf) / int64(bandwidthHz[dr.Bandwidth])
	de := int64(0)
	if tsym >= int64(16*time.Millisecond) || sf > 10 && sx128xBandwidth(dr.Bandwidth) {
		de = 1
	}
	// Codes 5 to 7 are 4/5, 4/6 and 4/8 with long interleaving, as sx128x.c in
	// Semtech LoRa Basics Modem. The formula without interleaving is a bit high.
	cr := int64(dr.CodingRate-1)&3 + 5
	if dr.CodingRate == 7 {
		cr = 8
	}
	num := 8*int64(n) - 4*sf + 28 + 16
	sym := int64(8)
	if num > 0 {
		den := 4 * (sf - 2*de)
		sym += (num + den - 1) / den * cr
	}
	// Preamble of 8 symbols plus 4.25, in quarter symbols.
	quarters := 4*8 + 17 + 4*sym
	return time.Duration(quarters * tsym / 4)
}

// sx128xBandwidth reports a 2.4 GHz bandwidth. The sx128x uses SF-2 for SF11 and
// SF12 at all of them, as sx128x.c in Semtech LoRa Basics Modem.
func sx128xBandwidth(bw uint8) bool {
	switch bw {
	case lora.Bandwidth_203_125, lora.Bandwidth_406_25, lora.Bandwidth_812_5, lora.Bandwidth_1625_0:
		return true
	}
	return false
}
