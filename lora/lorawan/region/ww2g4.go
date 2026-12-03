package region

import "tinygo.org/x/drivers/lora"

// Frequency and TX power from region_ww_2g4_defs.h in Semtech LoRa Basics Modem
// https://github.com/Lora-net/SWL2001/blob/master/lbm/lbm_lib/smtc_modem_core/lr1mac/src/smtc_real/src/region_ww_2g4_defs.h
const (
	WW2G4_DEFAULT_FREQUENCY    = 2403000000
	WW2G4_DEFAULT_PREAMBLE_LEN = 8
	WW2G4_DEFAULT_TX_POWER_DBM = 10
)

type ChannelWW2G4 struct {
	channel
}

func (c *ChannelWW2G4) Next() bool {
	return false
}

type SettingsWW2G4 struct {
	settings
}

// WW2G4 returns the worldwide 2.4 GHz LoRaWAN settings, for radios such as the sx128x.
func WW2G4() *SettingsWW2G4 {
	return &SettingsWW2G4{settings: settings{
		joinRequestChannel: ww2g4Channel(),
		joinAcceptChannel:  ww2g4Channel(),
		uplinkChannel:      ww2g4Channel(),
	}}
}

// ww2g4Channel uses DR3, which is SF9 at 812 kHz.
func ww2g4Channel() *ChannelWW2G4 {
	return &ChannelWW2G4{channel: channel{WW2G4_DEFAULT_FREQUENCY,
		lora.Bandwidth_812_5,
		lora.SpreadingFactor9,
		lora.CodingRate4_8,
		WW2G4_DEFAULT_PREAMBLE_LEN,
		WW2G4_DEFAULT_TX_POWER_DBM}}
}
