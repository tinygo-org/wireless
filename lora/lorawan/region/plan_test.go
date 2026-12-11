package region

import "testing"

func TestChannelMask(t *testing.T) {
	var m ChannelMask
	m.Set(0, true)
	m.Set(17, true)
	m.Set(71, true)
	if m != (ChannelMask{1, 2, 0, 0, 0x80}) {
		t.Errorf("mask = %x", m)
	}
	if !m.Has(17) || m.Has(16) {
		t.Error("Has() wrong")
	}
	m.Set(17, false)
	if m.Has(17) {
		t.Error("Set(17, false) did not clear")
	}
}

func TestRng(t *testing.T) {
	var r rng
	r.seed()
	if r == 0 {
		t.Fatal("seed() = 0")
	}
	var seen [8]bool
	for range 1000 {
		seen[r.intn(8)] = true
	}
	for i, s := range seen {
		if !s {
			t.Errorf("intn(8) never returned %d", i)
		}
	}
}
