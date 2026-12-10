package meshtastic

import "errors"

var ErrRegion = errors.New("meshtastic: region too narrow for the preset")

// Region is a frequency band. Values from the regions table in RadioInterface.cpp
// of the firmware.
type Region struct {
	Name       string
	Start      uint32 // Hz
	End        uint32 // Hz
	DutyCycle  uint8  // percent
	PowerLimit int8   // dBm
	Wide       bool   // 2.4 GHz
}

var (
	US     = Region{"US", 902000000, 928000000, 100, 30, false}
	EU433  = Region{"EU_433", 433000000, 434000000, 10, 10, false}
	EU868  = Region{"EU_868", 869400000, 869650000, 10, 27, false}
	CN     = Region{"CN", 470000000, 510000000, 100, 19, false}
	JP     = Region{"JP", 920500000, 923500000, 100, 13, false}
	ANZ    = Region{"ANZ", 915000000, 928000000, 100, 30, false}
	ANZ433 = Region{"ANZ_433", 433050000, 434790000, 100, 14, false}
	RU     = Region{"RU", 868700000, 869200000, 100, 20, false}
	KR     = Region{"KR", 920000000, 923000000, 100, 23, false}
	TW     = Region{"TW", 920000000, 925000000, 100, 27, false}
	IN     = Region{"IN", 865000000, 867000000, 100, 30, false}
	NZ865  = Region{"NZ_865", 864000000, 868000000, 100, 36, false}
	TH     = Region{"TH", 920000000, 925000000, 10, 27, false}
	UA433  = Region{"UA_433", 433000000, 434700000, 10, 10, false}
	UA868  = Region{"UA_868", 868000000, 868600000, 1, 14, false}
	MY433  = Region{"MY_433", 433000000, 435000000, 100, 20, false}
	MY919  = Region{"MY_919", 919000000, 924000000, 100, 27, false}
	SG923  = Region{"SG_923", 917000000, 925000000, 100, 20, false}
	PH433  = Region{"PH_433", 433000000, 434700000, 100, 10, false}
	PH868  = Region{"PH_868", 868000000, 869400000, 100, 14, false}
	PH915  = Region{"PH_915", 915000000, 918000000, 100, 24, false}
	KZ433  = Region{"KZ_433", 433075000, 434775000, 100, 10, false}
	KZ863  = Region{"KZ_863", 863000000, 868000000, 100, 30, false}
	NP865  = Region{"NP_865", 865000000, 868000000, 100, 30, false}
	BR902  = Region{"BR_902", 902000000, 907500000, 100, 30, false}
	LORA24 = Region{"LORA_24", 2400000000, 2483500000, 100, 10, true}
)

var regions = [...]*Region{
	&US, &EU433, &EU868, &CN, &JP, &ANZ, &ANZ433, &RU, &KR, &TW, &IN, &NZ865, &TH,
	&UA433, &UA868, &MY433, &MY919, &SG923, &PH433, &PH868, &PH915, &KZ433, &KZ863,
	&NP865, &BR902, &LORA24,
}

// RegionByName returns the region with a name such as US or EU_868, or nil.
func RegionByName(name string) *Region {
	for _, r := range regions {
		if r.Name == name {
			return r
		}
	}
	return nil
}

// Slots returns the number of frequency slots for a bandwidth.
func (r *Region) Slots(bandwidthHz uint32) uint32 {
	return (r.End - r.Start) / bandwidthHz
}

// Frequency returns the center frequency in Hz. Slot counts from 1, and 0 picks
// the slot from the djb2 hash of the channel name, as applyModemConfig does in
// RadioInterface.cpp of the firmware. An empty name uses the preset name.
func (r *Region) Frequency(p Preset, channel string, slot uint32) (uint32, error) {
	m := p.Modem(r.Wide)
	n := r.Slots(m.BandwidthHz)
	if n == 0 {
		return 0, ErrRegion
	}
	if channel == "" {
		channel = p.String()
	}
	if slot == 0 {
		slot = djb2(channel)
	} else {
		slot--
	}
	slot %= n
	return r.Start + m.BandwidthHz/2 + slot*m.BandwidthHz, nil
}

// djb2 is the string hash from http://www.cse.yorku.ca/~oz/hash.html
func djb2(s string) uint32 {
	h := uint32(5381)
	for i := 0; i < len(s); i++ {
		h = h*33 + uint32(s[i])
	}
	return h
}
