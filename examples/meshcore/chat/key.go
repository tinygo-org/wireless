//go:build (sam && (atsamd21 || atsamd51 || atsame5x)) || nrf || rp2040 || rp2350 || stm32wlx || stm32l0 || stm32f4 || stm32l4 || esp32c3 || esp32c5 || esp32c6 || esp32s3

package main

import (
	"bytes"
	"machine"

	"tinygo.org/x/wireless/meshcore"
)

var keyMagic = [4]byte{'M', 'C', 'K', '1'}

// privateKey loads the key from the start of the flash after the program, or
// makes one and saves it there on the first start.
func privateKey() *[meshcore.PrivateKeySize]byte {
	var rec [len(keyMagic) + meshcore.PrivateKeySize]byte
	var key [meshcore.PrivateKeySize]byte
	if _, err := machine.Flash.ReadAt(rec[:], 0); err == nil && bytes.Equal(rec[:len(keyMagic)], keyMagic[:]) {
		copy(key[:], rec[len(keyMagic):])
		return &key
	}
	key, err := meshcore.GenerateKey(random)
	if err != nil {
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
