# LoRaWAN

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="../../images/lorawan-white.svg">
  <img src="../../images/lorawan.svg" alt="LoRaWAN logo" height="48">
</picture>

Long Range Wide Area Networking (LoRaWAN). A LoRaWAN 1.0.4 Class A end device that does not allocate on the heap after it joins.

https://en.wikipedia.org/wiki/LoRa#LoRaWAN

## Features

- OTAA join and ABP activation, and resume from a saved session
- Unconfirmed and confirmed uplinks, with downlinks in RX1 and RX2
- MAC commands: LinkCheck, LinkADR, DutyCycle, RXParamSetup, DevStatus, NewChannel, RXTimingSetup, TxParamSetup, DlChannel and DeviceTime
- ADR with ADRACKReq backoff
- Duty cycle limits for the EU868 bands and from DutyCycleReq
- A Block interface for AES, so a board can use its AES accelerator. It has the same methods as meshtastic.Block.

## Regions

- AU915, with sub-bands and the uplink dwell time
- EU868
- US915, with sub-bands
- WW2G4, the worldwide 2.4 GHz region

The channel plans come from RP002-1.0.4 and Semtech LoRa Basics Modem.

## Radios

Uses the LoRa radio types from [tinygo.org/x/drivers/lora](https://pkg.go.dev/tinygo.org/x/drivers/lora), such as the SX126x, SX127x, SX128x and STM32WLx.

## Usage

```go
dev := &lorawan.Device{
	Radio:   radio,
	Plan:    &region.US915Plan{SubBand: 2},
	DevEUI:  devEUI,
	JoinEUI: joinEUI,
	AppKey:  appKey,
	ADR:     true,
}
radio.SetPublicNetwork(true)

for dev.Join() != nil {
	time.Sleep(15 * time.Second)
}

dl, err := dev.Send(1, []byte("hello"))
if dl.Received {
	println("downlink on port", dl.Port)
}
```

Save `dev.DevNonce` and `dev.Session` in flash. The network rejects a join with a DevNonce it has seen, and `Resume` restores a session without a new join.

Send returns `ErrDutyCycle` when the duty cycle does not allow an uplink yet. `DutyCycleWait` says how long to wait. With NbTrans above 1, Send waits for the duty cycle before each repeat, which takes about 2 minutes at SF12 in EU868.

The SX127x driver drops a packet that is still arriving when Rx times out. RX1 listens until RX2 opens, so set `RXTimeout` long enough for a whole downlink in RX2.

## The Things Network

See [TTN.md](TTN.md) to register a device and make its keys with the TTN command line tool.

## Examples

See [examples/lora/lorawan](../../examples/lora/lorawan).
