# MeshCore chat

Joins the MeshCore Public channel and prints its messages and the adverts it hears. Direct messages get an echo back. Echoes are not echoed. On the PyBadge the A and B buttons send messages. It sends a flood advert at start and every 3 hours, and a zero hop advert every 15 minutes, so it shows up in the contacts of the MeshCore app.

```
$ tinygo monitor
*** MeshCore chat ***
node 4852b69364572b52efa1b6bb3e6d0abed4f389a1cbfbb60a9bba2cce649caf0e preset USA frequency 910525000
advert from Base Station 1ec77175
Public Base Station: hello mesh
Base Station says: hi TinyGo
```

On the first start the example makes a private key and saves it at the start of the flash after the program, so it keeps the same identity after a restart. That flash area starts where the program ends, so a new build of another size can move it, and then the node makes a new key and contacts see a new node. Save the key again after such an update. On boards without flash support the key is new at each start, and contacts see a new node. The RP2040 has no crypto/rand, so its key comes from the ring oscillator. TinyGo marks that source as not fit for cryptography, see `machine.GetRNG` in `src/machine/machine_rp2040_rng.go`, so the key may be weak. For real use, put a key from a good source, such as one exported from the MeshCore app, in the flash before the first start: the 4 bytes `MCK1` and then the 64 byte key.

MeshCore needs the Unix time. Set it at build time with `-X main.buildTime=$(date +%s)`. The node counts up from there, so after a restart it starts again from the build time. Other nodes ignore its adverts until that passes the last one they heard, so flash it again after a restart if it does not show up.

On the PyBadge, press A to send a message to the Public channel, and B to send a direct message to the last chat node heard, from its advert or a message. The example prints `delivered` when the ACK of the direct message comes back. To notice a press soon it listens in 5 second turns, and the SX127x driver drops a packet that is still arriving at the end of a turn, so now and then a packet is lost. Other boards listen a minute at a time.

Set the preset with `-X main.preset=...` and the name with `-X main.name=...`. The presets are USA, Canada, Australia and the names in `meshcore/preset.go`, such as `"EU/UK (Narrow)"`. An unknown preset stops the example, so it does not send on the wrong band.

## Building

Signing an advert needs more stack than the 2 KB TinyGo gives a goroutine on Cortex-M by default, so build with `-stack-size=8KB`. With the default the program overflows its stack soon after it starts and the board stops answering on USB.

### PyBadge with LoRa FeatherWing (SX127x)

```
tinygo flash -stack-size=8KB -target pybadge -tags featherwing -ldflags="-X main.buildTime=$(date +%s) -X 'main.preset=EU/UK (Narrow)'" ./examples/meshcore/chat
```

The SX128x is a 2.4 GHz radio and the MeshCore presets are sub-GHz, so the example does not build with the `sx128x` tag.

### Pico with SX1262

Change the pins in `examples/lora/lorawan/common/sx126x.go` for other boards.

```
tinygo flash -stack-size=8KB -target pico -tags sx126x -ldflags="-X main.buildTime=$(date +%s)" ./examples/meshcore/chat
```

### LoRa-E5

```
tinygo flash -stack-size=8KB -target lorae5 -ldflags="-X main.buildTime=$(date +%s)" ./examples/meshcore/chat
```

### Simulator

With no radio tags it builds with a radio that does nothing.

```
tinygo flash -stack-size=8KB -target pico ./examples/meshcore/chat
```
