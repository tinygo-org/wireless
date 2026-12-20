//go:build esp32c6 || esp32c5

package main

import "machine"

func readByte() (byte, bool) {
	if machine.Serial.Buffered() == 0 {
		return 0, false
	}
	c, err := machine.Serial.ReadByte()
	return c, err == nil
}

func reboot() { machine.CPUReset() }
