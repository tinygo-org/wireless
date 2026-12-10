// This example scans all IEEE 802.15.4 channels and prints each PAN it finds.
// It runs on the ESP32-C6 and ESP32-C5.
//
// tinygo flash -target xiao-esp32c6 -monitor .
package main

import (
	"time"

	"tinygo.org/x/wireless/ieee802154"
)

func main() {
	time.Sleep(time.Second)

	radio, ext, err := newRadio()
	if err != nil {
		println("could not enable radio:", err.Error())
		return
	}
	mac := ieee802154.New(radio, ext, ieee802154.DefaultConfig())
	print("extended address ")
	printHex(ext, 16)
	println()

	var pans [16]ieee802154.PANDescriptor
	for {
		println("scanning...")
		n, err := mac.ActiveScan(ieee802154.AllChannels, 3, pans[:])
		if err != nil {
			println("scan:", err.Error())
		}
		for i := range pans[:n] {
			printPAN(&pans[i])
		}
		println("found", n, "PANs")
		time.Sleep(5 * time.Second)
	}
}

func printPAN(d *ieee802154.PANDescriptor) {
	print("ch ", d.Channel, " pan 0x")
	printHex(uint64(d.Coord.PANID), 4)
	if d.Coord.Mode == ieee802154.AddrShort {
		print(" coord 0x")
		printHex(uint64(d.Coord.Short), 4)
	} else {
		print(" coord 0x")
		printHex(d.Coord.Ext, 16)
	}
	print(" rssi ", d.RSSI, " permit join ", d.Superframe.AssociationPermit)

	// Zigbee beacon payload, Zigbee specification 05-3474 section 3.6.7.
	p := d.BeaconPayload()
	if len(p) >= 11 && p[0] == 0 {
		var xpan uint64
		for i := 10; i >= 3; i-- {
			xpan = xpan<<8 | uint64(p[i])
		}
		print(" zigbee profile ", p[1]&0x0f, " extended pan 0x")
		printHex(xpan, 16)
	}
	println()
}

func printHex(v uint64, width int) {
	const digits = "0123456789abcdef"
	var b [16]byte
	for i := width - 1; i >= 0; i-- {
		b[i] = digits[v&0xf]
		v >>= 4
	}
	print(string(b[:width]))
}
