package meshtastic

import (
	"errors"
	"hash/fnv"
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

const (
	us    = 0x0a0b0c0d
	other = 0x11223344
)

func newTestNode(t *testing.T, cfg Config) (*Node, *fakeRadio) {
	t.Helper()
	r := &fakeRadio{}
	if cfg.NodeNum == 0 {
		cfg.NodeNum = us
	}
	n, err := New(r, cfg)
	if err != nil {
		t.Fatal(err)
	}
	n.slotTime = time.Microsecond
	return n, r
}

// packet builds a packet from another node on the default channel.
func packet(t *testing.T, h Header, d *Data) []byte {
	t.Helper()
	ch, _ := NewChannel("LongFast", DefaultPSK)
	h.Channel = ch.Hash()
	b := make([]byte, HeaderLen, MaxPacketLen)
	h.Put(b)
	b = d.Append(b)
	ch.Crypt(h.From, h.ID, b[HeaderLen:])
	return b
}

// decode reads a packet sent by the node on the default channel.
func decode(t *testing.T, b []byte) (Header, Data) {
	t.Helper()
	h, err := ParseHeader(b)
	if err != nil {
		t.Fatal(err)
	}
	ch, _ := NewChannel("LongFast", DefaultPSK)
	p := append([]byte(nil), b[HeaderLen:]...)
	ch.Crypt(h.From, h.ID, p)
	var d Data
	if err := d.Decode(p); err != nil {
		t.Fatal(err)
	}
	return h, d
}

func TestNewDefaults(t *testing.T) {
	n, r := newTestNode(t, Config{TxPower: 50})
	n.Configure()
	if r.conf.Freq != 906875000 || r.conf.Sf != 11 || r.conf.Bw != lora.Bandwidth_250_0 ||
		r.conf.Preamble != 16 || r.conf.SyncWord != SyncWordSX126x || r.conf.LoraTxPowerDBm != 30 {
		t.Errorf("config %+v", r.conf)
	}
	if r.conf.Ldr != lora.LowDataRateOptimizeOff {
		t.Error("ldr on for LongFast")
	}
	for _, p := range []Preset{LongSlow, LongModerate} {
		n, r = newTestNode(t, Config{Preset: p})
		n.Configure()
		if r.conf.Ldr != lora.LowDataRateOptimizeOn || r.conf.SyncWord != SyncWordSX126x {
			t.Errorf("%v config %+v", p, r.conf)
		}
	}
	n, _ = newTestNode(t, Config{})
	if n.Frequency() != 906875000 || n.NodeNum() != us || n.cfg.User.ID != "!0a0b0c0d" {
		t.Error("defaults")
	}
	if n.cfg.User.Hardware != HardwarePrivate || n.cfg.HopLimit != 3 {
		t.Error("user defaults")
	}

	n, _ = newTestNode(t, Config{NodeNum: Broadcast, HopLimit: 9})
	if n.NodeNum() == Broadcast || n.cfg.HopLimit != 7 {
		t.Errorf("node %x hops %d", n.NodeNum(), n.cfg.HopLimit)
	}
	n, _ = New(&fakeRadio{}, Config{})
	if n.NodeNum() < numReserved {
		t.Errorf("node %x", n.NodeNum())
	}
	ch, _ := NewChannel("", DefaultPSK)
	n, _ = newTestNode(t, Config{Channel: ch})
	if n.ch.Name != "LongFast" || n.ch.Hash() != 8 || n.Frequency() != 906875000 || ch.Name != "" {
		t.Errorf("channel %q hash %d", n.ch.Name, n.ch.Hash())
	}
	if _, err := New(&fakeRadio{}, Config{Region: &EU868, Preset: ShortTurbo}); err != ErrRegion {
		t.Errorf("got %v", err)
	}
}

func TestSlotTime(t *testing.T) {
	// LongFast symbol time is 8.192 ms.
	if got := slotTime(LongFast.Modem(false), false); got != 20480*time.Microsecond+7600*time.Microsecond {
		t.Errorf("got %v", got)
	}
	if got := slotTime(LongFast.Modem(true), true); got != 4*2520615*time.Nanosecond+7600*time.Microsecond {
		t.Errorf("got %v", got)
	}
}

func TestSendText(t *testing.T) {
	n, r := newTestNode(t, Config{})
	id, err := n.SendText(other, "hello")
	if err != nil {
		t.Fatal(err)
	}
	h, d := decode(t, r.tx[0])
	want := Header{To: other, From: us, ID: id, HopLimit: 3, HopStart: 3, WantAck: true, Channel: 8, RelayNode: 0x0d}
	if h != want {
		t.Errorf("got %+v want %+v", h, want)
	}
	if d.Port != PortText || string(d.Payload) != "hello" {
		t.Errorf("got %+v", d)
	}

	n.SendText(Broadcast, "all")
	if h, _ := decode(t, r.tx[1]); h.WantAck {
		t.Error("broadcast wants ack")
	}
	if _, err := n.SendText(Broadcast, string(make([]byte, 300))); err != ErrTooBig {
		t.Errorf("got %v", err)
	}
	if _, err := n.SendText(Broadcast, string(make([]byte, MaxDataLen+1))); err != ErrTooBig {
		t.Errorf("got %v", err)
	}
	if _, err := n.SendText(Broadcast, string(make([]byte, MaxDataLen))); err != nil {
		t.Errorf("got %v", err)
	}
	if _, err := n.Send(Broadcast, &Data{Port: PortText, Payload: make([]byte, MaxDataLen+1)}, false); err != ErrTooBig {
		t.Errorf("got %v", err)
	}
}

func TestSendNodeInfoPosition(t *testing.T) {
	n, r := newTestNode(t, Config{User: User{LongName: "TinyGo", ShortName: "TG"}})
	n.SendNodeInfo(Broadcast, true)
	_, d := decode(t, r.tx[0])
	var u User
	u.Decode(d.Payload)
	if d.Port != PortNodeInfo || !d.WantResponse || d.Bitfield != BitWantResponse ||
		u.LongName != "TinyGo" || u.ID != "!0a0b0c0d" {
		t.Errorf("got %+v %+v", d, u)
	}
	n.SendPosition(&Position{Latitude: 1, Longitude: 2})
	_, d = decode(t, r.tx[1])
	var p Position
	p.Decode(d.Payload)
	if d.Port != PortPosition || p.Latitude != 1 || p.Longitude != 2 {
		t.Errorf("got %+v %+v", d, p)
	}
}

func TestReceiveText(t *testing.T) {
	n, r := newTestNode(t, Config{})
	var got []string
	n.Handle(PortText, func(h *Header, d *Data) {
		got = append(got, string(d.Payload))
	})
	h := Header{To: us, From: other, ID: 1, HopLimit: 3, HopStart: 3, WantAck: true}
	pkt := packet(t, h, &Data{Port: PortText, Payload: []byte("hi")})
	r.rx = [][]byte{pkt, pkt}
	if err := n.Process(5 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0] != "hi" {
		t.Errorf("got %q", got)
	}
	// An ack for each copy in case the first was lost, no rebroadcast of a packet to us.
	if len(r.tx) != 2 {
		t.Fatalf("sent %d", len(r.tx))
	}
	for _, b := range r.tx {
		ah, ad := decode(t, b)
		var rt Routing
		rt.Decode(ad.Payload)
		if ah.To != other || ad.Port != PortRouting || ad.RequestID != 1 || rt.Error != RoutingNone {
			t.Errorf("ack %+v %+v", ah, ad)
		}
	}

	// No ack for a copy that does not want one.
	r.tx = nil
	h.ID, h.WantAck = 2, false
	pkt = packet(t, h, &Data{Port: PortText, Payload: []byte("hi")})
	r.rx = [][]byte{pkt, pkt}
	n.Process(5 * time.Millisecond)
	if len(got) != 2 || len(r.tx) != 0 {
		t.Errorf("got %q sent %d", got, len(r.tx))
	}
}

func TestRebroadcast(t *testing.T) {
	n, r := newTestNode(t, Config{})
	var got int
	n.Handle(PortText, func(h *Header, d *Data) { got++ })
	h := Header{To: Broadcast, From: other, ID: 2, HopLimit: 2, HopStart: 3, RelayNode: 0x44, NextHop: 0x0d}
	r.rx = [][]byte{packet(t, h, &Data{Port: PortText, Payload: []byte("hi")})}
	n.Process(20 * time.Millisecond)
	if got != 1 || len(r.tx) != 1 {
		t.Fatalf("got %d sent %d", got, len(r.tx))
	}
	rh, rd := decode(t, r.tx[0])
	if rh.HopLimit != 1 || rh.HopStart != 3 || rh.RelayNode != 0x0d || rh.NextHop != 0 || rh.From != other || string(rd.Payload) != "hi" {
		t.Errorf("got %+v %+v", rh, rd)
	}

	// No rebroadcast at hop limit 0, or for our own packets.
	r.tx = nil
	h.ID, h.HopLimit = 3, 0
	pkt0 := packet(t, h, &Data{Port: PortText})
	own := packet(t, Header{To: Broadcast, From: us, ID: 4, HopLimit: 3}, &Data{Port: PortText})
	r.rx = [][]byte{pkt0, own}
	n.Process(20 * time.Millisecond)
	if len(r.tx) != 0 {
		t.Errorf("sent %d", len(r.tx))
	}

	// Packets on another channel are relayed but not handled.
	got = 0
	h.ID, h.HopLimit, h.Channel = 5, 3, 0
	b := make([]byte, HeaderLen+4)
	h.Put(b)
	r.rx = [][]byte{b}
	n.Process(20 * time.Millisecond)
	if got != 0 || len(r.tx) != 1 {
		t.Errorf("got %d sent %d", got, len(r.tx))
	}

	// Muted nodes do not relay.
	n, r = newTestNode(t, Config{NoRebroadcast: true})
	h.ID = 6
	r.rx = [][]byte{packet(t, h, &Data{Port: PortText})}
	n.Process(20 * time.Millisecond)
	if len(r.tx) != 0 {
		t.Errorf("sent %d", len(r.tx))
	}
}

func TestRebroadcastCanceled(t *testing.T) {
	n, r := newTestNode(t, Config{})
	n.slotTime = time.Hour
	h := Header{To: Broadcast, From: other, ID: 7, HopLimit: 2, HopStart: 3}
	pkt := packet(t, h, &Data{Port: PortText})
	r.rx = [][]byte{pkt}
	n.Process(time.Millisecond)
	if _, ok := n.nextDue(); !ok {
		t.Fatal("not queued")
	}
	// Someone else relays it first.
	r.rx = [][]byte{pkt}
	n.Process(time.Millisecond)
	if _, ok := n.nextDue(); ok {
		t.Error("not canceled")
	}

	// An ack for a direct message cancels relaying it.
	dm := Header{To: 0x55555555, From: other, ID: 8, HopLimit: 2}
	r.rx = [][]byte{packet(t, dm, &Data{Port: PortText})}
	n.Process(time.Millisecond)
	ack := Header{To: other, From: 0x55555555, ID: 9}
	r.rx = [][]byte{packet(t, ack, &Data{Port: PortRouting, RequestID: 8})}
	n.Process(time.Millisecond)
	if _, ok := n.nextDue(); ok {
		t.Error("not canceled by ack")
	}

	// So does a reply.
	dm.ID = 12
	r.rx = [][]byte{packet(t, dm, &Data{Port: PortText})}
	n.Process(time.Millisecond)
	reply := Header{To: other, From: 0x55555555, ID: 13}
	r.rx = [][]byte{packet(t, reply, &Data{Port: PortText, ReplyID: 12})}
	n.Process(time.Millisecond)
	for i := range n.pending {
		if n.pending[i].n != 0 && n.pending[i].key == (packetKey{other, 12}) {
			t.Error("not canceled by reply")
		}
	}
	n.pending = [pendingLen]pending{}

	// The queue holds pendingLen packets.
	for i := range uint32(pendingLen + 1) {
		h.ID = 100 + i
		r.rx = append(r.rx, packet(t, h, &Data{Port: PortText}))
	}
	n.Process(time.Millisecond)
	for i := range n.pending {
		if n.pending[i].n == 0 {
			t.Error("queue not full")
		}
	}
	if len(r.tx) != 0 {
		t.Errorf("sent %d", len(r.tx))
	}
}

func TestNodeInfoResponse(t *testing.T) {
	n, r := newTestNode(t, Config{})
	n.slotTime = time.Hour
	h := Header{To: Broadcast, From: other, ID: 10, HopLimit: 0}
	r.rx = [][]byte{packet(t, h, &Data{Port: PortNodeInfo, WantResponse: true})}
	n.Process(time.Millisecond)
	// The answer waits a random delay.
	_, ok := n.nextDue()
	if !ok || len(r.tx) != 0 {
		t.Fatalf("queued %v sent %d", ok, len(r.tx))
	}
	n.slotTime = time.Microsecond
	for i := range n.pending {
		n.pending[i].at = time.Now()
	}
	n.Process(time.Millisecond)
	if len(r.tx) != 1 {
		t.Fatalf("sent %d", len(r.tx))
	}
	rh, rd := decode(t, r.tx[0])
	if rh.To != other || rd.Port != PortNodeInfo || rd.WantResponse {
		t.Errorf("got %+v %+v", rh, rd)
	}
	// Only once a minute.
	h.ID = 11
	r.rx = [][]byte{packet(t, h, &Data{Port: PortNodeInfo, WantResponse: true})}
	n.Process(time.Millisecond)
	if len(r.tx) != 1 {
		t.Errorf("sent %d", len(r.tx))
	}
}

func TestHandlersAndErrors(t *testing.T) {
	n, r := newTestNode(t, Config{})
	for range maxHandlers {
		if err := n.Handle(PortText, nil); err != nil {
			t.Fatal(err)
		}
	}
	if err := n.Handle(PortText, nil); err != ErrHandlers {
		t.Errorf("got %v", err)
	}
	r.err = errors.New("radio")
	if err := n.Process(time.Millisecond); err != r.err {
		t.Errorf("got %v", err)
	}
	r.rx = [][]byte{{1, 2, 3}}
	r.err = nil
	n.Process(time.Millisecond)

	// A failed rebroadcast returns the error.
	n, r = newTestNode(t, Config{})
	n.slotTime = 0
	r.rx = [][]byte{packet(t, Header{To: Broadcast, From: other, ID: 12, HopLimit: 1}, &Data{Port: PortText})}
	r.err = errors.New("tx")
	if err := n.Process(5 * time.Millisecond); err != r.err {
		t.Errorf("got %v", err)
	}
}

func TestNewID(t *testing.T) {
	n, _ := newTestNode(t, Config{})
	n.nextID = 0xffffffff
	if n.newID() != 1 {
		t.Error("zero ID")
	}
}

func TestNodeNumFrom(t *testing.T) {
	id := []byte{1, 2, 3, 4, 5, 6, 7, 8}
	h := fnv.New32a()
	h.Write(id)
	if got := NodeNumFrom(id); got != h.Sum32() || got != NodeNumFrom(id) {
		t.Errorf("got %x want %x", got, h.Sum32())
	}
	// FNV-1a of the empty input is above the reserved numbers.
	if got := NodeNumFrom(nil); got != 2166136261 {
		t.Errorf("got %x", got)
	}
}
