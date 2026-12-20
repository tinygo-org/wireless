//go:build !((sam && (atsamd21 || atsamd51 || atsame5x)) || nrf || rp2040 || rp2350 || stm32wlx || stm32l0 || stm32f4 || stm32l4 || esp32c3 || esp32c5 || esp32c6 || esp32s3)

package main

import "tinygo.org/x/wireless/meshcore"

// privateKey is nil since there is no flash to keep it in, so the node makes a
// new one at each start.
func privateKey() *[meshcore.PrivateKeySize]byte {
	return nil
}
