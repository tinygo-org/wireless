# MeshCore

<img src="../images/meshcore.svg" alt="MeshCore logo" height="48">

A MeshCore chat node on a LoRa radio. It talks to stock MeshCore companion nodes and the MeshCore app on the same radio preset.

https://github.com/meshcore-dev/MeshCore

## Features

- Community radio presets, and any frequency, bandwidth, spreading factor and coding rate
- Ed25519 identities with the 64 byte private keys the MeshCore app exports
- Signed adverts, flood or zero hop, with name and location
- A contact table filled from adverts, or by public key
- Direct text messages with ECDH, AES-128 and HMAC, with ACKs
- Return paths, so messages go direct after the first flood
- Group channels, including Public, hashtag channels and private keys
- Multi byte path hashes

Not yet supported: repeating, room servers, logins and requests, signed text, multipart ACKs, TRACE and transport codes.

A chat node does not repeat packets. Messages cross the mesh through MeshCore repeaters.

## Radios

Uses the LoRa radio types from [tinygo.org/x/drivers/lora](https://pkg.go.dev/tinygo.org/x/drivers/lora), such as the SX126x, SX127x, SX128x and STM32WLx. The SX128x is a 2.4 GHz radio and the presets are sub-GHz, so it needs a `Preset` with a frequency and bandwidth it supports, and only reaches nodes on that same preset.

The sync word is 0x12. The SX126x driver takes it in register form, which is the default. Set `Config.SyncWord` to `meshcore.SyncWord` for the SX127x.

## Usage

```go
node, err := meshcore.New(radio, meshcore.Config{
	PrivateKey: &key, // 64 bytes saved in flash
	Name:       "TinyGo",
	Preset:     &meshcore.USA,
	Clock:      unixTime,
})
if err != nil {
	return err
}
node.Configure()
node.HandleChannel(func(ch *meshcore.Channel, ts uint32, text []byte) {
	println(ch.Name, string(text))
})
node.HandleText(func(c *meshcore.Contact, ts uint32, text []byte) {
	println(string(c.Name()), "says", string(text))
})

node.SendAdvert(true)
for {
	node.Process(time.Minute)
}
```

Keep the private key across restarts, since contacts know a node by its key. `NewPrivateKey` makes one from 32 random bytes. Without a key the node makes a new one at each start.

MeshCore uses Unix time. Other nodes drop an advert whose time is not later than the last one they saw from that node. Without `Clock` the node counts from 2026-01-01 at each start, so after a restart its adverts are ignored for a while. Give it a real clock if you can.

`SendText` floods the first message to a contact. The answer tells the node a route, and later messages go direct. It returns an ACK code, and the `HandleAck` handler gets the same code when the message arrives. If a direct message gets no ACK, call `ResetPath` on the contact to flood again.

The node keeps 16 contacts and drops the oldest one added when it is full, so its `*Contact` then holds the new one. Keep the public key and look the contact up with `Contact` before a later send. Each new contact allocates an AES cipher.

Ed25519 signing needs a few KB of stack. On Cortex-M build with `-stack-size=8KB`, since the TinyGo default of 2 KB is too small.

## Example

See [examples/meshcore/chat](../examples/meshcore/chat) and [examples/meshcore/console](../examples/meshcore/console).
