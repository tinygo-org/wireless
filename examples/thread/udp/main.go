// This example is a Thread end device that echoes UDP datagrams on port 1234.
// Sending "on" or "off" also turns the LED on or off.
package main

import (
	"time"

	"github.com/soypat/lneto/ipv6"
	"tinygo.org/x/wireless/thread"
)

// dataset is the active operational dataset of the network. Print it on the
// border router with "ot-ctl dataset active -x".
const dataset = "0e080000000000010000000300000f35060004001fffe0020811111111222222220708fdad70bfe5aa15dd051000112233445566778899aabbccddeeff030e4f70656e54687265616444656d6f010212340410445f2b5ca6f2a93a55ce570a70efeecb0c0402a0f7f8"

const port = 1234

func main() {
	time.Sleep(time.Second)
	initBoard()

	ds, err := thread.ParseDatasetHex(dataset)
	if err != nil {
		println("dataset:", err.Error())
		return
	}
	radio, ext, err := newRadio()
	if err != nil {
		println("could not enable radio:", err.Error())
		return
	}
	dev := thread.New(radio, ext, thread.Config{Dataset: ds})
	dev.HandleUDP(port, func(src [16]byte, srcPort uint16, payload []byte) {
		println("got", len(payload), "bytes from", addr(src), "port", srcPort)
		switch string(payload) {
		case "on":
			setLED(true)
		case "off":
			setLED(false)
		}
		if err := dev.SendUDP(src, srcPort, port, payload); err != nil {
			println("send:", err.Error())
		}
	})

	for {
		println("attaching to", ds.NetworkName, "on channel", ds.Channel)
		if err := dev.Attach(); err != nil {
			println("attach:", err.Error())
			time.Sleep(5 * time.Second)
			continue
		}
		println("attached as", dev.RLOC16())
		printed := 0
		for {
			if err := dev.Process(time.Second); err != nil {
				println("process:", err.Error())
				break
			}
			if a := dev.Addresses(); len(a) != printed {
				printed = len(a)
				for _, ip := range a {
					println("address", addr(ip))
				}
			}
		}
	}
}

func addr(a [16]byte) string {
	return string(ipv6.AppendFormatAddr(nil, a))
}
