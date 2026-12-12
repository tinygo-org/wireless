# wireless

[![CI](https://github.com/tinygo-org/wireless/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/tinygo-org/wireless/actions/workflows/ci.yml) [![coverage](https://img.shields.io/endpoint?url=https://raw.githubusercontent.com/tinygo-org/wireless/badges/coverage.json)](https://github.com/tinygo-org/wireless/actions/workflows/ci.yml)

Wireless communication protocol implementations to be used by TinyGo supported radios.

## Supported Protocols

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

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="images/lora-white.svg">
  <img src="images/lora.svg" alt="LoRa Alliance logo" height="48">
</picture>

Long Range (LoRa)

https://en.wikipedia.org/wiki/LoRa

The LoRa radio types are in [tinygo.org/x/drivers/lora](https://pkg.go.dev/tinygo.org/x/drivers/lora).

### LoRaWAN

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="images/lorawan-white.svg">
  <img src="images/lorawan.svg" alt="LoRaWAN logo" height="48">
</picture>

Long Range Wide Area Networking (LoRaWAN). A Class A end device with OTAA, ABP, downlinks, MAC commands and ADR. Supports the AU915, EU868, US915 and WW2G4 regions.

https://en.wikipedia.org/wiki/LoRa#LoRaWAN

### Meshtastic

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="images/meshtastic-white.svg">
  <img src="images/meshtastic.svg" alt="Meshtastic logo" height="48">
</picture>

Meshtastic is a LoRa-based mesh networking protocol and software platform.

https://en.wikipedia.org/wiki/Meshtastic

### Morse

Morse code

https://en.wikipedia.org/wiki/Morse_code#Amateur_radio

### Thread

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="images/thread-white.svg">
  <img src="images/thread.svg" alt="Thread logo" height="48">
</picture>

A Thread 1.1 minimal end device that is always on, built on the IEEE 802.15.4 MAC. It attaches to a network such as one from an OpenThread Border Router, and sends and receives UDP.

https://en.wikipedia.org/wiki/Thread_(network_protocol)

### U4B

Telemetry protocol on Weak Signal Propagation Reporter (WSPR)

https://qrp-labs.com/u4b/u4bdecoding.html

### WSPR

Weak Signal Propagation Reporter (WSPR)

https://en.wikipedia.org/wiki/WSPR_(amateur_radio_software)

### Zigbee

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="images/zigbee-white.svg">
  <img src="images/zigbee.svg" alt="Zigbee logo" height="48">
</picture>

A Zigbee 3.0 end device that is always on, built on the IEEE 802.15.4 MAC. It joins networks such as Zigbee2MQTT or ZHA.

https://en.wikipedia.org/wiki/Zigbee

## Supported Radios

- ESP32-C6 and ESP32-C5 IEEE 802.15.4 radio, using [espradio](https://github.com/tinygo-org/espradio)
- si5351
- SX126X
- SX127X
- SX128X
- STM32WLx

## How To Use

### Connect to a radio

First, connect to one of the radios that supports the protocol you want to use:

```go
	radio := sx126x.New(spi)
	radio.SetDeviceType(sx126x.DEVICE_TYPE_SX1262)

	// Create radio controller for target
	if err := radio.SetRadioController(newRadioControl()); err != nil {
		return nil, err
	}

	if state := radio.DetectDevice(); !state {
		return nil, errRadioNotFound
	}
```

### Use it with a protocol

Once you have a radio, you can use it with your desired protocol,

This program supports LoraWAN:

```go
	dev := &lorawan.Device{
		Radio:   radio,
		Plan:    &region.US915Plan{SubBand: 2},
		DevEUI:  devEUI,
		JoinEUI: joinEUI,
		AppKey:  appKey,
		ADR:     true,
	}
	radio.SetPublicNetwork(true)

	for dev.Join() != nil {
		time.Sleep(15 * time.Second)
	}

	dl, err := dev.Send(1, []byte("hello"))
	if dl.Received {
		println("downlink on port", dl.Port)
	}
```

