//go:build featherwing || lgt92 || sx128x || (sx126x && !stm32wlx)

package common

import "machine"

// risingEdge returns an interrupt setup function for a radio DIO pin.
func risingEdge(p machine.Pin) func(func()) error {
	return func(callback func()) error {
		p.SetInterrupt(0, nil)
		p.Configure(machine.PinConfig{Mode: machine.PinInputPulldown})
		return p.SetInterrupt(machine.PinRising, func(machine.Pin) { callback() })
	}
}
