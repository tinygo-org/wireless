# Zigbee

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="../images/zigbee-white.svg">
  <img src="../images/zigbee.svg" alt="Zigbee logo" height="48">
</picture>

A Zigbee 3.0 end device that is always on. It runs on top of the [IEEE 802.15.4](../ieee802154) MAC and joins networks such as Zigbee2MQTT or ZHA.

https://en.wikipedia.org/wiki/Zigbee

## Packages

- `zigbee` the end device, joins a network and handles messages
- `nwk` the network layer
- `aps` the application support sub-layer
- `security` frame security
- `zdo` Zigbee device object messages
- `zcl` the Zigbee Cluster Library with the Basic, Identify and On/Off clusters

## Usage

```go
dev := zigbee.New(radio, extAddr, zigbee.Config{
	Endpoints: []zigbee.Endpoint{{
		ID:       1,
		Profile:  aps.ProfileHA,
		DeviceID: 0x0100,
		Clusters: []zcl.Cluster{&zcl.Basic{}, &zcl.Identify{}, onoff},
	}},
})

if err := dev.Join(); err != nil {
	return err
}
for {
	dev.Process(time.Second)
}
```

## Example

See [examples/zigbee/light](../examples/zigbee/light).
