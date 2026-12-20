# Meshtastic console

A serial console for a Meshtastic node, with commands like the options of the [Meshtastic Python CLI](https://meshtastic.org/docs/software/python/cli/usage/). Send messages, list the nodes heard and change the settings from the serial monitor. It sends its NodeInfo at start, after each change of settings and every 15 minutes.

```
> info
Owner: TinyGo (TG)
Node: !975ff755
Region: EU_868
Preset: LONG_FAST
Frequency: 869525000
Channel: LongFast default key
Hop limit: 3
Role: CLIENT
Public key: 701e35293854a3a9c391577d7d983f9fef2a1a1fca61c1875ba251d1ecefdf62
> sendtext hello mesh
```

Settings live in RAM, so they go back to the defaults after a restart. A change of settings makes the node again, and it keeps the public keys of the nodes it has heard. The private key and node number work as in the [chat example](../chat).

The node receives in 1 second turns and runs a typed command between turns. The SX127x driver drops a packet that is still arriving at the end of a turn, so now and then a packet is lost.

Set the region with `-ldflags="-X main.reg=EU_868"` and the name with `-X main.name=...`.

## Commands

| Command | Description |
| --- | --- |
| `help` | list the commands |
| `info` | show the node settings |
| `nodes` | list the nodes heard |
| `sendtext [--dest <!id>] <message>` | send a text message, to everyone or to one node |
| `sendnodeinfo [--dest <!id>]` | send the NodeInfo |
| `setlat <degrees>`, `setlon <degrees>`, `setalt <meters>` | set the position |
| `sendposition` | send the position to everyone |
| `set-owner <name>` | set the long name |
| `set-owner-short <name>` | set the short name, up to 4 characters |
| `set <field> <value>` | set `lora.region`, `lora.modem_preset`, `lora.channel_num`, `lora.hop_limit`, `lora.tx_power` or `device.role` |
| `get <field>` | get a field that `set` takes |
| `ch-set name <name>` | set the primary channel name |
| `ch-set psk <default\|none\|random\|0x<hex>>` | set the primary channel key |

## Building

Making the node needs more stack than the 2 KB TinyGo gives a goroutine on Cortex-M by default, so build with `-stack-size=8KB`. With the default the board stops answering after a few changes of settings.

### PyBadge with LoRa FeatherWing (SX127x)

```
tinygo flash -stack-size=8KB -target pybadge -tags featherwing -ldflags="-X main.reg=EU_868" ./examples/meshtastic/console
```

### Pico with SX1262

Change the pins in `examples/lora/lorawan/common/sx126x.go` for other boards.

```
tinygo flash -stack-size=8KB -target pico -tags sx126x -ldflags="-X main.reg=US" ./examples/meshtastic/console
```

### LoRa-E5

```
tinygo flash -stack-size=8KB -target lorae5 -ldflags="-X main.reg=US" ./examples/meshtastic/console
```
