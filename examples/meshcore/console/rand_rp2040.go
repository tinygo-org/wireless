//go:build rp2040

package main

import "machine"

// random reads the ring oscillator, since the RP2040 has no crypto/rand. TinyGo
// marks it as not fit for cryptography, so a key from it may be weak.
var random = rngReader{}

type rngReader struct{}

func (rngReader) Read(b []byte) (int, error) {
	for i := range b {
		v, err := machine.GetRNG()
		if err != nil {
			return i, err
		}
		b[i] = byte(v)
	}
	return len(b), nil
}
