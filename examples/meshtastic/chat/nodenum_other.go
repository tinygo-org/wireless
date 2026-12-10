//go:build !(sam || nrf || rp2040 || rp2350 || stm32)

package main

// nodeNum is 0 for a random number, since this chip has no machine.DeviceID.
func nodeNum() uint32 {
	return 0
}
