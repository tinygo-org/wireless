//go:build pybadge

package main

import (
	"machine"
	"time"

	"tinygo.org/x/drivers/shifter"
)

// listen is short so a press is handled soon. The SX127x driver drops a packet
// that is still arriving when Rx times out, so a few packets are lost.
const listen = 5 * time.Second

// startButtons polls the A and B buttons and queues each press.
func startButtons() <-chan uint8 {
	presses := make(chan uint8, 4)
	b := shifter.NewButtons()
	b.Configure()
	go func() {
		var last uint8
		for {
			v, _ := b.ReadInput()
			v &= machine.BUTTON_A_MASK | machine.BUTTON_B_MASK
			if down := v &^ last; down != 0 {
				select {
				case presses <- down:
				default:
				}
			}
			last = v
			time.Sleep(50 * time.Millisecond)
		}
	}()
	return presses
}

const (
	buttonChannel = machine.BUTTON_A_MASK
	buttonDirect  = machine.BUTTON_B_MASK
)
