# FSK4

4-level Frequency-Shift Keying (FSK4). Each symbol is 2 bits sent as one of 4 tones. It is used by modes such as WSPR and Horus Binary.

https://en.wikipedia.org/wiki/Frequency-shift_keying

## Usage

```go
modem := fsk4.NewFSK4(radio, 434000000, 270, 10*time.Millisecond)
modem.Configure()
modem.Write(data)
```

Use `WriteSymbols` to send symbols that are already encoded, such as a WSPR message.

The radio must implement the `fsk4.Radio` interface.

## Example

See [examples/fsk4](../examples/fsk4).
