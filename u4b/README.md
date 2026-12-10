# U4B

Telemetry sent over WSPR using the U4B format. Altitude, temperature, voltage and speed are encoded into the callsign, grid and power fields of a WSPR message.

https://qrp-labs.com/u4b/u4bdecoding.html

https://traquito.github.io/pro/telemetry/

## Usage

```go
msg, err := u4b.NewMessage("Q1", "FN", 12000, -20, 3300, 40)
if err != nil {
	return err
}
n, err := msg.WriteSymbols(data)
```

The result is a `wspr.Message`. Send its symbols with an FSK4 modem.
