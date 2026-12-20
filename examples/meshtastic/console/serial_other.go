//go:build !baremetal

package main

func readByte() (byte, bool) { return 0, false }
