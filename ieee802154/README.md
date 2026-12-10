# IEEE 802.15.4

The MAC layer of IEEE 802.15.4, the low power 2.4 GHz radio standard under Zigbee and Thread.

https://en.wikipedia.org/wiki/IEEE_802.15.4

## Features

- Frame encode and decode
- Frame security with CCM*
- CSMA-CA
- Active scan for PANs
- Association with a coordinator
- Data polling

## Usage

```go
mac := ieee802154.New(radio, extAddr, ieee802154.DefaultConfig())

var pans [16]ieee802154.PANDescriptor
n, err := mac.ActiveScan(ieee802154.AllChannels, 3, pans[:])
```

The radio must implement the `ieee802154.Radio` interface. The ESP32-C6 and ESP32-C5 radio is supported using [espradio](https://github.com/tinygo-org/espradio).

## Example

See [examples/ieee802154/scan](../examples/ieee802154/scan).
