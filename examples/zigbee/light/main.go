// This example is a Zigbee 3.0 On/Off light that joins a network such as
// Zigbee2MQTT or ZHA. Turn on permit join in the coordinator first.
package main

import (
	"time"

	"tinygo.org/x/wireless/zigbee"
	"tinygo.org/x/wireless/zigbee/aps"
	"tinygo.org/x/wireless/zigbee/zcl"
)

// deviceOnOffLight is the On/Off Light device ID, ZCL specification 07-5123 table 2-13.
const deviceOnOffLight = 0x0100

func main() {
	time.Sleep(time.Second)
	initBoard()

	radio, ext, err := newRadio()
	if err != nil {
		println("could not enable radio:", err.Error())
		return
	}

	onoff := &zcl.OnOff{OnChange: func(on bool) {
		println("light on:", on)
		setLED(on)
	}}
	dev := zigbee.New(radio, ext, zigbee.Config{
		Endpoints: []zigbee.Endpoint{{
			ID:       1,
			Profile:  aps.ProfileHA,
			DeviceID: deviceOnOffLight,
			Clusters: []zcl.Cluster{
				&zcl.Basic{ManufacturerName: "TinyGo", ModelID: "tinygo-light", SWBuildID: "0.1", PowerSource: zcl.PowerMains},
				&zcl.Identify{},
				onoff,
			},
		}},
	})

	for {
		println("joining...")
		if err := dev.Join(); err != nil {
			println("join:", err.Error())
			time.Sleep(5 * time.Second)
			continue
		}
		println("joined PAN", dev.PANID(), "on channel", dev.Channel(), "as", dev.NWKAddr())
		for {
			if err := dev.Process(time.Second); err != nil {
				println("process:", err.Error())
				break
			}
		}
	}
}
