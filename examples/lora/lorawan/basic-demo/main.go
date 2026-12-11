// Simple code for connecting to Lorawan network and uploading sample payload
package main

import (
	"encoding/hex"
	"errors"
	"strconv"
	"time"

	"tinygo.org/x/wireless/examples/lora/lorawan/common"
	"tinygo.org/x/wireless/lora/lorawan"
	"tinygo.org/x/wireless/lora/lorawan/region"
)

var (
	reg   string
	debug string
)

const (
	LORAWAN_JOIN_TIMEOUT_SEC    = 180
	LORAWAN_RECONNECT_DELAY_SEC = 15
	LORAWAN_UPLINK_DELAY_SEC    = 60
)

var dev lorawan.Device

func plan() region.Plan {
	switch reg {
	case "AU915":
		return &region.AU915Plan{SubBand: 2}
	case "US915":
		// The Things Network uses sub-band 2.
		return &region.US915Plan{SubBand: 2}
	case "WW2G4":
		return &region.WW2G4Plan{}
	default:
		return &region.EU868Plan{}
	}
}

func loraConnect() error {
	start := time.Now()
	for time.Since(start) < LORAWAN_JOIN_TIMEOUT_SEC*time.Second {
		println("Trying to join network")
		// DevNonce is not saved in flash, so it starts over after a reset. See the
		// DevNonce section of lora/lorawan/TTN.md.
		err := dev.Join()
		if err == nil {
			println("Connected to network !")
			return nil
		}
		println("Join error:", err.Error(), "retrying in", LORAWAN_RECONNECT_DELAY_SEC, "sec")
		time.Sleep(time.Second * LORAWAN_RECONNECT_DELAY_SEC)
	}

	err := errors.New("Unable to join Lorawan network")
	println(err.Error())
	return err
}

func failMessage(err error) {
	println("FATAL:", err.Error())
	for {
	}
}

func main() {
	println("*** Lorawan basic join and uplink demo ***")

	// Board specific Lorawan initialization
	radio, err := common.SetupLora()
	if err != nil {
		failMessage(err)
	}
	dev.Radio = radio
	dev.Plan = plan()

	// Configure JoinEUI, DevEUI, AppKey, and public/private Lorawan Network
	setLorawanKeys()

	if debug != "" {
		println("main: DevEui, " + hex.EncodeToString(dev.DevEUI[:]))
		println("main: JoinEui, " + hex.EncodeToString(dev.JoinEUI[:]))
	}

	if err := loraConnect(); err != nil {
		failMessage(err)
	}

	if debug != "" {
		println("main: DevAddr,", dev.Session.DevAddr)
		println("main: NetID,", dev.Session.NetID)
	}

	// Send an uplink sample message now and then
	var payload []byte
	for upCount := 1; ; upCount++ {
		payload = append(payload[:0], "Hello TinyGo #"...)
		payload = strconv.AppendInt(payload, int64(upCount), 10)

		// The duty cycle can still block the band of the join request.
		time.Sleep(dev.DutyCycleWait())
		dl, err := dev.Send(1, payload)
		if err != nil {
			println("Uplink error:", err.Error())
		} else {
			println("Uplink success, count", upCount)
		}
		if dl.Received {
			println("Downlink on port", dl.Port, "payload", hex.EncodeToString(dl.Payload))
		}

		println("Sleeping for", LORAWAN_UPLINK_DELAY_SEC, "sec")
		time.Sleep(time.Second * LORAWAN_UPLINK_DELAY_SEC)
	}
}
