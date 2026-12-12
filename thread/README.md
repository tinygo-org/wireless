# Thread

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="../images/thread-white.svg">
  <img src="../images/thread.svg" alt="Thread logo" height="48">
</picture>

A Thread 1.1 minimal end device that is always on. It runs on top of the [IEEE 802.15.4](../ieee802154) MAC and attaches to a Thread network such as one from an OpenThread Border Router.

https://en.wikipedia.org/wiki/Thread_(network_protocol)

## Packages

- `thread` the end device, attaches to a parent and sends and receives UDP
- `mle` Mesh Link Establishment messages and security
- `sixlowpan` IPv6 header compression and fragmentation

The IPv6, UDP and ICMPv6 frames come from [lneto](https://github.com/soypat/lneto).

## Features

- Attach with an active operational dataset
- MAC and MLE security, with key rotation from the parent
- SLAAC addresses for on-mesh prefixes from the network data
- UDP send and receive
- Answers ping

## Usage

Get the dataset from the border router.

```
ot-ctl dataset active -x
```

```go
ds, err := thread.ParseDatasetHex(dataset)
if err != nil {
	return err
}
dev := thread.New(radio, extAddr, thread.Config{Dataset: ds})
dev.HandleUDP(1234, func(src [16]byte, srcPort uint16, payload []byte) {
	dev.SendUDP(src, srcPort, 1234, payload)
})

if err := dev.Attach(); err != nil {
	return err
}
for {
	dev.Process(time.Second)
}
```

After a restart the parent drops messages with an older key sequence or frame counter. Save `dev.KeySequence()` and `dev.FrameCounter()` with some margin, and pass them back in `Config.KeySequence` and `Config.FrameCounter`.

Then send it a datagram from the border router.

```
ot-ctl udp open
ot-ctl udp send <device address> 1234 hello
```

## Example

See [examples/thread/udp](../examples/thread/udp).
