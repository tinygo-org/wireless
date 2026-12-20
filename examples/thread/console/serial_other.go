//go:build !esp32c6 && !esp32c5

package main

func readByte() (byte, bool) { return 0, false }

func reboot() {}
