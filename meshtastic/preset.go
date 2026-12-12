// Package meshtastic implements a Meshtastic client node on a LoRa radio. It
// sends and receives channel messages and rebroadcasts packets for the mesh.
package meshtastic

import "tinygo.org/x/drivers/lora"

// Preset is a modem preset. The values match ModemPreset in config.proto.
type Preset uint8

const (
	LongFast     Preset = 0
	LongSlow     Preset = 1
	MediumSlow   Preset = 3
	MediumFast   Preset = 4
	ShortSlow    Preset = 5
	ShortFast    Preset = 6
	LongModerate Preset = 7
	ShortTurbo   Preset = 8
	LongTurbo    Preset = 9
)

const (
	// SyncWord is the LoRa sync word of every Meshtastic radio.
	SyncWord = 0x2B
	// SyncWordSX126x is SyncWord in the two byte form of the SX126x register.
	SyncWordSX126x = 0x24B4
)

// Modem holds the LoRa settings of a preset.
type Modem struct {
	BandwidthHz     uint32
	Bandwidth       uint8 // a lora.Bandwidth constant
	SpreadingFactor uint8
	CodingRate      uint8 // a lora.CodingRate constant
	Preamble        uint16
}

// String returns the preset name. A channel with no name uses it for the
// frequency slot and the channel hash, see DisplayFormatters.cpp in the firmware.
func (p Preset) String() string {
	switch p {
	case LongSlow:
		return "LongSlow"
	case MediumSlow:
		return "MediumSlow"
	case MediumFast:
		return "MediumFast"
	case ShortSlow:
		return "ShortSlow"
	case ShortFast:
		return "ShortFast"
	case LongModerate:
		return "LongMod"
	case ShortTurbo:
		return "ShortTurbo"
	case LongTurbo:
		return "LongTurbo"
	}
	return "LongFast"
}

// Modem returns the LoRa settings of the preset. Wide is for the 2.4 GHz region.
// Values from modemPresetToParams in MeshRadio.h of the firmware.
func (p Preset) Modem(wide bool) Modem {
	m := Modem{SpreadingFactor: 11, CodingRate: lora.CodingRate4_5, Preamble: 16}
	narrow, wideBW := bw250, bw812
	switch p {
	case ShortTurbo:
		narrow, wideBW = bw500, bw1625
		m.SpreadingFactor = 7
	case ShortFast:
		m.SpreadingFactor = 7
	case ShortSlow:
		m.SpreadingFactor = 8
	case MediumFast:
		m.SpreadingFactor = 9
	case MediumSlow:
		m.SpreadingFactor = 10
	case LongTurbo:
		narrow, wideBW = bw500, bw1625
		m.CodingRate = lora.CodingRate4_8
	case LongModerate:
		narrow, wideBW = bw125, bw406
		m.CodingRate = lora.CodingRate4_8
	case LongSlow:
		narrow, wideBW = bw125, bw406
		m.SpreadingFactor = 12
		m.CodingRate = lora.CodingRate4_8
	}
	b := narrow
	if wide {
		b = wideBW
		m.Preamble = 12
	}
	m.BandwidthHz = b.hz
	m.Bandwidth = b.code
	return m
}

// lowDataRate turns on low data rate optimization for symbols of 16 ms or more,
// see section 6.1.1.4 of the SX1261/2 datasheet.
func (m Modem) lowDataRate() uint8 {
	if uint64(1<<m.SpreadingFactor)*1000 >= 16*uint64(m.BandwidthHz) {
		return lora.LowDataRateOptimizeOn
	}
	return lora.LowDataRateOptimizeOff
}

type bandwidth struct {
	hz   uint32
	code uint8
}

var (
	bw125  = bandwidth{125000, lora.Bandwidth_125_0}
	bw250  = bandwidth{250000, lora.Bandwidth_250_0}
	bw406  = bandwidth{406250, lora.Bandwidth_406_25}
	bw500  = bandwidth{500000, lora.Bandwidth_500_0}
	bw812  = bandwidth{812500, lora.Bandwidth_812_5}
	bw1625 = bandwidth{1625000, lora.Bandwidth_1625_0}
)
