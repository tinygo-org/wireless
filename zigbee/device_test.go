package zigbee

import (
	"bytes"
	"encoding/binary"
	"os"
	"testing"
	"time"

	"tinygo.org/x/wireless/ieee802154"
	"tinygo.org/x/wireless/zigbee/aps"
	"tinygo.org/x/wireless/zigbee/nwk"
	"tinygo.org/x/wireless/zigbee/security"
	"tinygo.org/x/wireless/zigbee/zcl"
	"tinygo.org/x/wireless/zigbee/zdo"
)

const (
	devExt    = 0x1122334455667788
	coordExt  = 0x00124b0001020304
	testPAN   = 0x1a62
	testShort = 0x4c2a
	testCh    = 15
	extPAN    = 0xdddddddddddddddd
)

var testNetKey = [16]byte{1, 3, 5, 7, 9, 11, 13, 15, 0, 2, 4, 6, 8, 10, 12, 13}

type sentFrame struct {
	nwk     nwk.Header
	aps     aps.Header
	payload []byte
}

// coordinator is a fake Zigbee coordinator behind the ieee802154.Radio interface.
type coordinator struct {
	t         *testing.T
	channel   uint8
	pending   bool
	assocReq  bool
	rxq       [][]byte
	sent      []sentFrame
	macSeq    uint8
	nwkSeq    uint8
	apsCtr    uint8
	nwkCtr    uint32
	netCipher security.AuxHeader
}

func (c *coordinator) SetChannel(ch uint8) error { c.channel = ch; return nil }
func (c *coordinator) SetPANID(uint16)           {}
func (c *coordinator) SetShortAddr(uint16)       {}
func (c *coordinator) SetExtAddr(uint64)         {}
func (c *coordinator) AckFramePending() bool     { return c.pending }

func (c *coordinator) Receive(buf []byte, timeout time.Duration) (ieee802154.RxInfo, error) {
	if len(c.rxq) == 0 {
		return ieee802154.RxInfo{}, ieee802154.ErrTimeout
	}
	f := c.rxq[0]
	c.rxq = c.rxq[1:]
	writePcap(f)
	return ieee802154.RxInfo{Length: copy(buf, f), RSSI: -50, LQI: 180}, nil
}

func (c *coordinator) Transmit(frame []byte, cca bool) error {
	writePcap(frame)
	var f ieee802154.Frame
	if err := f.Decode(frame); err != nil {
		c.t.Fatalf("device sent bad frame % x", frame)
	}
	c.pending = false
	switch f.Type {
	case ieee802154.FrameCommand:
		switch ieee802154.CommandID(f.Payload[0]) {
		case ieee802154.CmdBeaconRequest:
			if c.channel == testCh {
				c.queueBeacon()
			}
		case ieee802154.CmdAssociationRequest:
			c.assocReq = true
		case ieee802154.CmdDataRequest:
			if c.assocReq {
				c.assocReq = false
				c.pending = true
				c.queueMAC(ieee802154.Header{Type: ieee802154.FrameCommand, PANIDCompression: true,
					Dst: ieee802154.ExtAddress(testPAN, devExt), Src: ieee802154.ExtAddress(testPAN, coordExt)},
					[]byte{byte(ieee802154.CmdAssociationResponse), testShort & 0xff, testShort >> 8, 0})
				c.queueTransportKey()
			}
		}
	case ieee802154.FrameData:
		c.recordData(f.Payload)
	}
	return nil
}

func (c *coordinator) queueMAC(h ieee802154.Header, payload []byte) {
	h.Seq = c.macSeq
	c.macSeq++
	var b [ieee802154.MaxFrame]byte
	n, err := ieee802154.EncodeFrame(b[:], &h, payload)
	if err != nil {
		c.t.Fatal(err)
	}
	c.rxq = append(c.rxq, append([]byte(nil), b[:n]...))
}

func (c *coordinator) queueBeacon() {
	var p [64]byte
	zb := append([]byte{0x00, 0x22, 0x84}, 0xdd, 0xdd, 0xdd, 0xdd, 0xdd, 0xdd, 0xdd, 0xdd, 0xff, 0xff, 0xff, 0x00)
	n, _ := ieee802154.EncodeBeacon(p[:], ieee802154.Superframe{BeaconOrder: 15, SuperframeOrder: 15,
		FinalCAPSlot: 15, PANCoordinator: true, AssociationPermit: true}, zb)
	c.queueMAC(ieee802154.Header{Type: ieee802154.FrameBeacon, Src: ieee802154.ShortAddress(testPAN, 0)}, p[:n])
}

func (c *coordinator) macData(nwkFrame []byte) {
	c.queueMAC(ieee802154.Header{Type: ieee802154.FrameData, PANIDCompression: true,
		Dst: ieee802154.ShortAddress(testPAN, testShort), Src: ieee802154.ShortAddress(testPAN, 0)}, nwkFrame)
}

// queueTransportKey sends the network key with APS security under the key
// transport key, as a trust center does on join.
func (c *coordinator) queueTransportKey() {
	b := make([]byte, 0, ieee802154.MaxFrame)
	nh := nwk.Header{Type: nwk.FrameData, Version: nwk.ProtocolVersion, Dst: testShort, Src: 0, Radius: 1, Seq: c.nwkSeq}
	c.nwkSeq++
	b = b[:nh.Len()]
	nh.Encode(b)
	apsOff := len(b)
	ah := aps.Header{Type: aps.FrameCommand, Security: true, Counter: c.apsCtr}
	c.apsCtr++
	b = b[:apsOff+ah.Len()]
	ah.Encode(b[apsOff:])
	auxOff := len(b)
	aux := security.AuxHeader{KeyID: security.KeyKeyTransport, ExtNonce: true, FrameCounter: 1, Source: coordExt}
	b = b[:auxOff+aux.Len()]
	aux.Encode(b[auxOff:])
	payOff := len(b)
	tk := aps.TransportKey{KeyType: aps.KeyStandardNwk, Key: testNetKey, Dst: devExt, Src: coordExt}
	b = b[:payOff+35]
	tk.Encode(b[payOff:])
	ktk := security.KeyTransportKey(&security.SoftBlock{}, &security.DefaultTCLinkKey)
	apsFrame, err := security.Seal(security.NewSoftBlock(&ktk), b[apsOff:], auxOff-apsOff, payOff-apsOff, coordExt)
	if err != nil {
		c.t.Fatal(err)
	}
	c.macData(b[:apsOff+len(apsFrame)])
}

// queueAPS sends an APS data frame with NWK security, with the given NWK
// frame counter. A zero counter takes the next one.
func (c *coordinator) queueAPS(ah aps.Header, payload []byte, counter uint32) {
	if counter == 0 {
		c.nwkCtr++
		counter = c.nwkCtr
	}
	b := make([]byte, 0, ieee802154.MaxFrame)
	nh := nwk.Header{Type: nwk.FrameData, Version: nwk.ProtocolVersion, Security: true, Dst: testShort, Src: 0, Radius: 30, Seq: c.nwkSeq}
	c.nwkSeq++
	b = b[:nh.Len()]
	nh.Encode(b)
	auxOff := len(b)
	aux := security.AuxHeader{KeyID: security.KeyNetwork, ExtNonce: true, FrameCounter: counter, Source: coordExt}
	b = b[:auxOff+aux.Len()]
	aux.Encode(b[auxOff:])
	payOff := len(b)
	b = b[:payOff+ah.Len()]
	ah.Encode(b[payOff:])
	b = append(b, payload...)
	f, err := security.Seal(security.NewSoftBlock(&testNetKey), b, auxOff, payOff, coordExt)
	if err != nil {
		c.t.Fatal(err)
	}
	c.macData(f)
}

func (c *coordinator) recordData(p []byte) {
	var nh nwk.Header
	n, err := nh.Decode(p)
	if err != nil || !nh.Security {
		c.t.Fatalf("bad NWK frame % x", p)
	}
	var aux security.AuxHeader
	an, err := aux.Decode(p[n:])
	if err != nil || aux.Source != devExt || aux.KeyID != security.KeyNetwork {
		c.t.Fatalf("bad aux header % x", p[n:])
	}
	out, err := security.Open(security.NewSoftBlock(&testNetKey), append([]byte(nil), p...), n, n+an, aux.Source)
	if err != nil {
		c.t.Fatalf("device frame: %v", err)
	}
	s := sentFrame{nwk: nh, payload: out[n+an:]}
	if nh.Type == nwk.FrameData {
		m, err := s.aps.Decode(s.payload)
		if err != nil {
			c.t.Fatal(err)
		}
		s.payload = s.payload[m:]
	}
	c.sent = append(c.sent, s)
}

func (c *coordinator) take() []sentFrame {
	s := c.sent
	c.sent = nil
	return s
}

func newTestDevice(t *testing.T) (*Device, *coordinator, *zcl.OnOff) {
	c := &coordinator{t: t}
	onoff := &zcl.OnOff{}
	d := New(c, devExt, Config{
		JoinTimeout: time.Second,
		Endpoints: []Endpoint{{
			ID: 1, Profile: aps.ProfileHA, DeviceID: 0x0100,
			Clusters: []zcl.Cluster{&zcl.Basic{ManufacturerName: "TinyGo", ModelID: "light"}, onoff},
		}},
	})
	if err := d.Join(); err != nil {
		t.Fatal(err)
	}
	return d, c, onoff
}

func TestJoin(t *testing.T) {
	d, c, _ := newTestDevice(t)
	if !d.Joined() || d.NWKAddr() != testShort || d.PANID() != testPAN || d.Channel() != testCh || d.ExtPANID() != extPAN {
		t.Fatalf("joined %v addr %x pan %x ch %d", d.Joined(), d.NWKAddr(), d.PANID(), d.Channel())
	}
	sent := c.take()
	if len(sent) != 2 {
		t.Fatalf("sent %d frames after join", len(sent))
	}
	a := sent[0]
	want := zdo.AppendDeviceAnnounce(nil, a.payload[0], testShort, devExt, 0x8c)
	if a.nwk.Dst != nwk.BroadcastRxOnWhenIdle || a.aps.Cluster != zdo.DeviceAnnounce ||
		a.aps.Delivery != aps.Broadcast || !bytes.Equal(a.payload, want) {
		t.Fatalf("announce %+v % x", a.aps, a.payload)
	}
	if e := sent[1]; e.nwk.Type != nwk.FrameCommand || e.nwk.Dst != 0 || e.payload[0] != nwk.CmdEndDeviceTimeout {
		t.Fatalf("end device timeout %+v % x", e.nwk, e.payload)
	}
}

// countBlock stands in for a hardware AES.
type countBlock struct {
	security.SoftBlock
	n *int
}

func (b *countBlock) Encrypt(dst, src *[security.BlockSize]byte) {
	*b.n++
	b.SoftBlock.Encrypt(dst, src)
}

func TestJoinNewBlock(t *testing.T) {
	c := &coordinator{t: t}
	n := 0
	d := New(c, devExt, Config{
		JoinTimeout: time.Second,
		NewBlock:    func() security.Block { return &countBlock{n: &n} },
	})
	if err := d.Join(); err != nil {
		t.Fatal(err)
	}
	if n == 0 {
		t.Fatal("NewBlock not used")
	}
}

func TestOnOffCommand(t *testing.T) {
	d, c, onoff := newTestDevice(t)
	c.take()
	ah := aps.Header{Type: aps.FrameData, AckRequest: true, DstEndpoint: 1, Cluster: zcl.ClusterOnOff,
		Profile: aps.ProfileHA, SrcEndpoint: 1, Counter: 40}
	c.queueAPS(ah, []byte{0x01, 0x10, 0x01}, 0)
	if err := d.Process(time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if !onoff.On() {
		t.Fatal("light is off")
	}
	sent := c.take()
	if len(sent) != 3 {
		t.Fatalf("sent %d frames", len(sent))
	}
	if ack := sent[0]; ack.aps.Type != aps.FrameAck || ack.aps.Counter != 40 || ack.aps.Cluster != zcl.ClusterOnOff {
		t.Errorf("ack %+v", ack.aps)
	}
	if dr := sent[1]; dr.aps.Cluster != zcl.ClusterOnOff || !bytes.Equal(dr.payload, []byte{0x18, 0x10, zcl.CmdDefaultRsp, 0x01, 0x00}) {
		t.Errorf("default response % x", dr.payload)
	}
	r := sent[2]
	if r.aps.DstEndpoint != 1 || !r.aps.AckRequest || !bytes.Equal(r.payload[2:], []byte{zcl.CmdReportAttributes, 0, 0, zcl.TypeBool, 1}) {
		t.Errorf("report %+v % x", r.aps, r.payload)
	}

	// The same APS counter again is a retry and must not toggle twice.
	ah.Counter = 41
	c.queueAPS(ah, []byte{0x11, 0x11, 0x02}, 0)
	c.queueAPS(ah, []byte{0x11, 0x11, 0x02}, 0)
	d.Process(time.Millisecond)
	d.Process(time.Millisecond)
	if onoff.On() {
		t.Fatal("toggle did not turn the light off")
	}
	if sent := c.take(); len(sent) != 3 {
		t.Fatalf("toggle and retry sent %d frames, want 2 ACKs and a report", len(sent))
	}

	// An old NWK frame counter is a replay.
	ah.Counter = 42
	c.queueAPS(ah, []byte{0x11, 0x12, 0x01}, 1)
	d.Process(time.Millisecond)
	if onoff.On() || len(c.take()) != 0 {
		t.Fatal("replayed frame was handled")
	}
}

func TestZDORequests(t *testing.T) {
	d, c, _ := newTestDevice(t)
	c.take()
	var lastErr error
	zdoReq := func(cluster uint16, payload ...byte) sentFrame {
		t.Helper()
		c.queueAPS(aps.Header{Type: aps.FrameData, Cluster: cluster, Profile: aps.ProfileZDO, Counter: c.apsCtr}, payload, 0)
		c.apsCtr++
		lastErr = d.Process(time.Millisecond)
		sent := c.take()
		if len(sent) != 1 || sent[0].aps.Cluster != cluster|zdo.Response {
			t.Fatalf("cluster %#x sent %+v", cluster, sent)
		}
		return sent[0]
	}
	nd := zdoReq(zdo.NodeDescReq, 7, testShort&0xff, testShort>>8)
	if want := []byte{7, 0, testShort & 0xff, testShort >> 8, 0x02, 0x40, 0x8c}; !bytes.Equal(nd.payload[:7], want) {
		t.Errorf("node descriptor % x", nd.payload)
	}
	ep := zdoReq(zdo.ActiveEPReq, 8, testShort&0xff, testShort>>8)
	if !bytes.Equal(ep.payload, []byte{8, 0, testShort & 0xff, testShort >> 8, 1, 1}) {
		t.Errorf("active endpoints % x", ep.payload)
	}
	sd := zdoReq(zdo.SimpleDescReq, 9, testShort&0xff, testShort>>8, 1)
	want := []byte{9, 0, testShort & 0xff, testShort >> 8, 12, 1, 0x04, 0x01, 0x00, 0x01, 0, 2, 0x00, 0x00, 0x06, 0x00, 0}
	if !bytes.Equal(sd.payload, want) {
		t.Errorf("simple descriptor % x", sd.payload)
	}
	un := zdoReq(zdo.MgmtLqiReq, 10, 0)
	if !bytes.Equal(un.payload, []byte{10, zdo.NotSupported}) {
		t.Errorf("unsupported % x", un.payload)
	}
	lv := zdoReq(zdo.MgmtLeaveReq, 11, 0, 0, 0, 0, 0, 0, 0, 0, 0)
	if !bytes.Equal(lv.payload, []byte{11, 0}) {
		t.Errorf("leave % x", lv.payload)
	}
	if lastErr != ErrLeft || d.Joined() {
		t.Fatalf("after leave got %v", lastErr)
	}
}

func TestReadAttributesAndReporting(t *testing.T) {
	d, c, onoff := newTestDevice(t)
	c.take()
	c.queueAPS(aps.Header{Type: aps.FrameData, DstEndpoint: 1, Cluster: zcl.ClusterBasic, Profile: aps.ProfileHA,
		SrcEndpoint: 1, Counter: 50}, []byte{0x00, 0x20, zcl.CmdReadAttributes, 0x05, 0x00}, 0)
	d.Process(time.Millisecond)
	sent := c.take()
	want := []byte{0x18, 0x20, zcl.CmdReadAttributesRsp, 0x05, 0x00, 0x00, zcl.TypeCharString, 5, 'l', 'i', 'g', 'h', 't'}
	if len(sent) != 1 || !bytes.Equal(sent[0].payload, want) {
		t.Fatalf("read attributes %+v", sent)
	}

	// Configure reporting to endpoint 2, then a local change reports there.
	c.queueAPS(aps.Header{Type: aps.FrameData, DstEndpoint: 1, Cluster: zcl.ClusterOnOff, Profile: aps.ProfileHA,
		SrcEndpoint: 2, Counter: 51}, []byte{0x00, 0x21, zcl.CmdConfigureReporting, 0, 0, 0, zcl.TypeBool, 0, 0, 0x2c, 0x01}, 0)
	d.Process(time.Millisecond)
	if sent := c.take(); len(sent) != 1 || !bytes.Equal(sent[0].payload, []byte{0x18, 0x21, zcl.CmdConfigureReportingRsp, 0}) {
		t.Fatalf("configure reporting %+v", sent)
	}
	onoff.Set(true)
	d.Process(time.Millisecond)
	sent = c.take()
	if len(sent) != 1 || sent[0].aps.DstEndpoint != 2 || sent[0].payload[2] != zcl.CmdReportAttributes {
		t.Fatalf("report %+v", sent)
	}

	// The 300 s max interval sends a report once it is due.
	if d.nCfgs != 1 || d.cfgs[0].max != 300*time.Second {
		t.Fatalf("reporting configs %+v", d.cfgs[:d.nCfgs])
	}
	d.cfgs[0].next = time.Now()
	d.Process(time.Millisecond)
	if sent := c.take(); len(sent) != 1 || sent[0].payload[2] != zcl.CmdReportAttributes {
		t.Fatalf("periodic report %+v", sent)
	}
	d.Process(time.Millisecond)
	if sent := c.take(); len(sent) != 0 {
		t.Fatalf("report sent again %+v", sent)
	}

	// A max interval of 0xffff stops periodic reports.
	c.queueAPS(aps.Header{Type: aps.FrameData, DstEndpoint: 1, Cluster: zcl.ClusterOnOff, Profile: aps.ProfileHA,
		SrcEndpoint: 2, Counter: 53}, []byte{0x00, 0x23, zcl.CmdConfigureReporting, 0, 0, 0, zcl.TypeBool, 0, 0, 0xff, 0xff}, 0)
	d.Process(time.Millisecond)
	if c.take(); d.nCfgs != 0 {
		t.Fatalf("reporting configs %+v", d.cfgs[:d.nCfgs])
	}

	// An unknown cluster gets a default response.
	c.queueAPS(aps.Header{Type: aps.FrameData, DstEndpoint: 1, Cluster: 0x0300, Profile: aps.ProfileHA,
		SrcEndpoint: 1, Counter: 52}, []byte{0x01, 0x22, 0x00}, 0)
	d.Process(time.Millisecond)
	if sent := c.take(); len(sent) != 1 || !bytes.Equal(sent[0].payload, []byte{0x18, 0x22, zcl.CmdDefaultRsp, 0x00, byte(zcl.UnsupClusterCommand)}) {
		t.Fatalf("unknown cluster %+v", sent)
	}
}

func TestJoinNoNetwork(t *testing.T) {
	c := &coordinator{t: t}
	d := New(c, devExt, Config{Channels: 1 << 11})
	if err := d.Join(); err != ErrNoNetwork {
		t.Fatalf("got %v", err)
	}
	if err := d.Process(time.Millisecond); err != ErrNotJoined {
		t.Fatalf("process got %v", err)
	}
}

// writePcap adds a frame to the file in ZIGBEE_PCAP, to check the frames with
// Wireshark. The link type 230 is IEEE 802.15.4 without FCS.
func writePcap(frame []byte) {
	name := os.Getenv("ZIGBEE_PCAP")
	if name == "" {
		return
	}
	f, err := os.OpenFile(name, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	if st, _ := f.Stat(); st.Size() == 0 {
		binary.Write(f, binary.LittleEndian, [6]uint32{0xa1b2c3d4, 0x00040002, 0, 0, 0xffff, 230})
	}
	binary.Write(f, binary.LittleEndian, [4]uint32{0, 0, uint32(len(frame)), uint32(len(frame))})
	f.Write(frame)
}

// TestESPTransportKey uses a Transport Key frame captured from an esp-zigbee-lib
// v2 trust center, which sends all ones as the source address.
func TestESPTransportKey(t *testing.T) {
	raw := []byte{
		0x61, 0x88, 0x78, 0xe8, 0x8f, 0x17, 0xae, 0x69, 0xdb, 0x48, 0x18, 0x17, 0xae, 0x69, 0xdb, 0x1e,
		0x1d, 0xfc, 0xbd, 0x41, 0xfe, 0xff, 0x63, 0xb0, 0xe4, 0xe0, 0x07, 0xe8, 0xff, 0xfe, 0xa3, 0xbd,
		0x10, 0x21, 0x18, 0x30, 0x00, 0x00, 0x00, 0x00, 0xe0, 0x07, 0xe8, 0xff, 0xfe, 0xa3, 0xbd, 0x10,
		0x5b, 0xe5, 0x4e, 0x0c, 0x93, 0x02, 0x8a, 0x81, 0x97, 0xd7, 0x4f, 0x06, 0x1e, 0x77, 0xb1, 0xed,
		0xa8, 0x27, 0x76, 0x41, 0xa2, 0xf1, 0x63, 0xd7, 0x65, 0x6c, 0x9d, 0x9f, 0x9d, 0x53, 0x86, 0x6a,
		0x78, 0x6a, 0xbc, 0x10, 0x11, 0x3c, 0x37,
	}
	// The frame is secured with the distributed security global link key.
	for _, tc := range []struct {
		name string
		key  *[security.KeySize]byte
		want bool
	}{
		{"default", nil, true},
		{"distributed", &security.DistributedLinkKey, true},
		{"za09 only", &security.DefaultTCLinkKey, false},
	} {
		d := New(&coordinator{t: t}, 0xe4b063fffe41bdfc, Config{TCLinkKey: tc.key})
		d.nwkAddr = 0xae17
		var f ieee802154.Frame
		if err := f.Decode(append([]byte(nil), raw...)); err != nil {
			t.Fatal(err)
		}
		d.handleMAC(&f)
		if d.haveKey != tc.want || (tc.want && d.tcAddr != 0x10bda3feffe807e0) {
			t.Errorf("%s: have key %v trust center %x", tc.name, d.haveKey, d.tcAddr)
		}
	}
}
