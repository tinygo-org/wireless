//go:build sx128x

package main

// The SX128x is a 2.4 GHz radio and the MeshCore presets are sub-GHz, so stop
// the build with an undefined name that says why.
var _ = sx128xIsNotSubGHz
