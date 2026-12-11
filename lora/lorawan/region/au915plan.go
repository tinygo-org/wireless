package region

import "tinygo.org/x/drivers/lora"

// Values from RP002-1.0.4 AU915-928 and region_au_915_defs.h in Semtech LoRa
// Basics Modem, which starts with the uplink dwell time on.
var au915 = fixedParams{
	dataRates: []DataRate{
		{lora.SpreadingFactor12, lora.Bandwidth_125_0, lora.CodingRate4_5},
		{lora.SpreadingFactor11, lora.Bandwidth_125_0, lora.CodingRate4_5},
		{lora.SpreadingFactor10, lora.Bandwidth_125_0, lora.CodingRate4_5},
		{lora.SpreadingFactor9, lora.Bandwidth_125_0, lora.CodingRate4_5},
		{lora.SpreadingFactor8, lora.Bandwidth_125_0, lora.CodingRate4_5},
		{lora.SpreadingFactor7, lora.Bandwidth_125_0, lora.CodingRate4_5},
		{lora.SpreadingFactor8, lora.Bandwidth_500_0, lora.CodingRate4_5},
		{},
		{lora.SpreadingFactor12, lora.Bandwidth_500_0, lora.CodingRate4_5},
		{lora.SpreadingFactor11, lora.Bandwidth_500_0, lora.CodingRate4_5},
		{lora.SpreadingFactor10, lora.Bandwidth_500_0, lora.CodingRate4_5},
		{lora.SpreadingFactor9, lora.Bandwidth_500_0, lora.CodingRate4_5},
		{lora.SpreadingFactor8, lora.Bandwidth_500_0, lora.CodingRate4_5},
		{lora.SpreadingFactor7, lora.Bandwidth_500_0, lora.CodingRate4_5},
	},
	maxPayload: []uint8{59, 59, 59, 123, 250, 250, 250},
	up125Start: 915200000, up125Stp: 200000,
	up500Start: 915900000, up500Stp: 1600000,
	downStart: 923300000, downStp: 600000,
	max125DR:  5,
	dr500:     6,
	join125DR: 2,
	defaultDR: 3,
	rx1DR: [][6]uint8{
		{8, 8, 8, 8, 8, 8},
		{9, 8, 8, 8, 8, 8},
		{10, 9, 8, 8, 8, 8},
		{11, 10, 9, 8, 8, 8},
		{12, 11, 10, 9, 8, 8},
		{13, 12, 11, 10, 9, 8},
		{13, 13, 12, 11, 10, 9},
	},
	maxRX1DROffset:  5,
	rx2Freq:         923300000,
	rx2DR:           8,
	maxEIRP:         30,
	maxPowerIndex:   14,
	freqMin:         915000000,
	freqMax:         928000000,
	txParamSetup:    true,
	dwell:           true,
	maxPayloadDwell: []uint8{0, 0, 19, 61, 133, 250, 250},
	minDRDwell:      2,
}

// AU915Plan is the AU 915-928 MHz channel plan. SubBand 1 to 8 limits it to
// 8 channels of 125 kHz and one of 500 kHz. Call Reset before use.
type AU915Plan struct {
	fixedPlan
	SubBand uint8
}

func (p *AU915Plan) Reset() { p.init(&au915, p.SubBand) }
