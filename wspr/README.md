# WSPR

Weak Signal Propagation Reporter (WSPR). Encodes a callsign, Maidenhead grid locator and power into the 162 symbols of a WSPR message.

https://en.wikipedia.org/wiki/WSPR_(amateur_radio_software)

## Usage

```go
msg, err := wspr.NewMessage("K1ABC", "FN42", 37)
if err != nil {
	return err
}
n, err := msg.WriteSymbols(data)
```

Send the symbols with an FSK4 modem. Use `Maidenhead` to get a grid locator from a latitude and longitude.

## Example

See [examples/wspr](../examples/wspr).
