//go:build !esp32c6 && !esp32c5

package main

import (
	"errors"

	"tinygo.org/x/wireless/ieee802154"
)

func newRadio() (ieee802154.Radio, uint64, error) {
	return nil, 0, errors.New("this example needs an ESP32-C6 or ESP32-C5")
}
