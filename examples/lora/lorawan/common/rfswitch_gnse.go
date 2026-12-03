//go:build stm32wlx && gnse

package common

import (
	"machine"

	"tinygo.org/x/drivers/sx126x"
)

func newRadioControl() sx126x.RadioController {
	return sx126x.NewRadioControl(sx126x.NewRFSwitchGNSE(machine.PA0, machine.PA1, machine.PB8))
}
