package thread

import (
	"bytes"
	"encoding/binary"
	"os"
	"testing"
	"time"

	"github.com/soypat/lneto"
	"github.com/soypat/lneto/ipv6"
	"tinygo.org/x/wireless/ieee802154"
	"tinygo.org/x/wireless/thread/mle"
	"tinygo.org/x/wireless/thread/sixlowpan"
)

const (
	childExt   = 0x1122334455667788
	parentExt  = 0x00124b0001020304
	parentRLOC = 0x4400
	childRLOC  = 0x4401
	testPAN    = 0xface
	testCh     = 15
	parentSeq  = 5
)

var (
	testKey  = [16]byte{0x00, 0x11, 0x22, 0x33, 0x44, 0x55, 0x66, 0x77, 0x88, 0x99, 0xaa, 0xbb, 0xcc, 0xdd, 0xee, 0xff}
	mlPrefix = [8]byte{0xfd, 0xde, 0xad, 0x00, 0xbe, 0xef, 0x00, 0x00}
	omr      = [8]byte{0xfd, 0x11, 0x22, 0x33, 0x44, 0x55, 0x66, 0x77}
)

func TestMain(m *testing.M) {
	routerWait, reedWait, childIDWait = 20*time.Millisecond, 20*time.Millisecond, 20*time.Millisecond
	os.Exit(m.Run())
}

func testDataset() Dataset {
	return Dataset{Channel: testCh, PANID: testPAN, NetworkKey: testKey, MeshLocalPrefix: mlPrefix, ActiveTimestamp: 1 << 16}
}

// networkData has the OMR prefix with SLAAC and context 1, and a service TLV
// that makes the Child ID Response need fragments.
func networkData(extra int) []byte {
	b := []byte{1<<1 | 1, 0, 0, 64}
	b = append(b, omr[:]...)
	b = append(b, 2<<1|1, 4, parentRLOC>>8, parentRLOC&0xff, 0x33, 0x00)
	b = append(b, 3<<1|1, 2, 0x11, 64)
	b[1] = byte(len(b) - 2)
	svc := append([]byte{5<<1 | 1, byte(extra)}, make([]byte, extra)...)
	return append(b, svc...)
}

// parent is a fake Thread router that the device attaches to.
type parent struct {
	t       *testing.T
	mac     *ieee802154.MAC
	toChild [][]byte
	dec     sixlowpan.Decoder
	frag    sixlowpan.Fragmenter
	keySeq  uint32
	mleBlk  ieee802154.Block
	macBlk  ieee802154.Block
	mleCtr  uint32
	macCtr  uint32
	tag     uint16
	leader  mle.LeaderData
	netData []byte

	challenge  [8]byte
	attached   bool
	silent     bool
	status     bool
	childMAC   uint32
	childMLE   uint32
	childSeq   uint32
	dups       int
	cmds       []mle.Command
	childID    []byte
	update     []byte
	udp        [][]byte
	echo       [][]byte
	lastSecure []byte
}

type parentRadio struct{ p *parent }

func (r parentRadio) Transmit(frame []byte, cca bool) error {
	r.p.toChild = append(r.p.toChild, append([]byte(nil), frame...))
	return nil
}
func (parentRadio) AckFramePending() bool { return false }
func (parentRadio) Receive([]byte, time.Duration) (ieee802154.RxInfo, error) {
	return ieee802154.RxInfo{}, ieee802154.ErrTimeout
}
func (parentRadio) SetChannel(uint8) error { return nil }
func (parentRadio) SetPANID(uint16)        {}
func (parentRadio) SetShortAddr(uint16)    {}
func (parentRadio) SetExtAddr(uint64)      {}

// childRadio is the radio of the device under test.
type childRadio struct{ p *parent }

func (r childRadio) Transmit(frame []byte, cca bool) error {
	r.p.fromChild(append([]byte(nil), frame...))
	return nil
}
func (childRadio) AckFramePending() bool { return false }
func (r childRadio) Receive(buf []byte, timeout time.Duration) (ieee802154.RxInfo, error) {
	p := r.p
	if len(p.toChild) == 0 {
		return ieee802154.RxInfo{}, ieee802154.ErrTimeout
	}
	f := p.toChild[0]
	p.toChild = p.toChild[1:]
	return ieee802154.RxInfo{Length: copy(buf, f), RSSI: -60, LQI: 200}, nil
}
func (childRadio) SetChannel(uint8) error { return nil }
func (childRadio) SetPANID(uint16)        {}
func (childRadio) SetShortAddr(uint16)    {}
func (childRadio) SetExtAddr(uint64)      {}

func newParent(t *testing.T) *parent {
	p := &parent{t: t, keySeq: parentSeq, mleBlk: &ieee802154.SoftBlock{}, macBlk: &ieee802154.SoftBlock{},
		leader:  mle.LeaderData{PartitionID: 0x11223344, Weighting: 64, DataVersion: 1, StableDataVersion: 1, LeaderRouterID: 17},
		netData: networkData(120)}
	cfg := ieee802154.DefaultConfig()
	p.mac = ieee802154.New(parentRadio{p}, parentExt, cfg)
	p.mac.SetPANID(testPAN)
	p.setKeys(parentSeq)
	return p
}

func (p *parent) setKeys(seq uint32) {
	mk, ak := mle.Keys(&testKey, seq)
	p.mleBlk.SetKey(&mk)
	p.macBlk.SetKey(&ak)
	p.keySeq = seq
}

func attach(t *testing.T) (*Device, *parent) {
	t.Helper()
	p := newParent(t)
	d := New(childRadio{p}, childExt, Config{Dataset: testDataset()})
	if err := d.Attach(); err != nil {
		t.Fatal(err)
	}
	return d, p
}

func (p *parent) ctx() []sixlowpan.Context {
	var nd netData
	nd.parse(p.netData, mlPrefix)
	return nd.ctx[:nd.nctx]
}

func (p *parent) fromChild(frame []byte) {
	t := p.t
	var f ieee802154.Frame
	if err := f.Decode(frame); err != nil || f.Type != ieee802154.FrameData {
		t.Fatalf("child sent % x", frame)
	}
	if f.Version != ieee802154.Version2006 || f.Dst.PANID != testPAN {
		t.Fatalf("child frame header %+v", f.Header)
	}
	secured := f.SecurityEnabled
	if secured {
		s := f.Security
		if s.Level != 5 || s.KeyIDMode != 1 || s.KeyIndex != mle.KeyIndex(p.keySeq) || s.FrameCounter < p.childMAC {
			t.Fatalf("child security %+v", s)
		}
		p.childMAC = s.FrameCounter + 1
		if err := f.Unsecure(p.macBlk, childExt); err != nil {
			t.Fatalf("child frame MIC %v", err)
		}
		if f.Src.Mode == ieee802154.AddrShort && f.Src.Short != childRLOC {
			t.Fatalf("child source %+v", f.Src)
		}
	}
	pkt, err := p.dec.Decode(f.Payload, f.Src, f.Dst, p.ctx(), time.Now())
	if err != nil {
		t.Fatalf("decode %v", err)
	}
	if pkt == nil {
		return
	}
	ip, _ := ipv6.NewFrame(pkt)
	src, dst := *ip.SourceAddr(), *ip.DestinationAddr()
	b := pkt[ipHeaderLen:]
	if checksum(&src, &dst, ip.NextHeader(), b) != 0 {
		t.Fatalf("bad checksum in % x", pkt)
	}
	switch ip.NextHeader() {
	case lneto.IPProtoIPv6ICMP:
		p.echo = append(p.echo, append([]byte(nil), pkt...))
	case lneto.IPProtoUDP:
		if binary.BigEndian.Uint16(b[2:]) != mle.Port {
			if !secured {
				t.Fatal("unsecured UDP from child")
			}
			p.udp = append(p.udp, append([]byte(nil), pkt...))
			return
		}
		if secured || ip.HopLimit() != 255 {
			t.Fatal("MLE with MAC security or wrong hop limit")
		}
		p.mleFromChild(&src, &dst, b[udpHeaderLen:])
	}
}

func (p *parent) mleFromChild(src, dst *[16]byte, msg []byte) {
	t := p.t
	h, err := mle.DecodeHeader(msg)
	if err != nil {
		t.Fatal(err)
	}
	if *src != sixlowpan.LinkLocal(sixlowpan.IIDFromExt(childExt)) {
		t.Fatalf("MLE source % x", src)
	}
	mk, _ := mle.Keys(&testKey, h.KeySeq)
	cmd, tlvs, err := mle.Open(ieee802154.NewSoftBlock(&mk), msg, src, dst, childExt)
	if err != nil {
		t.Fatalf("open MLE %v", err)
	}
	// A parent drops MLE messages with an old key sequence or frame counter, as OpenThread does.
	if p.attached && (h.KeySeq < p.childSeq || h.KeySeq == p.childSeq && h.FrameCounter < p.childMLE) {
		p.dups++
		return
	}
	p.childSeq, p.childMLE = h.KeySeq, h.FrameCounter+1
	p.cmds = append(p.cmds, cmd)
	if p.silent {
		return
	}
	switch cmd {
	case mle.CmdParentRequest:
		if *dst != [16]byte{0xff, 0x02, 15: 2} {
			t.Fatal("parent request not to all routers")
		}
		challenge, _ := mle.Find(tlvs, mle.TLVChallenge)
		p.challenge = [8]byte{8, 7, 6, 5, 4, 3, 2, 1}
		var b []byte
		b = mle.AppendU16(b, mle.TLVSourceAddress, parentRLOC)
		b = p.leader.Append(b)
		b = mle.AppendU32(b, mle.TLVLinkFrameCounter, p.macCtr)
		b = mle.AppendU32(b, mle.TLVMLEFrameCounter, p.mleCtr)
		b = mle.AppendTLV(b, mle.TLVResponse, challenge...)
		b = mle.AppendTLV(b, mle.TLVChallenge, p.challenge[:]...)
		b = mle.AppendTLV(b, mle.TLVLinkMargin, 40)
		b = mle.AppendTLV(b, mle.TLVConnectivity, 0x40, 1, 1, 0, 0, 0, 1)
		b = mle.AppendU16(b, mle.TLVVersion, 4)
		p.sendMLE(mle.CmdParentResponse, b)
	case mle.CmdChildIDRequest:
		p.childID = append([]byte(nil), tlvs...)
		resp, _ := mle.Find(tlvs, mle.TLVResponse)
		if !bytes.Equal(resp, p.challenge[:]) || h.KeySeq != p.keySeq {
			t.Fatalf("child ID request response % x key %d", resp, h.KeySeq)
		}
		lfc, _ := mle.FindU32(tlvs, mle.TLVLinkFrameCounter)
		p.childMAC = lfc
		var b []byte
		b = mle.AppendU16(b, mle.TLVSourceAddress, parentRLOC)
		b = p.leader.Append(b)
		b = mle.AppendU16(b, mle.TLVAddress16, childRLOC)
		b = mle.AppendTLV(b, mle.TLVNetworkData, p.netData...)
		b = append(b, mle.TLVActiveTimestamp, 8, 0, 0, 0, 0, 0, 1, 0, 0)
		p.attached = true
		p.sendMLE(mle.CmdChildIDResponse, b)
	case mle.CmdChildUpdateRequest:
		p.update = append([]byte(nil), tlvs...)
		var b []byte
		b = mle.AppendU16(b, mle.TLVSourceAddress, parentRLOC)
		b = mle.AppendTLV(b, mle.TLVMode, mode)
		b = p.leader.Append(b)
		if p.status {
			b = mle.AppendTLV(b, mle.TLVStatus, 1)
		}
		p.sendMLE(mle.CmdChildUpdateResponse, b)
	case mle.CmdDataRequest:
		var b []byte
		b = mle.AppendU16(b, mle.TLVSourceAddress, parentRLOC)
		b = p.leader.Append(b)
		b = mle.AppendTLV(b, mle.TLVNetworkData, p.netData...)
		p.sendMLE(mle.CmdDataResponse, b)
	}
}

var (
	parentLL = sixlowpan.LinkLocal(sixlowpan.IIDFromExt(parentExt))
	childLL  = sixlowpan.LinkLocal(sixlowpan.IIDFromExt(childExt))
)

func (p *parent) sendMLE(cmd mle.Command, tlvs []byte) {
	h := mle.Header{FrameCounter: p.mleCtr, KeySeq: p.keySeq}
	p.mleCtr++
	msg := h.AppendHeader(make([]byte, 0, 1024))
	msg = append(append(msg, byte(cmd)), tlvs...)
	out, err := mle.Seal(p.mleBlk, msg, &parentLL, &childLL, parentExt)
	if err != nil {
		p.t.Fatal(err)
	}
	p.send(packet(parentLL, childLL, lneto.IPProtoUDP, 255, mle.Port, mle.Port, out), false)
}

// packet builds an IPv6 packet with UDP or ICMPv6 and sets its checksum.
func packet(src, dst [16]byte, proto lneto.IPProto, hop uint8, sp, dp uint16, payload []byte) []byte {
	n := len(payload)
	if proto == lneto.IPProtoUDP {
		n += udpHeaderLen
	}
	pkt := make([]byte, ipHeaderLen+n)
	ip, _ := ipv6.NewFrame(pkt)
	ip.SetVersionTrafficAndFlow(6, 0, 0)
	ip.SetPayloadLength(uint16(n))
	ip.SetNextHeader(proto)
	ip.SetHopLimit(hop)
	*ip.SourceAddr(), *ip.DestinationAddr() = src, dst
	b := pkt[ipHeaderLen:]
	ck := 2
	if proto == lneto.IPProtoUDP {
		binary.BigEndian.PutUint16(b, sp)
		binary.BigEndian.PutUint16(b[2:], dp)
		binary.BigEndian.PutUint16(b[4:], uint16(n))
		copy(b[udpHeaderLen:], payload)
		ck = 6
	} else {
		copy(b, payload)
	}
	binary.BigEndian.PutUint16(b[ck:], lneto.NeverZeroSum(checksum(&src, &dst, proto, b)))
	return pkt
}

// send fragments pkt into frames for the child.
func (p *parent) send(pkt []byte, secure bool) {
	ip, _ := ipv6.NewFrame(pkt)
	dst := ip.DestinationAddr()
	macSrc := ieee802154.ExtAddress(testPAN, parentExt)
	if *ip.SourceAddr() != parentLL {
		macSrc = ieee802154.ShortAddress(testPAN, parentRLOC)
	}
	macDst := ieee802154.ExtAddress(testPAN, childExt)
	if p.attached && *dst != childLL {
		macDst = ieee802154.ShortAddress(testPAN, childRLOC)
	}
	if err := p.frag.Init(pkt, &macSrc, &macDst, p.ctx(), p.tag); err != nil {
		p.t.Fatal(err)
	}
	p.tag++
	var out [ieee802154.MaxFrame]byte
	for {
		h := ieee802154.Header{Type: ieee802154.FrameData, Version: ieee802154.Version2006, PANIDCompression: true,
			AckRequest: true, Dst: macDst, Src: macSrc, SecurityEnabled: secure,
			Security: ieee802154.Security{Level: 5, KeyIDMode: 1, KeyIndex: mle.KeyIndex(p.keySeq), FrameCounter: p.macCtr}}
		max := ieee802154.MaxFrame - h.Len()
		if secure {
			max -= 4
		}
		n, err := p.frag.Next(out[:max])
		if err != nil {
			p.t.Fatal(err)
		}
		if n == 0 {
			return
		}
		if secure {
			p.macCtr++
			err = p.mac.SendSecured(&h, out[:n], p.macBlk)
			p.lastSecure = append([]byte(nil), p.toChild[len(p.toChild)-1]...)
		} else {
			err = p.mac.Send(&h, out[:n])
		}
		if err != nil {
			p.t.Fatal(err)
		}
	}
}

// run calls Process until the parent has nothing left to send.
func run(t *testing.T, d *Device, p *parent) {
	t.Helper()
	for range 50 {
		if len(p.toChild) == 0 {
			return
		}
		if err := d.Process(time.Millisecond); err != nil {
			t.Fatal(err)
		}
	}
}

func TestAttach(t *testing.T) {
	d, p := attach(t)
	if !d.Attached() || d.RLOC16() != childRLOC || d.KeySequence() != parentSeq {
		t.Fatalf("attached %v rloc %x key %d", d.Attached(), d.RLOC16(), d.KeySequence())
	}
	if p.cmds[0] != mle.CmdParentRequest {
		t.Fatalf("commands %v", p.cmds)
	}

	tlvs := p.childID
	if v, _ := mle.Find(tlvs, mle.TLVMode); len(v) != 1 || v[0] != mode {
		t.Errorf("mode % x", v)
	}
	if v, _ := mle.FindU32(tlvs, mle.TLVTimeout); v != 240 {
		t.Errorf("timeout %d", v)
	}
	if v, _ := mle.Find(tlvs, mle.TLVRequest); !bytes.Equal(v, []byte{mle.TLVAddress16, mle.TLVNetworkData}) {
		t.Errorf("TLV request % x", v)
	}
	if v, _ := mle.Find(tlvs, mle.TLVActiveTimestamp); len(v) != 8 || binary.BigEndian.Uint64(v) != 1<<16 {
		t.Errorf("active timestamp % x", v)
	}
	mleid := d.MeshLocalEID()
	if [8]byte(mleid[:8]) != mlPrefix {
		t.Fatalf("ML-EID % x", mleid)
	}
	want := append([]byte{0x80}, mleid[8:]...)
	if v, _ := mle.Find(tlvs, mle.TLVAddressRegistration); !bytes.Equal(v, want) {
		t.Errorf("address registration % x", v)
	}

	addrs := d.Addresses()
	if len(addrs) != 4 || addrs[0] != childLL || addrs[1] != mleid ||
		addrs[2] != sixlowpan.Addr(mlPrefix, sixlowpan.IIDFromShort(childRLOC)) || [8]byte(addrs[3][:8]) != omr {
		t.Fatalf("addresses % x", addrs)
	}

	// The SLAAC address goes to the parent in a Child Update Request.
	if p.update == nil {
		t.Fatal("no child update")
	}
	v, _ := mle.Find(p.update, mle.TLVAddressRegistration)
	want = append(want, 0x81)
	want = append(want, addrs[3][8:]...)
	if !bytes.Equal(v, want) {
		t.Errorf("update registration % x want % x", v, want)
	}
	run(t, d, p)
	if d.updateTries != 0 {
		t.Error("child update response not taken")
	}
}

func TestAttachNoParent(t *testing.T) {
	p := newParent(t)
	p.silent = true
	d := New(childRadio{p}, childExt, Config{Dataset: testDataset()})
	if err := d.Attach(); err != ErrNoParent {
		t.Fatalf("got %v", err)
	}
	if d.Attached() || d.Process(0) != ErrNotAttached {
		t.Fatal("attached without a parent")
	}
	if err := d.SendUDP(childLL, 1, 1, nil); err != ErrNotAttached {
		t.Fatalf("send got %v", err)
	}
}

func TestUDP(t *testing.T) {
	d, p := attach(t)
	run(t, d, p)
	var got []byte
	var from [16]byte
	var port uint16
	d.HandleUDP(1234, func(src [16]byte, srcPort uint16, payload []byte) {
		got, from, port = append([]byte(nil), payload...), src, srcPort
	})
	peer := sixlowpan.Addr(omr, 0xabcdef)
	big := make([]byte, 300)
	for i := range big {
		big[i] = byte(i)
	}
	for _, payload := range [][]byte{[]byte("hello"), big} {
		got = nil
		p.send(packet(peer, d.Addresses()[3], lneto.IPProtoUDP, 64, 5683, 1234, payload), true)
		run(t, d, p)
		if !bytes.Equal(got, payload) || from != peer || port != 5683 {
			t.Fatalf("handler got %d bytes from % x port %d", len(got), from, port)
		}
	}

	// Unsecured data and replays are dropped.
	got = nil
	p.send(packet(peer, d.Addresses()[3], lneto.IPProtoUDP, 64, 5683, 1234, []byte("no")), false)
	run(t, d, p)
	p.toChild = append(p.toChild, p.lastSecure)
	run(t, d, p)
	if got != nil {
		t.Fatalf("got %q", got)
	}

	for _, payload := range [][]byte{[]byte("hi"), big} {
		p.udp = nil
		if err := d.SendUDP(peer, 5683, 1234, payload); err != nil {
			t.Fatal(err)
		}
		if len(p.udp) != 1 {
			t.Fatal("parent got no UDP")
		}
		ip, _ := ipv6.NewFrame(p.udp[0])
		u := p.udp[0][ipHeaderLen:]
		if *ip.SourceAddr() != d.Addresses()[3] || *ip.DestinationAddr() != peer || !bytes.Equal(u[udpHeaderLen:], payload) {
			t.Fatalf("parent got % x", p.udp[0])
		}
	}

	// Mesh-local destinations use the ML-EID.
	p.udp = nil
	d.SendUDP(sixlowpan.Addr(mlPrefix, 7), 1, 2, []byte("x"))
	if ip, _ := ipv6.NewFrame(p.udp[0]); *ip.SourceAddr() != d.MeshLocalEID() {
		t.Fatal("mesh-local source")
	}
	if err := d.SendUDP(peer, 1, 1, make([]byte, 1300)); err != ErrTooBig {
		t.Fatalf("big got %v", err)
	}
	for range maxHandlers {
		d.HandleUDP(1, nil)
	}
	if d.HandleUDP(2, nil) != ErrHandlers {
		t.Fatal("too many handlers")
	}
}

func TestPing(t *testing.T) {
	d, p := attach(t)
	run(t, d, p)
	peer := sixlowpan.Addr(omr, 0x99)
	req := []byte{128, 0, 0, 0, 0x12, 0x34, 0, 1, 'p', 'i', 'n', 'g'}
	for _, dst := range [][16]byte{d.MeshLocalEID(), {0xff, 0x03, 15: 1}} {
		p.echo = nil
		p.send(packet(peer, dst, lneto.IPProtoIPv6ICMP, 64, 0, 0, req), true)
		run(t, d, p)
		if len(p.echo) != 1 {
			t.Fatal("no echo reply")
		}
		ip, _ := ipv6.NewFrame(p.echo[0])
		b := p.echo[0][ipHeaderLen:]
		if b[0] != 129 || !bytes.Equal(b[4:], req[4:]) || *ip.DestinationAddr() != peer {
			t.Fatalf("reply % x", p.echo[0])
		}
		if dst[0] == 0xff && *ip.SourceAddr() != d.Addresses()[3] {
			t.Fatalf("multicast reply source % x", ip.SourceAddr())
		}
	}
	p.echo = nil
	p.send(packet(peer, sixlowpan.Addr(omr, 0x98), lneto.IPProtoIPv6ICMP, 64, 0, 0, req), true)
	run(t, d, p)
	if len(p.echo) != 0 {
		t.Fatal("replied for another address")
	}
}

func TestKeepAlive(t *testing.T) {
	defer func(w time.Duration) { updateWait = w }(updateWait)
	updateWait = time.Millisecond
	p := newParent(t)
	d := New(childRadio{p}, childExt, Config{Dataset: testDataset(), Timeout: 30 * time.Millisecond})
	if err := d.Attach(); err != nil {
		t.Fatal(err)
	}
	run(t, d, p)
	p.cmds = nil
	time.Sleep(15 * time.Millisecond)
	d.Process(time.Millisecond)
	if len(p.cmds) != 1 || p.cmds[0] != mle.CmdChildUpdateRequest {
		t.Fatalf("commands %v", p.cmds)
	}
	run(t, d, p)

	p.silent = true
	var err error
	for range 100 {
		time.Sleep(2 * time.Millisecond)
		if err = d.Process(time.Millisecond); err != nil {
			break
		}
	}
	if err != ErrDetached || d.Attached() {
		t.Fatalf("got %v", err)
	}
}

func TestStatusDetaches(t *testing.T) {
	d, p := attach(t)
	run(t, d, p)
	p.status = true
	d.sendChildUpdate()
	if err := d.Process(time.Millisecond); err != ErrDetached {
		t.Fatalf("got %v", err)
	}
}

func TestNetworkDataUpdate(t *testing.T) {
	d, p := attach(t)
	run(t, d, p)
	newOMR := [8]byte{0xfd, 0x99, 0, 0, 0, 0, 0, 1}
	nd := []byte{1<<1 | 1, 0, 0, 64}
	nd = append(nd, newOMR[:]...)
	nd = append(nd, 2<<1|1, 4, parentRLOC>>8, parentRLOC&0xff, 0x31, 0x00)
	nd[1] = byte(len(nd) - 2)
	p.netData = append(networkData(0), nd...)
	p.leader.DataVersion++

	// A Data Response without network data makes the device ask for it.
	var b []byte
	b = mle.AppendU16(b, mle.TLVSourceAddress, parentRLOC)
	b = p.leader.Append(b)
	p.sendMLE(mle.CmdDataResponse, b)
	p.cmds = nil
	run(t, d, p)
	if len(p.cmds) == 0 || p.cmds[0] != mle.CmdDataRequest {
		t.Fatalf("commands %v", p.cmds)
	}
	addrs := d.Addresses()
	if len(addrs) != 5 || [8]byte(addrs[4][:8]) != newOMR {
		t.Fatalf("addresses % x", addrs)
	}
	// The new address is registered in full since it has no context.
	d.Process(time.Millisecond)
	v, _ := mle.Find(p.update, mle.TLVAddressRegistration)
	if !bytes.Contains(v, append([]byte{0}, addrs[4][:]...)) {
		t.Fatalf("registration % x", v)
	}
}

func TestChildUpdateFromParent(t *testing.T) {
	d, p := attach(t)
	run(t, d, p)
	p.cmds = nil
	var b []byte
	b = mle.AppendU16(b, mle.TLVSourceAddress, parentRLOC)
	b = p.leader.Append(b)
	b = mle.AppendTLV(b, mle.TLVChallenge, 1, 2, 3, 4, 5, 6, 7, 8)
	p.sendMLE(mle.CmdChildUpdateRequest, b)
	p.silent = true
	run(t, d, p)
	if len(p.cmds) != 1 || p.cmds[0] != mle.CmdChildUpdateResponse {
		t.Fatalf("commands %v", p.cmds)
	}
}

func TestKeyRotation(t *testing.T) {
	d, p := attach(t)
	run(t, d, p)
	got := false
	d.HandleUDP(1234, func([16]byte, uint16, []byte) { got = true })
	p.setKeys(parentSeq + 1)
	p.macCtr = 0
	p.send(packet(sixlowpan.Addr(omr, 1), d.MeshLocalEID(), lneto.IPProtoUDP, 64, 1, 1234, []byte("k")), true)
	run(t, d, p)
	if !got || d.KeySequence() != parentSeq+1 {
		t.Fatalf("got %v key %d", got, d.KeySequence())
	}
	// The device now sends with the new key and counters from zero.
	p.childMAC = 0
	if err := d.SendUDP(sixlowpan.Addr(omr, 1), 1, 1, []byte("x")); err != nil {
		t.Fatal(err)
	}
	if d.FrameCounter() != 1 {
		t.Fatalf("frame counter %d after rotation", d.FrameCounter())
	}

	// A key two steps ahead is not taken.
	got = false
	p.setKeys(parentSeq + 3)
	p.send(packet(sixlowpan.Addr(omr, 1), d.MeshLocalEID(), lneto.IPProtoUDP, 64, 1, 1234, []byte("k")), true)
	run(t, d, p)
	if got {
		t.Fatal("frame with an unknown key taken")
	}
}

func TestDataset(t *testing.T) {
	hex := "0e080000000000010000" + "000300000f" + "0102face" + "0208dead00beef00cafe" +
		"0708fddead00beef0000" + "051000112233445566778899aabbccddeeff" + "030a4f70656e546872656164" + "0c0402a0f7f8"
	ds, err := ParseDatasetHex(hex)
	if err != nil {
		t.Fatal(err)
	}
	want := Dataset{Channel: 15, PANID: 0xface, ExtPANID: 0xdead00beef00cafe, NetworkName: "OpenThread",
		NetworkKey: testKey, MeshLocalPrefix: mlPrefix, ActiveTimestamp: 1 << 16}
	if ds != want {
		t.Fatalf("got %+v", ds)
	}
	for _, bad := range []string{"zz", "0003000010" + hex[10:], hex[:len(hex)-2], "0102face"} {
		if _, err := ParseDatasetHex(bad); err != ErrDataset {
			t.Errorf("%s got %v", bad, err)
		}
	}
}

func TestRestartFrameCounter(t *testing.T) {
	d, p := attach(t)
	run(t, d, p)
	for range 8 {
		d.sendChildUpdate()
		run(t, d, p)
	}
	saved := d.FrameCounter()

	// Without the saved counter the parent drops the messages as replays.
	if err := New(childRadio{p}, childExt, Config{Dataset: testDataset()}).Attach(); err != ErrNoParent || p.dups == 0 {
		t.Fatalf("got %v with %d dropped", err, p.dups)
	}

	p.dups = 0
	d = New(childRadio{p}, childExt, Config{Dataset: testDataset(), FrameCounter: saved, KeySequence: parentSeq})
	if err := d.Attach(); err != nil || p.dups != 0 {
		t.Fatalf("got %v with %d dropped", err, p.dups)
	}
	if v, _ := mle.FindU32(p.childID, mle.TLVLinkFrameCounter); v != saved || d.KeySequence() != parentSeq {
		t.Fatalf("link frame counter %d key %d", v, d.KeySequence())
	}
	if d.FrameCounter() < saved {
		t.Fatalf("frame counter %d", d.FrameCounter())
	}

	// Taking a newer key sequence of the network on attach keeps the counters.
	p = newParent(t)
	d = New(childRadio{p}, childExt, Config{Dataset: testDataset(), FrameCounter: 100, KeySequence: parentSeq - 1})
	if err := d.Attach(); err != nil || d.KeySequence() != parentSeq || d.FrameCounter() < 100 {
		t.Fatalf("got %v key %d counter %d", err, d.KeySequence(), d.FrameCounter())
	}
}
