//go:build xiao_esp32c5

package main

import "machine"

// The XIAO-ESP32C5 user LED is on when its pin is low. See the Seeed Studio
// XIAO ESP32C5 wiki blink example.
func initBoard() {
	machine.LED.Configure(machine.PinConfig{Mode: machine.PinOutput})
	setLED(false)
}

func setLED(on bool) {
	machine.LED.Set(!on)
}
