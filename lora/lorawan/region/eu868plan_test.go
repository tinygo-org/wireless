package region

import (
	"testing"

	"tinygo.org/x/drivers/lora"
)

func newEU868(t testing.TB) *EU868Plan {
	p := &EU868Plan{}
	p.Reset()
	return p
}

var _ Plan = (*EU868Plan)(nil)

func TestEU868DataRates(t *testing.T) {
	p := newEU868(t)
	dr, ok := p.DataRate(0)
	if !ok || dr.SpreadingFactor != lora.SpreadingFactor12 || dr.Bandwidth != lora.Bandwidth_125_0 || dr.CodingRate != lora.CodingRate4_5 {
		t.Errorf("DataRate(0) = %+v, %v", dr, ok)
	}
	dr, ok = p.DataRate(6)
	if !ok || dr.SpreadingFactor != lora.SpreadingFactor7 || dr.Bandwidth != lora.Bandwidth_250_0 {
		t.Errorf("DataRate(6) = %+v, %v", dr, ok)
	}
	if _, ok := p.DataRate(7); ok {
		t.Error("DataRate(7) ok, want FSK unsupported")
	}
	if !p.DownlinkDataRate(0) || !p.DownlinkDataRate(6) || p.DownlinkDataRate(7) {
		t.Error("DownlinkDataRate() wrong")
	}
	if p.MaxPayload(0) != 59 || p.MaxPayload(3) != 123 || p.MaxPayload(5) != 250 || p.MaxPayload(7) != 0 {
		t.Error("MaxPayload() wrong")
	}
	if f, ok := p.TxPower(0); !ok || f != 16 {
		t.Errorf("TxPower(0) = %d", f)
	}
	if f, ok := p.TxPower(7); !ok || f != 2 {
		t.Errorf("TxPower(7) = %d", f)
	}
	if _, ok := p.TxPower(8); ok {
		t.Error("TxPower(8) ok")
	}
}

func TestEU868Channels(t *testing.T) {
	p := newEU868(t)
	seen := map[uint32]bool{}
	for range 200 {
		f, ok := p.UplinkChannel(5)
		if !ok {
			t.Fatal("UplinkChannel(5) not ok")
		}
		seen[f] = true
	}
	if len(seen) != 3 || !seen[868100000] || !seen[868300000] || !seen[868500000] {
		t.Errorf("channels = %v", seen)
	}
	if _, ok := p.UplinkChannel(6); ok {
		t.Error("UplinkChannel(6) ok, default channels go to DR5")
	}
	f, dr := p.JoinChannel(0)
	if f < 868100000 || f > 868500000 || dr != 5 {
		t.Errorf("JoinChannel(0) = %d, %d", f, dr)
	}
	if _, dr := p.JoinChannel(5); dr != 0 {
		t.Errorf("JoinChannel(5) dr = %d", dr)
	}
	if n := testing.AllocsPerRun(10, func() { p.UplinkChannel(3) }); n != 0 {
		t.Errorf("allocs = %v, want 0", n)
	}
}

func TestEU868RX(t *testing.T) {
	p := newEU868(t)
	if f, dr := p.RX1(868300000, 5, 2); f != 868300000 || dr != 3 {
		t.Errorf("RX1() = %d, %d", f, dr)
	}
	if _, dr := p.RX1(868300000, 1, 3); dr != 0 {
		t.Errorf("RX1() dr = %d, want 0", dr)
	}
	if f, dr := p.RX2(); f != 869525000 || dr != 0 {
		t.Errorf("RX2() = %d, %d", f, dr)
	}
	if freqOK, exists := p.DlChannel(1, 8695250); !freqOK || !exists {
		t.Errorf("DlChannel() = %v, %v", freqOK, exists)
	}
	if f, _ := p.RX1(868300000, 5, 0); f != 869525000 {
		t.Errorf("RX1() with DlChannel = %d", f)
	}
	if _, exists := p.DlChannel(9, 8695250); exists {
		t.Error("DlChannel() on undefined channel exists")
	}

	// Channel 3 shares the frequency of channel 0 but not its DlChannel.
	p.NewChannel(3, 8681000, 0, 5)
	p.DlChannel(0, 8695250)
	p.SetMask(&ChannelMask{1 << 3})
	if f, _ := p.UplinkChannel(5); f != 868100000 {
		t.Fatalf("UplinkChannel() = %d", f)
	}
	if f, _ := p.RX1(868100000, 5, 0); f != 868100000 {
		t.Errorf("RX1() on channel 3 = %d, want 868100000", f)
	}
}

func TestEU868CFList(t *testing.T) {
	p := newEU868(t)
	// 867.1, 867.3, 867.5, 867.7 and 867.9 MHz, as used by The Things Network.
	cf := [16]byte{0x18, 0x4f, 0x84, 0xe8, 0x56, 0x84, 0xb8, 0x5e, 0x84, 0x88, 0x66, 0x84, 0x58, 0x6e, 0x84, 0}
	p.ApplyCFList(&cf)
	if m := p.Mask(); m[0] != 0xff {
		t.Errorf("mask = %x, want ff", m[0])
	}
	if p.ch[3].freq != 867100000 || p.ch[7].freq != 867900000 {
		t.Errorf("channels = %+v", p.ch)
	}
	cf[15] = 1
	p.Reset()
	p.ApplyCFList(&cf)
	if m := p.Mask(); m[0] != 7 {
		t.Error("type 1 CFList applied")
	}
}

func TestEU868ChMask(t *testing.T) {
	p := newEU868(t)
	var m ChannelMask
	if !p.ApplyChMask(&m, 0, 0x0003) || m[0] != 3 {
		t.Errorf("ApplyChMask(0) = %x", m)
	}
	if maskOK, drOK := p.CheckMask(&m, 5); !maskOK || !drOK {
		t.Errorf("CheckMask() = %v, %v", maskOK, drOK)
	}
	if _, drOK := p.CheckMask(&m, 6); drOK {
		t.Error("CheckMask(DR6) ok")
	}
	p.ApplyChMask(&m, 0, 0x0010)
	if maskOK, _ := p.CheckMask(&m, 0); maskOK {
		t.Error("undefined channel mask ok")
	}
	p.ApplyChMask(&m, 0, 0)
	if maskOK, _ := p.CheckMask(&m, 0); maskOK {
		t.Error("empty mask ok")
	}
	if p.ApplyChMask(&m, 5, 0) {
		t.Error("ChMaskCntl 5 ok")
	}
	p.ApplyChMask(&m, 6, 0)
	if m[0] != 7 {
		t.Errorf("ChMaskCntl 6 = %x", m)
	}
	m = ChannelMask{1}
	p.SetMask(&m)
	if f, _ := p.UplinkChannel(0); f != 868100000 {
		t.Errorf("UplinkChannel() = %d", f)
	}
	p.DefaultChannels()
	if p.Mask()[0] != 7 {
		t.Error("DefaultChannels() did not enable defaults")
	}
}

func TestEU868NewChannel(t *testing.T) {
	p := newEU868(t)
	if f, d := p.NewChannel(1, 8671000, 0, 5); f || d {
		t.Error("NewChannel() changed a default channel")
	}
	if f, d := p.NewChannel(3, 8671000, 0, 5); !f || !d || !p.mask.Has(3) {
		t.Error("NewChannel(3) failed")
	}
	if f, d := p.NewChannel(4, 9000000, 0, 5); f || !d {
		t.Errorf("NewChannel() out of band = %v, %v", f, d)
	}
	if f, d := p.NewChannel(4, 8671000, 5, 2); !f || d {
		t.Errorf("NewChannel() bad DR = %v, %v", f, d)
	}
	if f, d := p.NewChannel(3, 0, 5, 2); !f || d || !p.mask.Has(3) {
		t.Errorf("NewChannel() remove with bad DR = %v, %v", f, d)
	}
	if f, d := p.NewChannel(3, 0, 0, 0); !f || !d || p.mask.Has(3) {
		t.Error("NewChannel() did not remove channel 3")
	}
	if p.TxParamSetup(0) {
		t.Error("TxParamSetup() ok")
	}
}

func TestEU868Band(t *testing.T) {
	p := newEU868(t)
	for _, tt := range []struct {
		freq    uint32
		band    int
		divisor uint16
	}{
		{868100000, 2, 100},
		{867100000, 1, 100},
		{869525000, 4, 10},
		{864000000, 0, 1000},
		{868650000, 0, 0},
	} {
		if b, d := p.Band(tt.freq); b != tt.band || d != tt.divisor {
			t.Errorf("Band(%d) = %d, %d", tt.freq, b, d)
		}
	}
	us := &US915Plan{}
	if _, d := us.Band(902300000); d != 0 {
		t.Error("US915 has a duty cycle")
	}
}
