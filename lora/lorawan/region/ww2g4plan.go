package region

import "tinygo.org/x/drivers/lora"

// codingRateLI4_8 is sx128x.LORA_CR_LI_4_8, the coding rate of region_ww_2g4.c in
// Semtech LoRa Basics Modem.
const codingRateLI4_8 = 0x07

// Values from RP002-1.0.4 LoRa 2400 and region_ww_2g4_defs.h in Semtech LoRa
// Basics Modem.
var ww2g4 = dynamicParams{
	dataRates: []DataRate{
		{lora.SpreadingFactor12, lora.Bandwidth_812_5, codingRateLI4_8},
		{lora.SpreadingFactor11, lora.Bandwidth_812_5, codingRateLI4_8},
		{lora.SpreadingFactor10, lora.Bandwidth_812_5, codingRateLI4_8},
		{lora.SpreadingFactor9, lora.Bandwidth_812_5, codingRateLI4_8},
		{lora.SpreadingFactor8, lora.Bandwidth_812_5, codingRateLI4_8},
		{lora.SpreadingFactor7, lora.Bandwidth_812_5, codingRateLI4_8},
		{lora.SpreadingFactor6, lora.Bandwidth_812_5, codingRateLI4_8},
		{lora.SpreadingFactor5, lora.Bandwidth_812_5, codingRateLI4_8},
	},
	maxPayload:    []uint8{59, 123, 228, 228, 228, 228, 228, 228},
	defaults:      []uint32{2403000000, 2425000000, 2479000000},
	defaultMaxDR:  5,
	defaultDR:     3,
	joinDRs:       []uint8{5, 4, 3, 2, 1, 0},
	rx2Freq:       2423000000,
	rx2DR:         0,
	maxEIRP:       10,
	maxPowerIndex: 7,
	freqFactor:    200,
	freqMin:       2400000000,
	freqMax:       2480000000,
	txParamSetup:  true,
}

// WW2G4Plan is the worldwide 2.4 GHz channel plan, for radios such as the
// sx128x. Call Reset before use.
type WW2G4Plan struct {
	dynamicPlan
}

func (p *WW2G4Plan) Reset() { p.init(&ww2g4) }
