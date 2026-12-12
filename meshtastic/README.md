# Meshtastic

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="../images/meshtastic-white.svg">
  <img src="../images/meshtastic.svg" alt="Meshtastic logo" height="48">
</picture>

A Meshtastic client node on a LoRa radio. It talks to stock Meshtastic devices on the same channel and rebroadcasts packets for the mesh.

https://meshtastic.org/docs/overview/mesh-algo/

## Features

- Modem presets and frequency slots for every region
- Channels with AES-128 and AES-256 keys, including the default key
- Text, NodeInfo and Position messages
- Direct messages with PKI, X25519 and AES-256-CCM, as firmware 2.5 and later require
- A Block interface to use a hardware AES
- Acks for direct messages that want one
- Answers NodeInfo requests
- Flood rebroadcast with hop limit, duplicate filtering and canceling when another node relays first

Not yet supported: MQTT, admin messages and telemetry.

Without `NodeNum` the node picks a random number at each start, and other nodes then list it again as a new node. `NodeNumFrom` makes a stable one from a unique ID.

## Radios

Uses the LoRa radio types from [tinygo.org/x/drivers/lora](https://pkg.go.dev/tinygo.org/x/drivers/lora), such as the SX126x, SX127x, SX128x and STM32WLx.

Pass a long timeout to `Process`, such as a minute. The SX127x driver drops a packet that is still arriving when `Rx` times out, so short timeouts lose packets.

The sync word is 0x2B. The SX126x driver takes it in register form, which is the default. Set `Config.SyncWord` to `meshtastic.SyncWord` for the SX127x.

## Usage

```go
node, err := meshtastic.New(radio, meshtastic.Config{
	NodeNum: meshtastic.NodeNumFrom(machine.DeviceID()),
	Region:  &meshtastic.US,
	Preset:  meshtastic.LongFast,
	User:    meshtastic.User{LongName: "TinyGo", ShortName: "TG"},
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
	node.Process(time.Minute)
}
```

For direct messages give the node an X25519 private key. Keep it across restarts, since other nodes keep the first public key they see for a node. The node learns the keys of other nodes from their NodeInfo, and `SendText` to a node returns `ErrNoPublicKey` until it has one.

```go
cfg.PrivateKey = &key // 32 random bytes saved in flash
```

For a private channel pass its name and key.

```go
ch, err := meshtastic.NewChannel("Secret", key)
cfg.Channel = ch
```

## Example

See [examples/meshtastic/chat](../examples/meshtastic/chat).
