# wireless

[![CI](https://github.com/tinygo-org/wireless/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/tinygo-org/wireless/actions/workflows/ci.yml) [![coverage](https://img.shields.io/endpoint?url=https://raw.githubusercontent.com/tinygo-org/wireless/badges/coverage.json)](https://github.com/tinygo-org/wireless/actions/workflows/ci.yml)

Wireless communication protocol implementations to be used by TinyGo supported radios.

For example, this program sends WSPR packet data:

```go
package main

import (
	"time"

	"tinygo.org/x/wireless/wspr"
)

func main() {
	println("Starting WSPR communication example...")
	time.Sleep(2 * time.Second)

	// init the modem
	println("WSPR modem initialized.")
	radio := initRadio()

	frequency := radio.GetBaseFrequency()
	println("Transmitting on frequency", frequency, "Hz")

	data := make([]byte, 256)

	// Example WSPR packet data
	// K1ABC FN42 37
	// See https://en.wikipedia.org/wiki/WSPR_(amateur_radio_software)
	msg, err := wspr.NewMessage("K1ABC", "FN42", 37)
	if err != nil {
		println("Error creating WSPR message:", err.Error())
		return
	}
	n, err := msg.WriteSymbols(data)
	if err != nil {
		println("error writing WSPR message")
		return
	}

	// transmit some data
	for range 50 {
		println("Transmitting WSPR message with", n, "symbols")
		if err := radio.WriteSymbols(data[:n]); err != nil {
			println("error transmitting WSPR message:", err.Error())
			return
		}

		println("Waiting for next transmission...")
		time.Sleep(15 * time.Second)
	}

	time.Sleep(2 * time.Second)

	// put the radio in standby
	println("Putting radio in standby mode...")
	radio.Standby()
	time.Sleep(1 * time.Second)

	println("WSPR modem example completed.")
	radio.Close()
}
```

## Supported Protocols

| Protocol | Package | Description |
| --- | --- | --- |
| [AFSK](afsk) | `afsk` | Audio Frequency-Shift Keying |
| [FSK4](fsk4) | `fsk4` | 4-level Frequency-Shift Keying |
| [IEEE 802.15.4](ieee802154) | `ieee802154` | MAC layer for the low power radio standard under Zigbee and Thread |
| [LoRaWAN](lora/lorawan) | `lora/lorawan` | Long Range Wide Area Networking |
| [Meshtastic](meshtastic) | `meshtastic` | Meshtastic client node over LoRa |
| [Morse](morse) | `morse` | Morse code |
| [Thread](thread) | `thread` | Thread 1.1 minimal end device |
| [U4B](u4b) | `u4b` | Telemetry over WSPR |
| [WSPR](wspr) | `wspr` | Weak Signal Propagation Reporter |
| [Zigbee](zigbee) | `zigbee` | Zigbee 3.0 end device |

### AFSK

Audio Frequency-Shift Keying

https://notblackmagic.com/bitsnpieces/afsk/

### FSK4

Frequency-shift keying (FSK4)

https://en.wikipedia.org/wiki/Frequency-shift_keying

### IEEE 802.15.4

The MAC layer of IEEE 802.15.4, the low power radio standard under Zigbee and Thread. It has the frame format, frame security, CSMA-CA, active scan, association and data polling.

https://en.wikipedia.org/wiki/IEEE_802.15.4

### LoRa

Long Range (LoRa)

https://en.wikipedia.org/wiki/LoRa

The LoRa radio types are in [tinygo.org/x/drivers/lora](https://pkg.go.dev/tinygo.org/x/drivers/lora).

### LoRaWAN

Long Range Wide Area Networking (LoRaWAN). A Class A end device with OTAA, ABP, downlinks, MAC commands and ADR. Supports the AU915, EU868, US915 and WW2G4 regions.

https://en.wikipedia.org/wiki/LoRa#LoRaWAN

### Morse

Morse code

https://en.wikipedia.org/wiki/Morse_code#Amateur_radio

### Thread

A Thread 1.1 minimal end device that is always on, built on the IEEE 802.15.4 MAC. It attaches to a network such as one from an OpenThread Border Router, and sends and receives UDP.

https://en.wikipedia.org/wiki/Thread_(network_protocol)

### U4B

Telemetry protocol on Weak Signal Propagation Reporter (WSPR)

https://qrp-labs.com/u4b/u4bdecoding.html

### WSPR

Weak Signal Propagation Reporter (WSPR)

https://en.wikipedia.org/wiki/WSPR_(amateur_radio_software)

### Zigbee

A Zigbee 3.0 end device that is always on, built on the IEEE 802.15.4 MAC. It joins networks such as Zigbee2MQTT or ZHA.

https://en.wikipedia.org/wiki/Zigbee

## Supported Radios

- ESP32-C6 and ESP32-C5 IEEE 802.15.4 radio, using [espradio](https://github.com/tinygo-org/espradio)
- si5351
- SX126X
- SX127X
- SX128X
- STM32WLx
