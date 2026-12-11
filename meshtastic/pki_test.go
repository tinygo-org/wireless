package meshtastic

import (
	"bytes"
	"crypto/aes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"testing"
	"time"
)

// The vectors come from X25519, SHA256 and AESCCM(tag_length=8) in the Python
// cryptography package, with the nonce struct.pack('<IIIB', id, extra, from, 0).
var (
	privA = keyFrom(1)
	privB = keyFrom(33)
	pubA  = unhex("07a37cbc142093c8b755dc1b10e86cb426374ad16aa853ed0bdfc0b2b86d1c7c")
	pubB  = unhex("5869aff450549732cbaaed5e5df9b30a6da31cb0e5742bad5ad4a1a768f1a67b")
)

const (
	nodeA = 0x11223344
	nodeB = 0x55667788
)

func keyFrom(start byte) *[KeySize]byte {
	var k [KeySize]byte
	for i := range k {
		k[i] = start + byte(i)
	}
	return &k
}

func unhex(s string) []byte {
	b, err := hex.DecodeString(s)
	if err != nil {
		panic(err)
	}
	return b
}

func TestPKISeal(t *testing.T) {
	var p pki
	if err := p.init(privA, &SoftBlock{}); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(p.pub[:], pubA) {
		t.Fatalf("public key %x", p.pub)
	}
	if err := p.add(nodeB, pubB); err != nil {
		t.Fatal(err)
	}
	e := p.find(nodeB)
	if got := hex.EncodeToString(e.shared[:]); got != "55e832a7ed7d0f03b46e908d9cca795de2d2bf140fd80308e85a06069ae2b7a4" {
		t.Errorf("shared key %s", got)
	}
	b := make([]byte, 6, 6+pkiOverhead)
	copy(b, unhex("080112026869"))
	b, err := p.seal(e, nodeA, 0x01020304, 0xaabbccdd, b)
	if err != nil {
		t.Fatal(err)
	}
	if got := hex.EncodeToString(b); got != "287b03fb1402b416dcfc835a6cbeddccbbaa" {
		t.Errorf("got %s", got)
	}

	// B opens it with the key of A.
	var q pki
	q.init(privB, &SoftBlock{})
	q.add(nodeA, pubA)
	plain, ok := q.open(q.find(nodeA), nodeA, 0x01020304, b)
	if !ok || hex.EncodeToString(plain) != "080112026869" {
		t.Errorf("open %v %x", ok, plain)
	}
	if _, ok := q.open(q.find(nodeA), nodeA, 0x01020304, b[:pkiOverhead]); ok {
		t.Error("opened a short payload")
	}

	// A key that does not load fails both ways.
	p.block, q.block = badBlock{}, badBlock{}
	if _, err := p.seal(e, nodeA, 1, 2, make([]byte, 6, 6+pkiOverhead)); err != errBadKey {
		t.Errorf("seal got %v", err)
	}
	if _, ok := q.open(q.find(nodeA), nodeA, 0x01020304, b); ok {
		t.Error("opened with a bad key")
	}
}

var errBadKey = errors.New("bad key")

type badBlock struct{}

func (badBlock) SetKey(key []byte) error               { return errBadKey }
func (badBlock) Encrypt(dst, src *[aes.BlockSize]byte) {}

func TestPKIPeers(t *testing.T) {
	var p pki
	p.init(privA, &SoftBlock{})
	if err := p.add(nodeB, pubB[:5]); err != ErrPublicKeyLen {
		t.Errorf("got %v", err)
	}
	if err := p.add(nodeB, pubA); err != ErrPublicKey {
		t.Errorf("own key: got %v", err)
	}
	if err := p.add(nodeB, make([]byte, KeySize)); err == nil {
		t.Error("low order key")
	}
	p.add(nodeB, pubB)
	if err := p.add(nodeB, pubB); err != nil {
		t.Errorf("same key: got %v", err)
	}
	other := bytes.Clone(pubB)
	other[0] ^= 1
	if err := p.add(nodeB, other); err != ErrPublicKey {
		t.Errorf("new key: got %v", err)
	}
	// A full table replaces the oldest peer.
	for i := range uint32(maxPeers) {
		p.add(100+i, pubB)
	}
	if p.find(nodeB) != nil || p.find(100) == nil || p.n != maxPeers {
		t.Error("oldest peer not replaced")
	}
}

func TestUsesPKI(t *testing.T) {
	for _, port := range []PortNum{PortNodeInfo, PortRouting, PortPosition, PortTraceroute} {
		if usesPKI(nodeB, port) {
			t.Errorf("port %d", port)
		}
	}
	if !usesPKI(nodeB, PortText) || usesPKI(Broadcast, PortText) {
		t.Error("text")
	}
}

// pkiPair returns nodes A and B with keys on the same channel.
func pkiPair(t *testing.T) (a, b *Node, ra, rb *fakeRadio) {
	t.Helper()
	ra, rb = &fakeRadio{}, &fakeRadio{}
	// Each node uses one Block for the channel and PKI, like a single hardware AES.
	ba, bb := &SoftBlock{}, &SoftBlock{}
	cha, _ := NewChannelBlock("LongFast", DefaultPSK, ba)
	chb, _ := NewChannelBlock("LongFast", DefaultPSK, bb)
	var err error
	if a, err = New(ra, Config{NodeNum: nodeA, PrivateKey: privA, Channel: cha, PKIBlock: ba}); err != nil {
		t.Fatal(err)
	}
	if b, err = New(rb, Config{NodeNum: nodeB, PrivateKey: privB, Channel: chb, PKIBlock: bb}); err != nil {
		t.Fatal(err)
	}
	return a, b, ra, rb
}

func TestPKIDirectMessage(t *testing.T) {
	a, b, ra, rb := pkiPair(t)
	if !bytes.Equal(a.PublicKey(), pubA) {
		t.Fatalf("public key %x", a.PublicKey())
	}
	if _, err := a.SendText(nodeB, "hi"); err != ErrNoPublicKey {
		t.Errorf("got %v", err)
	}

	// Each learns the key of the other from NodeInfo.
	a.SendNodeInfo(Broadcast, false)
	b.SendNodeInfo(Broadcast, false)
	rb.rx, ra.rx = ra.tx, rb.tx
	ra.tx, rb.tx = nil, nil
	a.Process(time.Millisecond)
	b.Process(time.Millisecond)

	var got string
	var gotPKI bool
	b.Handle(PortText, func(h *Header, d *Data) {
		got, gotPKI = string(d.Payload), h.PKI
	})
	rb.tx = nil
	if _, err := a.SendText(nodeB, "secret"); err != nil {
		t.Fatal(err)
	}
	h, _ := ParseHeader(ra.tx[0])
	plain := Data{Port: PortText, Payload: []byte("secret")}
	if h.Channel != 0 || len(ra.tx[0]) != HeaderLen+len(plain.Append(nil))+pkiOverhead {
		t.Errorf("header %+v len %d", h, len(ra.tx[0]))
	}
	if bytes.Contains(ra.tx[0], []byte("secret")) {
		t.Error("plaintext on air")
	}
	rb.rx = ra.tx[:1]
	b.Process(time.Millisecond)
	if got != "secret" || !gotPKI {
		t.Errorf("got %q pki %v", got, gotPKI)
	}
	// The ack goes on the channel.
	ah, ad := decode(t, rb.tx[0])
	if ah.To != nodeA || ad.Port != PortRouting || ad.RequestID != h.ID {
		t.Errorf("ack %+v %+v", ah, ad)
	}

	// A changed payload fails the tag and is not handled.
	got = ""
	a.SendText(nodeB, "again")
	bad := bytes.Clone(ra.tx[len(ra.tx)-1])
	bad[HeaderLen] ^= 1
	rb.rx = [][]byte{bad}
	b.Process(time.Millisecond)
	if got != "" {
		t.Errorf("got %q", got)
	}

	// Broadcasts and positions stay on the channel.
	a.SendText(Broadcast, "all")
	a.SendPosition(&Position{Latitude: 1})
	for _, pkt := range ra.tx[len(ra.tx)-2:] {
		if h, _ := ParseHeader(pkt); h.Channel != 8 {
			t.Errorf("channel %d", h.Channel)
		}
	}
	if _, d := decode(t, ra.tx[len(ra.tx)-2]); string(d.Payload) != "all" {
		t.Errorf("broadcast %q", d.Payload)
	}
}

func TestPKINodeInfoKeyChange(t *testing.T) {
	a, b, ra, rb := pkiPair(t)
	b.SendNodeInfo(Broadcast, false)
	ra.rx = rb.tx
	a.Process(time.Millisecond)
	if a.pki.find(nodeB) == nil {
		t.Fatal("key not learned")
	}

	// A NodeInfo from B with another key is dropped.
	var names int
	a.Handle(PortNodeInfo, func(h *Header, d *Data) { names++ })
	u := User{ID: NodeID(nodeB), LongName: "evil", PublicKey: bytes.Clone(pubB)}
	u.PublicKey[0] ^= 1
	ra.rx = [][]byte{packet(t, Header{To: Broadcast, From: nodeB, ID: 99}, &Data{Port: PortNodeInfo, Payload: u.Append(nil)})}
	a.Process(time.Millisecond)
	if names != 0 {
		t.Error("NodeInfo with a new key handled")
	}

	// So is one with the known key first and another key last.
	two := (&User{ID: NodeID(nodeB), PublicKey: pubB}).Append(nil)
	two = append(two, u.Append(nil)...)
	ra.rx = [][]byte{packet(t, Header{To: Broadcast, From: nodeB, ID: 100}, &Data{Port: PortNodeInfo, Payload: two})}
	a.Process(time.Millisecond)
	if names != 0 {
		t.Error("NodeInfo with two keys handled")
	}
}

func TestPKIOff(t *testing.T) {
	n, _ := newTestNode(t, Config{PrivateKey: privA, User: User{IsLicensed: true}})
	if n.PublicKey() != nil || n.AddPeer(nodeB, pubB) != ErrNoPublicKey {
		t.Error("licensed node uses PKI")
	}
	if _, err := n.SendText(nodeB, "plain"); err != nil {
		t.Error(err)
	}
	n, _ = newTestNode(t, Config{PrivateKey: privA})
	if err := n.AddPeer(nodeB, pubB); err != nil {
		t.Error(err)
	}
	if _, err := n.SendText(nodeB, string(make([]byte, MaxPayloadLen-pkiOverhead))); err != ErrTooBig {
		t.Errorf("got %v", err)
	}
}

func TestPKILegacyText(t *testing.T) {
	n, r := newTestNode(t, Config{PrivateKey: privA})
	var got int
	n.Handle(PortText, func(h *Header, d *Data) { got++ })
	h := Header{To: us, From: other, ID: 30, WantAck: true}
	r.rx = [][]byte{
		packet(t, h, &Data{Port: PortText, Payload: []byte("spoof")}),
		packet(t, Header{To: Broadcast, From: other, ID: 31}, &Data{Port: PortText, Payload: []byte("all")}),
	}
	n.Process(time.Millisecond)
	if got != 1 {
		t.Errorf("handled %d", got)
	}
	_, d := decode(t, r.tx[0])
	var rt Routing
	rt.Decode(d.Payload)
	if d.Port != PortRouting || d.RequestID != 30 || rt.Error != RoutingNoChannel {
		t.Errorf("got %+v %+v", d, rt)
	}
}

func TestPKINoRandom(t *testing.T) {
	randRead = func(b []byte) (int, error) { return 0, errBadKey }
	defer func() { randRead = rand.Read }()
	if _, err := New(&fakeRadio{}, Config{NodeNum: us, PrivateKey: privA}); err != ErrRandom {
		t.Errorf("got %v", err)
	}
	if _, err := New(&fakeRadio{}, Config{NodeNum: us}); err != nil {
		t.Errorf("got %v", err)
	}
}

func TestPKIUnknownKey(t *testing.T) {
	a, b, ra, rb := pkiPair(t)
	// A knows the key of B but B has not heard A.
	if err := a.AddPeer(nodeB, pubB); err != nil {
		t.Fatal(err)
	}
	a.SendText(nodeB, "hi")
	retry := ra.tx[0]
	rb.rx = ra.tx
	ra.tx = nil
	b.Process(time.Millisecond)
	nh, nd := decode(t, rb.tx[0])
	var r Routing
	r.Decode(nd.Payload)
	if nh.To != nodeA || nd.Port != PortRouting || r.Error != RoutingPKIUnknown {
		t.Fatalf("nak %+v %+v %+v", nh, nd, r)
	}

	// A answers the nak with its NodeInfo, and then B has its key.
	ra.rx = rb.tx
	rb.tx = nil
	a.Process(time.Millisecond)
	ih, id := decode(t, ra.tx[0])
	if ih.To != nodeB || id.Port != PortNodeInfo {
		t.Fatalf("got %+v %+v", ih, id)
	}
	rb.rx = ra.tx
	b.Process(time.Millisecond)
	if b.pki.find(nodeA) == nil {
		t.Error("B did not learn the key of A")
	}

	// A retry of the first message is now handled.
	var got string
	b.Handle(PortText, func(h *Header, d *Data) { got = string(d.Payload) })
	rb.rx = [][]byte{retry}
	b.Process(time.Millisecond)
	if got != "hi" {
		t.Errorf("got %q", got)
	}
}

func TestNoChannel(t *testing.T) {
	n, r := newTestNode(t, Config{})
	h := Header{To: us, From: other, ID: 20, WantAck: true, Channel: 1}
	b := make([]byte, HeaderLen+8)
	h.Put(b)
	r.rx = [][]byte{b}
	n.Process(time.Millisecond)
	_, d := decode(t, r.tx[0])
	var rt Routing
	rt.Decode(d.Payload)
	if d.Port != PortRouting || d.RequestID != 20 || rt.Error != RoutingNoChannel {
		t.Errorf("got %+v %+v", d, rt)
	}
}
