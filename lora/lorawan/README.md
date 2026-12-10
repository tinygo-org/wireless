# LoRaWAN

Long Range Wide Area Networking (LoRaWAN). Joins a network with OTAA and sends uplink messages.

https://en.wikipedia.org/wiki/LoRa#LoRaWAN

## Regions

- AU915
- EU868
- US915
- WW2G4, the worldwide 2.4 GHz region

## Radios

Uses the LoRa radio types from [tinygo.org/x/drivers/lora](https://pkg.go.dev/tinygo.org/x/drivers/lora), such as the SX126x, SX127x, SX128x and STM32WLx.

## Usage

```go
lorawan.UseRadio(radio)
lorawan.UseRegionSettings(region.EU868())

session := &lorawan.Session{}
otaa := &lorawan.Otaa{}
otaa.SetAppEUI(appEUI)
otaa.SetDevEUI(devEUI)
otaa.SetAppKey(appKey)

if err := lorawan.Join(otaa, session); err != nil {
	return err
}
lorawan.SendUplink([]byte("hello"), session)
```

## Examples

See [examples/lora/lorawan](../../examples/lora/lorawan).
