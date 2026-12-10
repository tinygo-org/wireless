# Morse

Morse code, sent as on and off keying of a carrier.

https://en.wikipedia.org/wiki/Morse_code#Amateur_radio

## Usage

```go
modem := morse.NewMorse(radio, 7030000, 20)
modem.Configure()
modem.Write("CQ CQ DE K1ABC")
```

The speed is in words per minute. The radio must implement the `morse.Radio` interface.

## Example

See [examples/morse](../examples/morse).
