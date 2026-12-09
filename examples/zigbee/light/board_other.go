//go:build !xiao_esp32c6 && !xiao_esp32c5

package main

func initBoard() {}

func setLED(on bool) {}
