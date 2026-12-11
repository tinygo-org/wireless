# Meshtastic chat

Joins the default LongFast channel and prints text messages. Direct messages get an echo back, sent as a reply. Replies are not echoed. It sends its NodeInfo at start and every 15 minutes, so it shows up in the node list of other Meshtastic devices.

```
$ tinygo monitor
*** Meshtastic chat ***
node !1a2b3c4d region US frequency 906875000
node !a1b2c3d4 is Base Station
!a1b2c3d4 says: hello
```

Direct messages use PKI. On the first start the example makes a private key and saves it at the start of the flash after the program, so it keeps the same key after a restart or a new flash. It answers direct messages from nodes whose NodeInfo it has heard.

On the ESP32 there is no flash support, so the key is new at each start. Other nodes keep the first key they see, so direct messages stop after a restart. The RP2040 has no crypto/rand, so it has no key and no direct messages.

The node number comes from the chip ID, so it stays the same after a restart. On chips without `machine.DeviceID`, such as the ESP32-S3, it is random at each start.

Set the region with `-ldflags="-X main.reg=EU_868"` and the name with `-X main.name=...`. The region names are the ones from the Meshtastic app, such as US, EU_868, EU_433, ANZ and LORA_24.

## Building

### PyBadge with LoRa FeatherWing (SX127x)

```
tinygo flash -target pybadge -tags featherwing -ldflags="-X main.reg=EU_868" ./examples/meshtastic/chat
```

### Pico with SX1262

Change the pins in `examples/lora/lorawan/common/sx126x.go` for other boards.

```
tinygo flash -target pico -tags sx126x -ldflags="-X main.reg=US" ./examples/meshtastic/chat
```

### LoRa-E5

```
tinygo flash -target lorae5 -ldflags="-X main.reg=US" ./examples/meshtastic/chat
```

### LilyGo T3-S3 with SX1280

```
tinygo flash -target esp32s3-generic -tags sx128x -ldflags="-X main.reg=LORA_24" ./examples/meshtastic/chat
```

### Simulator

With no radio tags it builds with a radio that does nothing.

```
tinygo flash -target pico ./examples/meshtastic/chat
```
