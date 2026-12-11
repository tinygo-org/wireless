package region

import "tinygo.org/x/drivers/lora"

// Values from RP002-1.0.4 section 2.4 and region_eu_868_defs.h in Semtech LoRa
// Basics Modem. The bands and duty cycles are from ETSI EN 300 220 as in
// duty_cycle_by_band_eu_868.
var eu868 = dynamicParams{
	dataRates: []DataRate{
		{lora.SpreadingFactor12, lora.Bandwidth_125_0, lora.CodingRate4_5},
		{lora.SpreadingFactor11, lora.Bandwidth_125_0, lora.CodingRate4_5},
		{lora.SpreadingFactor10, lora.Bandwidth_125_0, lora.CodingRate4_5},
		{lora.SpreadingFactor9, lora.Bandwidth_125_0, lora.CodingRate4_5},
		{lora.SpreadingFactor8, lora.Bandwidth_125_0, lora.CodingRate4_5},
		{lora.SpreadingFactor7, lora.Bandwidth_125_0, lora.CodingRate4_5},
		{lora.SpreadingFactor7, lora.Bandwidth_250_0, lora.CodingRate4_5},
	},
	maxPayload:    []uint8{59, 59, 59, 123, 250, 250, 250},
	defaults:      []uint32{868100000, 868300000, 868500000},
	defaultMaxDR:  5,
	defaultDR:     3,
	joinDRs:       []uint8{5, 4, 3, 2, 1, 0},
	rx2Freq:       869525000,
	rx2DR:         0,
	maxEIRP:       16,
	maxPowerIndex: 7,
	freqFactor:    100,
	freqMin:       863000000,
	freqMax:       870000000,
	bands: []band{
		{863000000, 865000000, 1000},
		{865000000, 868000001, 100},
		{868000001, 868600001, 100},
		{868700000, 869200001, 1000},
		{869400000, 869650001, 10},
		{869700000, 870000001, 100},
	},
}

// EU868Plan is the EU 863-870 MHz channel plan. Call Reset before use.
type EU868Plan struct {
	dynamicPlan
}

func (p *EU868Plan) Reset() { p.init(&eu868) }
