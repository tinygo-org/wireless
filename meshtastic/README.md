# Meshtastic

A Meshtastic client node on a LoRa radio. It talks to stock Meshtastic devices on the same channel and rebroadcasts packets for the mesh.

https://meshtastic.org/docs/overview/mesh-algo/

## Features

- Modem presets and frequency slots for every region
- Channels with AES-128 and AES-256 keys, including the default key
- Text, NodeInfo and Position messages
- Acks for direct messages that want one
- Answers NodeInfo requests
- Flood rebroadcast with hop limit, duplicate filtering and canceling when another node relays first

Not yet supported: PKI direct messages, MQTT, admin messages and telemetry.

## Radios

Uses the LoRa radio types from [tinygo.org/x/drivers/lora](https://pkg.go.dev/tinygo.org/x/drivers/lora), such as the SX126x, SX127x, SX128x and STM32WLx.

The sync word is 0x2B. The SX126x driver takes it in register form, which is the default. Set `Config.SyncWord` to `meshtastic.SyncWord` for the SX127x.

## Usage

```go
node, err := meshtastic.New(radio, meshtastic.Config{
	Region: &meshtastic.US,
	Preset: meshtastic.LongFast,
	User:   meshtastic.User{LongName: "TinyGo", ShortName: "TG"},
})
if err != nil {
	return err
}
node.Configure()
node.Handle(meshtastic.PortText, func(h *meshtastic.Header, d *meshtastic.Data) {
	println(meshtastic.NodeID(h.From), string(d.Payload))
})

node.SendNodeInfo(meshtastic.Broadcast, true)
node.SendText(meshtastic.Broadcast, "hello mesh")
for {
	node.Process(time.Second)
}
```

For a private channel pass its name and key.

```go
ch, err := meshtastic.NewChannel("Secret", key)
cfg.Channel = ch
```

## Example

See [examples/meshtastic/chat](../examples/meshtastic/chat).
