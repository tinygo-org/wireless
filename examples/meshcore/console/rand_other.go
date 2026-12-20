//go:build !rp2040

package main

import "io"

// random is nil, so the key comes from crypto/rand.
var random io.Reader
