//go:build stm32wlx && lorae5

package common

import (
	"machine"

	"tinygo.org/x/drivers/sx126x"
)

func newRadioControl() sx126x.RadioController {
	return sx126x.NewRadioControl(sx126x.NewRFSwitchLoRaE5(machine.PA4, machine.PB5))
}
