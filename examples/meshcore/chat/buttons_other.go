//go:build !pybadge

package main

import "time"

// listen is long since the SX127x driver drops a packet that is still arriving
// when Rx times out.
const listen = time.Minute

// startButtons returns nil, since this board has no buttons to read.
func startButtons() <-chan uint8 { return nil }

const (
	buttonChannel = 1
	buttonDirect  = 2
)
