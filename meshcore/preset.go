// Package meshcore implements a MeshCore chat node on a LoRa radio. It sends and
// receives adverts, direct messages and channel messages. It does not repeat
// packets, as MeshCore chat nodes do not.
package meshcore

import "tinygo.org/x/drivers/lora"

const (
	// SyncWord is the LoRa sync word of every MeshCore radio, the private
	// network sync word of RadioLib.
	SyncWord = 0x12
	// SyncWordSX126x is SyncWord in the two byte form of the SX126x register.
	SyncWordSX126x = 0x1424
)

// Preset holds the radio settings of a MeshCore network.
type Preset struct {
	Name            string
	FrequencyHz     uint32
	BandwidthHz     uint32
	Bandwidth       uint8 // a lora.Bandwidth constant
	SpreadingFactor uint8
	CodingRate      uint8 // a lora.CodingRate constant
	// PathHashSize is the bytes of each node hash in a flood path, 1 to 3. 0 is 1.
	PathHashSize uint8
}

// Community presets, from https://api.meshcore.nz/api/v1/config.
var (
	USA              = Preset{"USA", 910525000, 62500, lora.Bandwidth_62_5, 7, lora.CodingRate4_5, 1}
	Canada           = Preset{"Canada", 910525000, 62500, lora.Bandwidth_62_5, 7, lora.CodingRate4_5, 3}
	EUNarrow         = Preset{"EU/UK (Narrow)", 869618000, 62500, lora.Bandwidth_62_5, 8, lora.CodingRate4_8, 1}
	EU433Narrow      = Preset{"EU 433MHz (Narrow)", 433650000, 62500, lora.Bandwidth_62_5, 8, lora.CodingRate4_8, 1}
	Australia        = Preset{"Australia", 915800000, 250000, lora.Bandwidth_250_0, 10, lora.CodingRate4_5, 2}
	AustraliaNarrow  = Preset{"Australia (Narrow)", 916575000, 62500, lora.Bandwidth_62_5, 7, lora.CodingRate4_7, 2}
	NewZealandNarrow = Preset{"New Zealand (Narrow)", 917375000, 62500, lora.Bandwidth_62_5, 7, lora.CodingRate4_5, 2}
)

var presets = [...]*Preset{&USA, &Canada, &EUNarrow, &EU433Narrow, &Australia, &AustraliaNarrow, &NewZealandNarrow}

// PresetByName returns the preset with a name such as USA, or nil.
func PresetByName(name string) *Preset {
	for _, p := range presets {
		if p.Name == name {
			return p
		}
	}
	return nil
}

// Preamble returns the preamble length. Low spreading factors get a longer
// one, see preambleLengthForSF in src/helpers/radiolib/RadioLibWrappers.h.
func (p *Preset) Preamble() uint16 {
	if p.SpreadingFactor <= 8 {
		return 32
	}
	return 16
}

func (p *Preset) pathHashSize() uint8 {
	if p.PathHashSize == 0 || p.PathHashSize > 3 {
		return 1
	}
	return p.PathHashSize
}

// lowDataRate turns on low data rate optimization for symbols of 16 ms or more,
// see section 6.1.1.4 of the SX1261/2 datasheet.
func (p *Preset) lowDataRate() uint8 {
	if uint64(1<<p.SpreadingFactor)*1000 >= 16*uint64(p.BandwidthHz) {
		return lora.LowDataRateOptimizeOn
	}
	return lora.LowDataRateOptimizeOff
}
