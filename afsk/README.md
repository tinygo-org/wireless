# AFSK

Audio Frequency-Shift Keying (AFSK). Sends audio tones on a radio that can transmit a carrier at a set frequency.

https://notblackmagic.com/bitsnpieces/afsk/

## Usage

```go
modem := afsk.NewAFSK(radio)
modem.Tone(1200)
modem.Standby()
```

The radio must implement the `afsk.Radio` interface.

## Example

See [examples/afsk](../examples/afsk).
