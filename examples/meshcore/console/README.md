# MeshCore console

A serial console for a MeshCore chat node, with commands like [meshcore-cli](https://github.com/meshcore-dev/meshcore-cli). Send messages, list the contacts and change the settings from the serial monitor. It sends a flood advert at start, after each change of settings and every 3 hours, and a zero hop advert every 15 minutes.

```
> infos
name: TinyGo
public_key: 468dbadde7a965a749bf8fd4850dae73147113d2a0c4c97173ea978ea7667e1e
radio: 869.618,62.5,8,8
tx_power: 20
coords: none
time: 1797780739
> public hello mesh
> set_channel 1 #test
```

Settings live in RAM, so they go back to the defaults after a restart. A change of settings makes the node again. It keeps its key and contacts, and the next message to each contact floods to find the path again. The private key works as in the [chat example](../chat).

MeshCore needs the Unix time. Set it at build time with `-X main.buildTime=$(date +%s)`, or later with `time`. The node counts up from there.

The node receives in 1 second turns and runs a typed command between turns. The SX127x driver drops a packet that is still arriving at the end of a turn, so now and then a packet is lost.

Set the preset with `-X main.preset=...` and the name with `-X main.name=...`, as in the chat example.

## Commands

| Command | Description |
| --- | --- |
| `help` | list the commands |
| `infos`, `i` | show the node settings |
| `ver`, `v` | show the version |
| `contacts`, `list`, `lc` | list the contacts |
| `msg`, `m <contact> <message>` | send a direct message, to a contact name or public key prefix |
| `public`, `dch <message>` | send to the Public channel |
| `chan`, `ch <n> <message>` | send to a channel |
| `get_channels` | list the channels |
| `set_channel <n> <name> [<key>]` | set a channel, a `#name` needs no key, up to 4 channels |
| `remove_channel <n>` | remove a channel |
| `advert`, `a` | send a zero hop advert |
| `floodadv` | send a flood advert |
| `path <contact>` | show whether messages to a contact go direct or flood |
| `reset_path`, `rp <contact>` | flood the next message to a contact |
| `time <epoch>` | set the Unix time, it must not go back |
| `clock` | show the time |
| `set name <name>` | set the name |
| `set radio <freq,bw,sf,cr>` | set the radio, MHz, kHz, 5 to 12 and 5 to 8 |
| `set tx <dBm>` | set the transmit power |
| `set lat <degrees>`, `set lon <degrees>`, `set coords <lat,lon>` | set the location in adverts |
| `get <name\|radio\|tx\|lat\|lon\|coords>` | get a setting |

## Building

Ed25519 signing needs more stack than the 2 KB TinyGo gives a goroutine on Cortex-M by default, so build with `-stack-size=8KB`.

### PyBadge with LoRa FeatherWing (SX127x)

```
tinygo flash -stack-size=8KB -target pybadge -tags featherwing -ldflags="-X main.buildTime=$(date +%s) -X 'main.preset=EU/UK (Narrow)'" ./examples/meshcore/console
```

### Pico with SX1262

Change the pins in `examples/lora/lorawan/common/sx126x.go` for other boards.

```
tinygo flash -stack-size=8KB -target pico -tags sx126x -ldflags="-X main.buildTime=$(date +%s)" ./examples/meshcore/console
```
