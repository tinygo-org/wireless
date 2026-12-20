//go:build !((sam && (atsamd21 || atsamd51 || atsame5x)) || nrf || rp2350 || stm32wlx || stm32l0 || stm32f4 || stm32l4 || esp32c3 || esp32c5 || esp32c6 || esp32s3)

package main

import (
	"crypto/rand"

	"tinygo.org/x/wireless/meshtastic"
)

// privateKey is new at each start since there is no flash to keep it in. It is
// nil without crypto/rand, such as on the RP2040, and then there is no PKI.
func privateKey() *[meshtastic.KeySize]byte {
	var key [meshtastic.KeySize]byte
	if _, err := rand.Read(key[:]); err != nil {
		println("no random key:", err.Error())
		return nil
	}
	return &key
}
