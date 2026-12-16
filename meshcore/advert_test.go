package meshcore

import (
	"bytes"
	"testing"
)

func TestAppDataRoundTrip(t *testing.T) {
	for _, a := range []Advert{
		{Type: NodeChat, Name: []byte("TinyGo")},
		{Type: NodeRepeater, HasLocation: true, Lat: 52370216, Lon: -4895168, Name: []byte("Rpt")},
		{Type: NodeSensor},
	} {
		b := a.appendAppData(nil, string(a.Name))
		var got Advert
		if err := got.decodeAppData(b); err != nil {
			t.Fatal(err)
		}
		if got.Type != a.Type || got.HasLocation != a.HasLocation || got.Lat != a.Lat || got.Lon != a.Lon || !bytes.Equal(got.Name, a.Name) {
			t.Errorf("got %+v, want %+v", got, a)
		}
	}
}

func TestAppDataLayout(t *testing.T) {
	a := Advert{Type: NodeChat, HasLocation: true, Lat: 1, Lon: -1}
	want := []byte{0x91, 1, 0, 0, 0, 0xff, 0xff, 0xff, 0xff, 'a', 'b'}
	if got := a.appendAppData(nil, "ab"); !bytes.Equal(got, want) {
		t.Errorf("got %x, want %x", got, want)
	}
}

func TestAppDataNameCut(t *testing.T) {
	// 30 bytes then a 3 byte rune does not fit in 31 bytes, so the rune is dropped.
	name := append(bytes.Repeat([]byte{'x'}, 30), "€"...)
	a := Advert{Type: NodeChat}
	b := a.appendAppData(nil, string(name))
	if len(b) != 31 || !bytes.Equal(b[1:], name[:30]) {
		t.Errorf("got %q", b)
	}
}

func TestAppDataFeatures(t *testing.T) {
	var a Advert
	if err := a.decodeAppData([]byte{0x80 | 0x20 | 0x40 | 1, 9, 9, 9, 9, 'n'}); err != nil || string(a.Name) != "n" {
		t.Errorf("%v %q", err, a.Name)
	}
	for _, b := range [][]byte{nil, {0x10, 1, 2}, {0x20 | 0x40, 1}} {
		if a.decodeAppData(b) == nil {
			t.Errorf("decoded %x", b)
		}
	}
}

func TestAdvertSignature(t *testing.T) {
	var id identity
	if err := id.init(&testPriv); err != nil {
		t.Fatal(err)
	}
	a := Advert{PublicKey: id.pub, Timestamp: 1700000000, Type: NodeChat}
	appData := a.appendAppData(nil, "TinyGo")
	var sig [SignatureSize]byte
	if err := id.sign(&sig, signedMessage(nil, &a.PublicKey, a.Timestamp, appData)); err != nil {
		t.Fatal(err)
	}
	payload := signedMessage(nil, &a.PublicKey, a.Timestamp, nil)
	payload = append(payload, sig[:]...)
	payload = append(payload, appData...)

	var got Advert
	gotSig, gotApp, err := parseAdvert(&got, payload)
	if err != nil {
		t.Fatal(err)
	}
	if got.PublicKey != a.PublicKey || got.Timestamp != a.Timestamp || string(got.Name) != "TinyGo" {
		t.Errorf("got %+v", got)
	}
	msg := signedMessage(nil, &got.PublicKey, got.Timestamp, gotApp)
	if !id.verify(got.PublicKey[:], msg, gotSig) {
		t.Error("signature rejected")
	}
	payload[len(payload)-1] ^= 1
	parseAdvert(&got, payload)
	if id.verify(got.PublicKey[:], signedMessage(nil, &got.PublicKey, got.Timestamp, payload[advertHeaderLen:]), gotSig) {
		t.Error("accepted a changed name")
	}
	if _, _, err := parseAdvert(&got, payload[:advertHeaderLen-1]); err == nil {
		t.Error("parsed a short advert")
	}
}

// TestAdvertCapture checks an advert received on air, from the README of
// https://github.com/michaelhart/meshcore-decoder
func TestAdvertCapture(t *testing.T) {
	var p Packet
	err := p.Parse(unhex("11007E7662676F7F0850A8A355BAAFBFC1EB7B4174C340442D7D7161C9474A2C94006CE7CF682E58408DD8FCC51906ECA98EBF94A037886BDADE7ECD09FD92B839491DF3809C9454F5286D1D3370AC31A34593D569E9A042A3B41FD331DFFB7E18599CE1E60992A076D50238C5B8F85757375354522F50756765744D65736820436F75676172"))
	if err != nil || p.Type != PayloadAdvert || p.Route != RouteFlood {
		t.Fatalf("%v %+v", err, p)
	}
	var a Advert
	sig, appData, err := parseAdvert(&a, p.Payload)
	if err != nil {
		t.Fatal(err)
	}
	if a.Timestamp != 1758455660 || a.Type != NodeRepeater || string(a.Name) != "WW7STR/PugetMesh Cougar" ||
		!a.HasLocation || a.Lat != 47543968 || a.Lon != -122108616 {
		t.Errorf("got %+v", a)
	}
	var id identity
	if !id.verify(a.PublicKey[:], signedMessage(nil, &a.PublicKey, a.Timestamp, appData), sig) {
		t.Error("signature rejected")
	}
}
