package zcl

import (
	"bytes"
	"testing"
)

func TestHeader(t *testing.T) {
	for _, h := range []Header{
		{Seq: 1, Command: CmdReadAttributes},
		{ClusterSpecific: true, Seq: 2, Command: 0x01},
		{ServerToClient: true, DisableDefaultResponse: true, Seq: 3, Command: CmdReadAttributesRsp},
		{ClusterSpecific: true, ManufacturerSpecific: true, Manufacturer: 0x1234, Seq: 4, Command: 5},
	} {
		b := h.Append(nil)
		var d Header
		if n, err := d.Decode(b); err != nil || n != len(b) || d != h {
			t.Errorf("% x decoded %+v %v", b, d, err)
		}
	}
	h := Header{ServerToClient: true, DisableDefaultResponse: true, Seq: 9, Command: CmdReadAttributesRsp}
	if got := h.Append(nil); !bytes.Equal(got, []byte{0x18, 9, 1}) {
		t.Errorf("got % x", got)
	}
	var d Header
	if _, err := d.Decode([]byte{0x04, 1, 2}); err == nil {
		t.Error("short manufacturer header decoded")
	}
}

func TestReadAttributes(t *testing.T) {
	var c OnOff
	c.Set(true)
	got := AppendReadAttributesRsp(nil, &c, []byte{0x00, 0x00, 0x34, 0x12})
	want := []byte{0x00, 0x00, 0x00, TypeBool, 0x01, 0x34, 0x12, byte(UnsupportedAttribute)}
	if !bytes.Equal(got, want) {
		t.Fatalf("got % x", got)
	}

	b := Basic{ManufacturerName: "TinyGo", ModelID: "light", PowerSource: PowerMains}
	got = AppendReadAttributesRsp(nil, &b, []byte{0x05, 0x00, 0x07, 0x00})
	want = []byte{0x05, 0x00, 0x00, TypeCharString, 5, 'l', 'i', 'g', 'h', 't', 0x07, 0x00, 0x00, TypeEnum8, 0x01}
	if !bytes.Equal(got, want) {
		t.Fatalf("basic got % x", got)
	}
}

func TestOnOff(t *testing.T) {
	var calls []bool
	c := OnOff{OnChange: func(on bool) { calls = append(calls, on) }}
	for _, cmd := range []uint8{0x01, 0x01, 0x02, 0x00, 0x02} {
		if st := c.Command(cmd, nil); st != Success {
			t.Fatalf("command %d: %v", cmd, st)
		}
	}
	if len(calls) != 3 || !calls[0] || calls[1] || !calls[2] || !c.On() {
		t.Fatalf("calls %v on %v", calls, c.On())
	}
	if attr, ok := c.TakeChanged(); !ok || attr != 0 {
		t.Fatal("no change reported")
	}
	if _, ok := c.TakeChanged(); ok {
		t.Fatal("change reported twice")
	}
	if st := c.Command(0x40, nil); st != UnsupClusterCommand {
		t.Fatalf("unknown command %v", st)
	}
	got, st := AppendReport(nil, &c, 0)
	if st != Success || !bytes.Equal(got, []byte{0, 0, TypeBool, 1}) {
		t.Fatalf("report % x %v", got, st)
	}
}

func TestIdentify(t *testing.T) {
	var secs uint16
	c := Identify{OnIdentify: func(s uint16) { secs = s }}
	if st := c.Command(0x00, []byte{0x0a, 0x00}); st != Success || secs != 10 || c.IdentifyTime != 10 {
		t.Fatalf("identify %v %d", st, secs)
	}
	if st := c.Command(0x00, nil); st != InvalidField {
		t.Fatalf("short identify %v", st)
	}
}

func TestConfigureReporting(t *testing.T) {
	p := []byte{
		0x00, 0x00, 0x00, TypeBool, 0x00, 0x00, 0x2c, 0x01,
		0x00, 0x00, 0x00, TypeUint16, 0x01, 0x00, 0x10, 0x0e, 0x05, 0x00,
		0x01, 0x00, 0x00, 0x10, 0x0e,
	}
	var out [4]ReportingConfig
	n, err := DecodeConfigureReporting(p, out[:])
	if err != nil {
		t.Fatal(err)
	}
	want := []ReportingConfig{{0, TypeBool, 0, 300}, {0, TypeUint16, 1, 3600}}
	if n != 2 || out[0] != want[0] || out[1] != want[1] {
		t.Fatalf("got %d %+v", n, out[:n])
	}
	if n, err := DecodeConfigureReporting(p, out[:1]); err != nil || n != 1 || out[0] != want[0] {
		t.Fatalf("short out got %d %v", n, err)
	}
	if _, err := DecodeConfigureReporting(p[:17], out[:]); err == nil {
		t.Fatal("cut reportable change decoded")
	}
}

func TestWriteAttributes(t *testing.T) {
	var c OnOff
	got := AppendWriteAttributesRsp(nil, &c, []byte{0x00, 0x00, TypeBool, 0x01, 0x34, 0x12, TypeCharString, 2, 'h', 'i'})
	want := []byte{byte(ReadOnly), 0x00, 0x00, byte(UnsupportedAttribute), 0x34, 0x12}
	if !bytes.Equal(got, want) {
		t.Fatalf("got % x", got)
	}
}

func TestValueLen(t *testing.T) {
	for _, tt := range []struct {
		typ  uint8
		v    []byte
		want int
	}{
		{TypeBool, nil, 1},
		{0x08, nil, 1},
		{0x0f, nil, 8},
		{0x1f, nil, 8},
		{TypeUint8, nil, 1},
		{0x27, nil, 8},
		{0x2b, nil, 4},
		{TypeEnum8, nil, 1},
		{0x31, nil, 2},
		{0x39, nil, 4},
		{TypeCharString, []byte{3}, 4},
		{TypeCharString, []byte{0xff}, 1},
		{TypeCharString, nil, -1},
	} {
		if got := ValueLen(tt.typ, tt.v); got != tt.want {
			t.Errorf("ValueLen(%#x) = %d, want %d", tt.typ, got, tt.want)
		}
	}
}
