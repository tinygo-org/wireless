package meshtastic

import (
	"bytes"
	"encoding/hex"
	"testing"
)

// The vectors come from protowire in google.golang.org/protobuf with the field
// numbers of mesh.proto.

func TestData(t *testing.T) {
	d := Data{Port: PortText, Payload: []byte("hi"), WantResponse: true,
		Dest: 0x11223344, RequestID: 7, Bitfield: BitOKToMQTT | BitWantResponse}
	check(t, d.Append(nil), "0801120268691801254433221135070000004803")
	var got Data
	if err := got.Decode(d.Append(nil)); err != nil {
		t.Fatal(err)
	}
	if got.Port != d.Port || !bytes.Equal(got.Payload, d.Payload) || !got.WantResponse ||
		got.Dest != d.Dest || got.RequestID != d.RequestID || got.Bitfield != d.Bitfield {
		t.Errorf("got %+v", got)
	}

	d = Data{Source: 1, ReplyID: 2, Emoji: 3}
	if err := got.Decode(d.Append(nil)); err != nil || got.Source != 1 || got.ReplyID != 2 || got.Emoji != 3 {
		t.Errorf("got %+v %v", got, err)
	}

	// Want response from the bitfield alone.
	if err := got.Decode([]byte{0x48, 0x02}); err != nil || !got.WantResponse {
		t.Errorf("got %+v %v", got, err)
	}
}

func TestUser(t *testing.T) {
	u := User{ID: NodeID(0x11223344), LongName: "TinyGo", ShortName: "TG",
		Hardware: HardwarePrivate, Role: RoleClientMute}
	check(t, u.Append(nil), "0a09213131323233333434120654696e79476f1a02544728ff013801")
	var got User
	if err := got.Decode(u.Append(nil)); err != nil {
		t.Fatal(err)
	}
	if got.ID != u.ID || got.LongName != u.LongName || got.ShortName != u.ShortName ||
		got.Hardware != u.Hardware || got.Role != u.Role {
		t.Errorf("got %+v", got)
	}
	u = User{IsLicensed: true, PublicKey: []byte{1, 2}}
	if err := got.Decode(u.Append(nil)); err != nil || !got.IsLicensed || len(got.PublicKey) != 2 {
		t.Errorf("got %+v %v", got, err)
	}
	if NodeID(0xa0b) != "!00000a0b" {
		t.Error(NodeID(0xa0b))
	}
}

func TestPosition(t *testing.T) {
	p := Position{Latitude: 374221234, Longitude: -1220854321, Altitude: -12,
		Time: 1765000000, PrecisionBits: 32}
	check(t, p.Append(nil), "0db2294e1615cf3d3bb718f4ffffffffffffffff012540c33369b80120")
	var got Position
	if err := got.Decode(p.Append(nil)); err != nil {
		t.Fatal(err)
	}
	if got != p {
		t.Errorf("got %+v want %+v", got, p)
	}
	// Zero latitude and longitude are still sent.
	p = Position{}
	check(t, p.Append(nil), "0d0000000015"+"00000000")
}

func TestRouting(t *testing.T) {
	r := Routing{}
	check(t, r.Append(nil), "1800")
	r = Routing{Error: RoutingNoRoute}
	var got Routing
	// A route_request field before the error is skipped.
	b := append([]byte{0x0a, 0x00}, r.Append(nil)...)
	if err := got.Decode(b); err != nil || got.Error != RoutingNoRoute {
		t.Errorf("got %+v %v", got, err)
	}
}

func TestProtobufErrors(t *testing.T) {
	var d Data
	for _, b := range []string{
		"08",       // truncated varint
		"00",       // field 0
		"1205",     // bytes longer than the message
		"0d0102",   // short fixed32
		"0901",     // short fixed64
		"0b",       // group
		"88808001", // field above 255
	} {
		in, _ := hex.DecodeString(b)
		if err := d.Decode(in); err != ErrProtobuf {
			t.Errorf("%s: got %v want ErrProtobuf", b, err)
		}
	}
	// A fixed64 and a long varint are skipped.
	in, _ := hex.DecodeString("51010203040506070868ffffffffffffffffff01")
	if err := d.Decode(in); err != nil {
		t.Errorf("got %v", err)
	}
}

func check(t *testing.T, got []byte, want string) {
	t.Helper()
	if h := hex.EncodeToString(got); h != want {
		t.Errorf("got %s want %s", h, want)
	}
}
