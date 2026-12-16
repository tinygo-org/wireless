package meshcore

import (
	"bytes"
	"crypto/rand"
	"encoding/binary"
	"io"
	"testing"
	"time"

	"tinygo.org/x/drivers/lora"
)

type fakeRadio struct {
	rx   [][]byte
	tx   [][]byte
	conf lora.Config
	err  error
}

func (r *fakeRadio) Reset() {}
func (r *fakeRadio) Tx(pkt []byte, timeoutMs uint32) error {
	r.tx = append(r.tx, append([]byte(nil), pkt...))
	return r.err
}
func (r *fakeRadio) Rx(timeoutMs uint32) ([]byte, error) {
	if len(r.rx) == 0 {
		time.Sleep(time.Duration(timeoutMs) * time.Millisecond)
		return nil, r.err
	}
	b := r.rx[0]
	r.rx = r.rx[1:]
	return b, nil
}
func (r *fakeRadio) SetFrequency(freq uint32)       { r.conf.Freq = freq }
func (r *fakeRadio) SetIqMode(mode uint8)           { r.conf.Iq = mode }
func (r *fakeRadio) SetCodingRate(cr uint8)         { r.conf.Cr = cr }
func (r *fakeRadio) SetBandwidth(bw uint8)          { r.conf.Bw = bw }
func (r *fakeRadio) SetCrc(enable bool)             { r.conf.Crc = lora.CRCOn }
func (r *fakeRadio) SetSpreadingFactor(sf uint8)    { r.conf.Sf = sf }
func (r *fakeRadio) SetPreambleLength(plen uint16)  { r.conf.Preamble = plen }
func (r *fakeRadio) SetTxPower(txpow int8)          { r.conf.LoraTxPowerDBm = txpow }
func (r *fakeRadio) SetSyncWord(syncWord uint16)    { r.conf.SyncWord = syncWord }
func (r *fakeRadio) SetPublicNetwork(enable bool)   {}
func (r *fakeRadio) SetHeaderType(headerType uint8) { r.conf.HeaderType = headerType }
func (r *fakeRadio) LoraConfig(cnf lora.Config)     { r.conf = cnf }

type testNode struct {
	*Node
	r     *fakeRadio
	texts []string
	chans []string
	acks  []uint32
	ads   []string
}

func newNode(t *testing.T, name string, seed byte, cfg Config) *testNode {
	t.Helper()
	s := [SeedSize]byte{seed}
	key := NewPrivateKey(&s)
	cfg.PrivateKey = &key
	cfg.Name = name
	clock := uint32(1767225600)
	cfg.Clock = func() uint32 { return clock }
	r := &fakeRadio{}
	n, err := New(r, cfg)
	if err != nil {
		t.Fatal(err)
	}
	tn := &testNode{Node: n, r: r}
	n.HandleText(func(c *Contact, ts uint32, text []byte) {
		tn.texts = append(tn.texts, string(c.Name())+">"+string(text))
	})
	n.HandleChannel(func(ch *Channel, ts uint32, text []byte) { tn.chans = append(tn.chans, ch.Name+">"+string(text)) })
	n.HandleAck(func(ack uint32) { tn.acks = append(tn.acks, ack) })
	n.HandleAdvert(func(c *Contact, a *Advert) { tn.ads = append(tn.ads, string(a.Name)) })
	return tn
}

// flush sends every queued packet now, in order.
func (tn *testNode) flush(t *testing.T) {
	t.Helper()
	for i := range tn.pending {
		tn.pending[i].at = tn.pending[i].at.Add(-time.Hour)
	}
	if err := tn.Process(time.Millisecond); err != nil {
		t.Fatal(err)
	}
}

// deliver hands the packets src sent to dst and returns them.
func deliver(t *testing.T, src, dst *testNode) [][]byte {
	t.Helper()
	src.flush(t)
	sent := src.r.tx
	src.r.tx = nil
	for _, b := range sent {
		dst.receive(b)
	}
	return sent
}

func parse(t *testing.T, b []byte) Packet {
	t.Helper()
	var p Packet
	if err := p.Parse(b); err != nil {
		t.Fatal(err)
	}
	return p
}

// meet makes a and b contacts of each other with zero hop adverts.
func meet(t *testing.T, a, b *testNode) {
	t.Helper()
	if err := a.SendAdvert(false); err != nil {
		t.Fatal(err)
	}
	deliver(t, a, b)
	if err := b.SendAdvert(false); err != nil {
		t.Fatal(err)
	}
	deliver(t, b, a)
}

func TestConfigure(t *testing.T) {
	n := newNode(t, "a", 1, Config{Preset: &EUNarrow})
	n.Configure()
	c := n.r.conf
	if c.Freq != 869618000 || c.Bw != lora.Bandwidth_62_5 || c.Sf != 8 || c.Cr != lora.CodingRate4_8 ||
		c.Preamble != 32 || c.SyncWord != SyncWordSX126x || c.LoraTxPowerDBm != 20 || c.HeaderType != lora.HeaderExplicit {
		t.Errorf("got %+v", c)
	}
}

func TestNewKey(t *testing.T) {
	n, err := New(&fakeRadio{}, Config{})
	if err != nil {
		t.Fatal(err)
	}
	if pub := n.PublicKey(); !validKey(pub[:]) {
		t.Errorf("reserved key %x", pub)
	}
	if n.preset != &USA || n.nch != 1 || n.channels[0].Name != "Public" {
		t.Error("defaults")
	}
	if _, err := New(&fakeRadio{}, Config{Channels: make([]*Channel, 5)}); err != ErrChannel {
		t.Errorf("got %v", err)
	}
	for _, ch := range []*Channel{nil, {Name: "x"}} {
		if _, err := New(&fakeRadio{}, Config{Channels: []*Channel{ch}}); err != ErrChannelInit {
			t.Errorf("got %v", err)
		}
	}
}

func TestNoRandom(t *testing.T) {
	defer func(r io.Reader) { rand.Reader = r }(rand.Reader)
	rand.Reader = nil
	if _, err := New(&fakeRadio{}, Config{}); err != ErrRandom {
		t.Errorf("got %v", err)
	}
	newNode(t, "a", 1, Config{})
}

func TestAdvert(t *testing.T) {
	a := newNode(t, "Alice", 1, Config{HasLocation: true, Lat: 52000000, Lon: 4000000})
	b := newNode(t, "Bob", 2, Config{})
	if err := a.SendAdvert(true); err != nil {
		t.Fatal(err)
	}
	sent := deliver(t, a, b)
	if p := parse(t, sent[0]); p.Route != RouteFlood || p.Type != PayloadAdvert {
		t.Errorf("got %+v", p)
	}
	if len(b.ads) != 1 || b.ads[0] != "Alice" {
		t.Fatalf("adverts %q", b.ads)
	}
	c := b.Contact(a.id.pub[:])
	if c == nil || string(c.Name()) != "Alice" || c.Type != NodeChat || c.Lat != 52000000 || c.Lon != 4000000 {
		t.Fatalf("contact %+v", c)
	}
	// A copy from a repeater is a duplicate, and an old timestamp a replay.
	b.receive(sent[0])
	b.seen = [seenLen][HashLen]byte{}
	b.receive(sent[0])
	if len(b.ads) != 1 {
		t.Errorf("adverts %q", b.ads)
	}
	// A changed advert fails its signature.
	bad := append([]byte(nil), sent[0]...)
	bad[len(bad)-1] ^= 1
	b.seen = [seenLen][HashLen]byte{}
	c.LastAdvert = 0
	b.receive(bad)
	if len(b.ads) != 1 {
		t.Errorf("accepted a forged advert %q", b.ads)
	}
	if err := newNode(t, "", 3, Config{}).SendAdvert(true); err != ErrName {
		t.Errorf("got %v", err)
	}
	// A node ignores its own advert.
	a.receive(sent[0])
	if len(a.Contacts()) != 0 {
		t.Error("added itself")
	}
}

func TestTextFloodThenDirect(t *testing.T) {
	a := newNode(t, "Alice", 1, Config{})
	b := newNode(t, "Bob", 2, Config{})
	meet(t, a, b)
	toB := a.Contact(b.id.pub[:])
	toA := b.Contact(a.id.pub[:])

	ack, err := a.SendText(toB, "hello")
	if err != nil {
		t.Fatal(err)
	}
	sent := deliver(t, a, b)
	if p := parse(t, sent[0]); p.Route != RouteFlood || p.Type != PayloadText {
		t.Errorf("got %+v", p)
	}
	if len(b.texts) != 1 || b.texts[0] != "Alice>hello" {
		t.Fatalf("texts %q", b.texts)
	}
	// Bob answers the flood with a PATH that carries the ACK.
	sent = deliver(t, b, a)
	if p := parse(t, sent[0]); p.Route != RouteFlood || p.Type != PayloadPath {
		t.Errorf("got %+v", p)
	}
	if len(a.acks) != 1 || a.acks[0] != ack || !toB.HasPath() {
		t.Fatalf("acks %x, want %x, path %v", a.acks, ack, toB.HasPath())
	}
	// Alice sends her path back direct.
	sent = deliver(t, a, b)
	if p := parse(t, sent[0]); p.Route != RouteDirect || p.Type != PayloadPath {
		t.Errorf("got %+v", p)
	}
	if !toA.HasPath() {
		t.Fatal("Bob has no path to Alice")
	}

	// Now both go direct, and the ACK is a plain direct ACK.
	ack, err = a.SendText(toB, "again")
	if err != nil {
		t.Fatal(err)
	}
	sent = deliver(t, a, b)
	if p := parse(t, sent[0]); p.Route != RouteDirect {
		t.Errorf("got %+v", p)
	}
	sent = deliver(t, b, a)
	if p := parse(t, sent[0]); p.Route != RouteDirect || p.Type != PayloadAck || len(p.Payload) != ackLen {
		t.Errorf("got %+v", p)
	}
	if len(a.acks) != 2 || a.acks[1] != ack {
		t.Errorf("acks %x, want %x", a.acks, ack)
	}
	if len(b.texts) != 2 || b.texts[1] != "Alice>again" {
		t.Errorf("texts %q", b.texts)
	}
}

func TestTextThroughRepeater(t *testing.T) {
	a := newNode(t, "Alice", 1, Config{})
	b := newNode(t, "Bob", 2, Config{})
	meet(t, a, b)
	toB := a.Contact(b.id.pub[:])
	if _, err := a.SendText(toB, "hi"); err != nil {
		t.Fatal(err)
	}
	a.flush(t)
	// A repeater with hash 0x42 relays the flood and adds itself to the path.
	p := parse(t, a.r.tx[0])
	a.r.tx = nil
	p.Path[0] = 0x42
	p.PathLen = encodePathLen(1, 1)
	b.receive(p.Append(nil))
	b.flush(t)
	// Bob's PATH flood carries the route through the repeater.
	ret := parse(t, b.r.tx[0])
	b.r.tx = nil
	a.receive(ret.Append(nil))
	if !toB.HasPath() || toB.pathLen != 1 || toB.path[0] != 0x42 {
		t.Fatalf("path %d %x", toB.pathLen, toB.path[:2])
	}
	if _, err := a.SendText(toB, "direct"); err != nil {
		t.Fatal(err)
	}
	a.flush(t)
	var found bool
	for _, raw := range a.r.tx {
		q := parse(t, raw)
		if q.Type == PayloadText {
			found = true
			if q.Route != RouteDirect || !bytes.Equal(q.PathBytes(), []byte{0x42}) {
				t.Errorf("got %+v", q)
			}
			// Bob ignores it until the repeater takes off its hash.
			b.receive(raw)
			if len(b.texts) != 1 {
				t.Errorf("read a packet for the repeater")
			}
		}
	}
	if !found {
		t.Fatal("no text sent")
	}
}

func TestAckBeforeReply(t *testing.T) {
	a := newNode(t, "alice", 1, Config{})
	b := newNode(t, "bob", 2, Config{})
	meet(t, a, b)
	b.HandleText(func(c *Contact, ts uint32, text []byte) {
		if _, err := b.SendText(c, "echo"); err != nil {
			t.Error(err)
		}
	})
	if _, err := a.SendText(a.Contact(b.id.pub[:]), "hi"); err != nil {
		t.Fatal(err)
	}
	deliver(t, a, b)
	if len(b.r.tx) != 0 {
		t.Fatal("reply sent before the ACK")
	}
	sent := deliver(t, b, a)
	if len(sent) != 2 || parse(t, sent[0]).Type != PayloadPath || parse(t, sent[1]).Type != PayloadText {
		t.Fatalf("got %d packets, want the PATH with the ACK and then the reply", len(sent))
	}
	if len(a.acks) != 1 || len(a.texts) != 1 {
		t.Errorf("acks %v texts %v", a.acks, a.texts)
	}
}

func TestChannel(t *testing.T) {
	secret, _ := NewHashtagChannel("#tinygo")
	a := newNode(t, "Alice", 1, Config{Channels: []*Channel{NewPublicChannel(), secret}})
	b := newNode(t, "Bob", 2, Config{})
	if err := a.SendChannel(a.channels[0], "hi all"); err != nil {
		t.Fatal(err)
	}
	if err := a.SendChannel(secret, "hidden"); err != nil {
		t.Fatal(err)
	}
	deliver(t, a, b)
	if len(b.chans) != 1 || b.chans[0] != "Public>Alice: hi all" {
		t.Errorf("channels %q", b.chans)
	}
	if err := a.SendChannel(secret, string(make([]byte, MaxTextLen))); err != ErrTooBig {
		t.Errorf("got %v", err)
	}
	if err := a.SendChannel(secret, "a\x00b"); err != ErrText {
		t.Errorf("got %v", err)
	}
}

func TestAckPassingThrough(t *testing.T) {
	a := newNode(t, "Alice", 1, Config{})
	var ack [4]byte
	binary.LittleEndian.PutUint32(ack[:], 0x01020304)
	p := Packet{Route: RouteDirect, Type: PayloadAck, PathLen: encodePathLen(1, 2), Path: [MaxPathLen]byte{1, 2}, Payload: ack[:]}
	a.receive(p.Append(nil))
	// The next repeater sends it again with one hop less.
	p.PathLen = encodePathLen(1, 1)
	a.receive(p.Append(nil))
	if len(a.acks) != 1 || a.acks[0] != 0x01020304 {
		t.Errorf("acks %x", a.acks)
	}
}

func TestUnknownSender(t *testing.T) {
	a := newNode(t, "Alice", 1, Config{})
	b := newNode(t, "Bob", 2, Config{})
	c := newNode(t, "Carol", 3, Config{})
	meet(t, a, b)
	if _, err := a.SendText(a.Contact(b.id.pub[:]), "for bob"); err != nil {
		t.Fatal(err)
	}
	deliver(t, a, c)
	if len(c.texts) != 0 || len(c.r.tx) != 0 {
		t.Errorf("Carol read %q or answered", c.texts)
	}
	if _, err := a.SendText(a.Contact(b.id.pub[:]), string(make([]byte, MaxTextLen+1))); err != ErrTooBig {
		t.Errorf("got %v", err)
	}
	if _, err := a.SendText(a.Contact(b.id.pub[:]), "a\x00b"); err != ErrText {
		t.Errorf("got %v", err)
	}
}

func TestAddContact(t *testing.T) {
	a := newNode(t, "Alice", 1, Config{})
	b := newNode(t, "Bob", 2, Config{})
	c, err := b.AddContact(a.id.pub[:], "Al")
	if err != nil || string(c.Name()) != "Al" {
		t.Fatal(err)
	}
	a.AddContact(b.id.pub[:], "Bob")
	if _, err := a.SendText(a.Contact(b.id.pub[:]), "no advert"); err != nil {
		t.Fatal(err)
	}
	deliver(t, a, b)
	if len(b.texts) != 1 || b.texts[0] != "Al>no advert" {
		t.Errorf("texts %q", b.texts)
	}
	if _, err := b.AddContact(a.id.pub[:5], "x"); err != ErrPublicKeyLen {
		t.Errorf("got %v", err)
	}
}

func TestContactsFull(t *testing.T) {
	a := newNode(t, "Alice", 1, Config{})
	for i := range maxContacts + 2 {
		s := [SeedSize]byte{byte(i), 9}
		k := NewPrivateKey(&s)
		var id identity
		id.init(&k)
		if _, err := a.AddContact(id.pub[:], "n"); err != nil {
			t.Fatal(err)
		}
	}
	if len(a.Contacts()) != maxContacts {
		t.Errorf("%d contacts", len(a.Contacts()))
	}
}

func TestUniqueTime(t *testing.T) {
	a := newNode(t, "Alice", 1, Config{})
	if a.now() >= a.now() {
		t.Error("time did not advance")
	}
	n, _ := New(&fakeRadio{}, Config{})
	if ts := n.now(); ts < defaultEpoch {
		t.Errorf("time %d", ts)
	}
}

func TestQueueFull(t *testing.T) {
	a := newNode(t, "Alice", 1, Config{})
	a.later(RouteFlood, PayloadAck, 0, nil, []byte{1, 2, 3, 4}, time.Hour)
	ch := a.channels[0]
	for i := range pendingLen - 2 {
		if err := a.SendChannel(ch, "hi"+string(rune('0'+i))); err != nil {
			t.Fatal(err)
		}
	}
	if err := a.SendChannel(ch, "full"); err != ErrQueueFull {
		t.Errorf("got %v", err)
	}
	a.later(RouteFlood, PayloadAck, 0, nil, []byte{5, 6, 7, 8}, time.Hour)
	if err := a.transmit(&Packet{Type: PayloadAck, Payload: []byte{9}}, time.Hour); err != ErrQueueFull {
		t.Errorf("got %v", err)
	}
	if len(a.r.tx) != 0 {
		t.Errorf("sent %d packets out of order", len(a.r.tx))
	}
}

func TestSendChecks(t *testing.T) {
	a := newNode(t, "Alice", 1, Config{})
	b := newNode(t, "Bob", 2, Config{})
	meet(t, a, b)
	toB := a.Contact(b.id.pub[:])
	for _, c := range []*Contact{nil, {}} {
		if _, err := a.SendText(c, "hi"); err != ErrContact {
			t.Errorf("got %v", err)
		}
	}
	for _, ch := range []*Channel{nil, {}} {
		if err := a.SendChannel(ch, "hi"); err != ErrChannelInit {
			t.Errorf("got %v", err)
		}
	}
	for _, s := range []string{"a\x01b", "a\xffb", "\x80"} {
		if _, err := a.SendText(toB, s); err != ErrText {
			t.Errorf("%q: got %v", s, err)
		}
	}
	if _, err := a.SendText(toB, "tab\tline\r\n"); err != nil {
		t.Error(err)
	}
	if _, err := New(&fakeRadio{}, Config{Name: "\x00Alice"}); err != ErrText {
		t.Errorf("got %v", err)
	}
}

func TestHandlerSendKeepsText(t *testing.T) {
	a := newNode(t, "Alice", 1, Config{})
	b := newNode(t, "Bob", 2, Config{})
	meet(t, a, b)
	var got []string
	b.HandleText(func(c *Contact, ts uint32, text []byte) {
		b.SendText(c, "a reply that is long enough to cover the text")
		got = append(got, string(text))
	})
	b.HandleChannel(func(ch *Channel, ts uint32, text []byte) {
		b.SendChannel(ch, "a reply that is long enough to cover the text")
		got = append(got, string(text))
	})
	a.SendText(a.Contact(b.id.pub[:]), "hello")
	a.SendChannel(a.channels[0], "all")
	deliver(t, a, b)
	if len(got) != 2 || got[0] != "hello" || got[1] != "Alice: all" {
		t.Errorf("got %q", got)
	}
}

func TestAckAttemptReset(t *testing.T) {
	a := newNode(t, "Alice", 1, Config{})
	b := newNode(t, "Bob", 2, Config{})
	meet(t, a, b)
	b.ack[4] = 7
	// The text fills the blocks, so there is no attempt byte after it.
	a.SendText(a.Contact(b.id.pub[:]), "eleven char")
	deliver(t, a, b)
	if len(b.texts) != 1 || b.ack[4] != 0 {
		t.Errorf("texts %q, attempt %d", b.texts, b.ack[4])
	}
}
