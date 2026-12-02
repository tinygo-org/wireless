//go:build stm32wlx && !gnse && !lorae5

package common

import (
	"machine"

	"tinygo.org/x/drivers/sx126x"
)

func newRadioControl() sx126x.RadioController {
	return sx126x.NewRadioControl(sx126x.NewRFSwitchNucleoWL55JC(machine.PC4, machine.PC5, machine.PC3))
}
