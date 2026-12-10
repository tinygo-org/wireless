package zdo

import (
	"bytes"
	"testing"
)

func TestDeviceAnnounce(t *testing.T) {
	got := AppendDeviceAnnounce(nil, 1, 0x1234, 0x1122334455667788, 0x8c)
	want := []byte{0x01, 0x34, 0x12, 0x88, 0x77, 0x66, 0x55, 0x44, 0x33, 0x22, 0x11, 0x8c}
	if !bytes.Equal(got, want) {
		t.Fatalf("got % x", got)
	}
}

func TestNodeDescRsp(t *testing.T) {
	d := NodeDescriptor{LogicalType: EndDevice, Capability: 0x8c, Manufacturer: 0x1234, MaxBuffer: 0x52, MaxTransfer: 0x52}
	got := AppendNodeDescRsp(nil, 5, 0xabcd, &d)
	want := []byte{0x05, 0x00, 0xcd, 0xab, 0x02, 0x40, 0x8c, 0x34, 0x12, 0x52, 0x52, 0x00, 0x00, 0x2c, 0x52, 0x00, 0x00}
	if !bytes.Equal(got, want) {
		t.Fatalf("got % x", got)
	}
}

func TestSimpleDesc(t *testing.T) {
	d := SimpleDescriptor{Endpoint: 1, Profile: 0x0104, DeviceID: 0x0100, DeviceVersion: 1,
		InClusters: []uint16{0x0000, 0x0006}, OutClusters: []uint16{0x0019}}
	got := AppendSimpleDescRsp(nil, 2, 0xabcd, &d)
	want := []byte{0x02, 0x00, 0xcd, 0xab, 14, 0x01, 0x04, 0x01, 0x00, 0x01, 0x01,
		0x02, 0x00, 0x00, 0x06, 0x00, 0x01, 0x19, 0x00}
	if !bytes.Equal(got, want) {
		t.Fatalf("got % x", got)
	}
	if got := AppendSimpleDescRsp(nil, 2, 0xabcd, nil); !bytes.Equal(got, []byte{2, NotActive, 0xcd, 0xab, 0}) {
		t.Fatalf("not found got % x", got)
	}
	if !d.Matches(0x0104, []byte{0x06, 0x00}, nil) || !d.Matches(0x0104, nil, []byte{0x19, 0x00}) ||
		d.Matches(0x0104, []byte{0x08, 0x00}, nil) || d.Matches(0xc05e, []byte{0x06, 0x00}, nil) {
		t.Fatal("match descriptor")
	}
}

func TestBindRequest(t *testing.T) {
	p := []byte{0x88, 0x77, 0x66, 0x55, 0x44, 0x33, 0x22, 0x11, 0x01, 0x06, 0x00, AddrExt,
		0x08, 0x07, 0x06, 0x05, 0x04, 0x03, 0x02, 0x01, 0x01}
	var r BindRequest
	if err := r.Decode(p); err != nil {
		t.Fatal(err)
	}
	want := BindRequest{SrcIEEE: 0x1122334455667788, SrcEndpoint: 1, Cluster: 6, DstMode: AddrExt, DstIEEE: 0x0102030405060708, DstEndpoint: 1}
	if r != want {
		t.Fatalf("decoded %+v", r)
	}
	if err := r.Decode(p[:20]); err == nil {
		t.Fatal("short request decoded")
	}
	g := append(p[:11:11], AddrGroup, 0x34, 0x12)
	if err := r.Decode(g); err != nil || r.DstGroup != 0x1234 {
		t.Fatalf("group decoded %+v %v", r, err)
	}
}

func TestOtherResponses(t *testing.T) {
	if got := AppendEndpointsRsp(nil, 1, 0x1234, []uint8{1, 2}); !bytes.Equal(got, []byte{1, 0, 0x34, 0x12, 2, 1, 2}) {
		t.Errorf("endpoints % x", got)
	}
	if got := AppendIEEEAddrRsp(nil, 1, 0x0102030405060708, 0x1234); !bytes.Equal(got, []byte{1, 0, 8, 7, 6, 5, 4, 3, 2, 1, 0x34, 0x12}) {
		t.Errorf("IEEE address % x", got)
	}
	if got := AppendPowerDescRsp(nil, 1, 0x1234); !bytes.Equal(got, []byte{1, 0, 0x34, 0x12, 0x10, 0xc1}) {
		t.Errorf("power % x", got)
	}
}
