//go:build sam || nrf || rp2040 || rp2350 || stm32

package main

import (
	"machine"

	"tinygo.org/x/wireless/meshtastic"
)

// nodeNum comes from the chip ID, so the node keeps its number after a restart.
func nodeNum() uint32 {
	return meshtastic.NodeNumFrom(machine.DeviceID())
}
