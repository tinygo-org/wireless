//go:build (sam && (atsamd21 || atsamd51 || atsame5x)) || nrf || rp2350 || stm32wlx || stm32l0 || stm32f4 || stm32l4 || esp32c3 || esp32c5 || esp32c6 || esp32s3

package main

import (
	"bytes"
	"crypto/rand"
	"machine"

	"tinygo.org/x/wireless/meshtastic"
)

var keyMagic = [4]byte{'M', 'T', 'K', '1'}

// privateKey loads the key from the start of the flash after the program, or
// makes one and saves it there on the first start.
func privateKey() *[meshtastic.KeySize]byte {
	var rec [len(keyMagic) + meshtastic.KeySize]byte
	var key [meshtastic.KeySize]byte
	if _, err := machine.Flash.ReadAt(rec[:], 0); err == nil && bytes.Equal(rec[:len(keyMagic)], keyMagic[:]) {
		copy(key[:], rec[len(keyMagic):])
		return &key
	}
	if _, err := rand.Read(key[:]); err != nil {
		println("no random key:", err.Error())
		return nil
	}
	copy(rec[:], keyMagic[:])
	copy(rec[len(keyMagic):], key[:])
	if err := machine.Flash.EraseBlocks(0, 1); err != nil {
		println("key not saved:", err.Error())
	} else if _, err := machine.Flash.WriteAt(rec[:], 0); err != nil {
		println("key not saved:", err.Error())
	}
	return &key
}
