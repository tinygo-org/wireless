package region

import "tinygo.org/x/drivers/lora"

// Values from RP002-1.0.4 US902-928 and region_us_915_defs.h in Semtech LoRa
// Basics Modem.
var us915 = fixedParams{
	dataRates: []DataRate{
		{lora.SpreadingFactor10, lora.Bandwidth_125_0, lora.CodingRate4_5},
		{lora.SpreadingFactor9, lora.Bandwidth_125_0, lora.CodingRate4_5},
		{lora.SpreadingFactor8, lora.Bandwidth_125_0, lora.CodingRate4_5},
		{lora.SpreadingFactor7, lora.Bandwidth_125_0, lora.CodingRate4_5},
		{lora.SpreadingFactor8, lora.Bandwidth_500_0, lora.CodingRate4_5},
		{}, {}, {},
		{lora.SpreadingFactor12, lora.Bandwidth_500_0, lora.CodingRate4_5},
		{lora.SpreadingFactor11, lora.Bandwidth_500_0, lora.CodingRate4_5},
		{lora.SpreadingFactor10, lora.Bandwidth_500_0, lora.CodingRate4_5},
		{lora.SpreadingFactor9, lora.Bandwidth_500_0, lora.CodingRate4_5},
		{lora.SpreadingFactor8, lora.Bandwidth_500_0, lora.CodingRate4_5},
		{lora.SpreadingFactor7, lora.Bandwidth_500_0, lora.CodingRate4_5},
	},
	maxPayload: []uint8{19, 61, 133, 250, 250},
	up125Start: 902300000, up125Stp: 200000,
	up500Start: 903000000, up500Stp: 1600000,
	downStart: 923300000, downStp: 600000,
	max125DR:  3,
	dr500:     4,
	join125DR: 0,
	defaultDR: 1,
	rx1DR: [][6]uint8{
		{10, 9, 8, 8},
		{11, 10, 9, 8},
		{12, 11, 10, 9},
		{13, 12, 11, 10},
		{13, 13, 12, 11},
	},
	maxRX1DROffset: 3,
	rx2Freq:        923300000,
	rx2DR:          8,
	maxEIRP:        30,
	maxPowerIndex:  14,
	freqMin:        902000000,
	freqMax:        928000000,
}

// US915Plan is the US 902-928 MHz channel plan. SubBand 1 to 8 limits it to
// 8 channels of 125 kHz and one of 500 kHz, such as 2 for The Things Network.
// Call Reset before use.
type US915Plan struct {
	fixedPlan
	SubBand uint8
}

func (p *US915Plan) Reset() { p.init(&us915, p.SubBand) }
