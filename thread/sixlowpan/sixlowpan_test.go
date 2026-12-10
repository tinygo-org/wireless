package sixlowpan

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"testing"
	"time"

	"github.com/soypat/lneto"
	"github.com/soypat/lneto/ipv6"
	"tinygo.org/x/wireless/ieee802154"
)

const (
	extA = 0x1122334455667788
	extB = 0x8877665544332211
	pan  = 0xface
)

var mlPrefix = [16]byte{0xfd, 0xde, 0xad, 0x00, 0xbe, 0xef, 0x00, 0x00}

func testCtx() []Context {
	omr := [16]byte{0xfd, 0x11, 0x22, 0x33, 0x44, 0x55, 0x66, 0x77}
	return []Context{{ID: 0, Prefix: mlPrefix, Len: 64, Compress: true}, {ID: 1, Prefix: omr, Len: 64, Compress: true}}
}

func addr(t *testing.T, prefix [16]byte, iid uint64) [16]byte {
	t.Helper()
	return Addr([8]byte(prefix[:8]), iid)
}

// packet builds an IPv6 packet. proto UDP adds a UDP header with ports.
func packet(src, dst [16]byte, proto lneto.IPProto, hop uint8, tc uint8, flow uint32, sp, dp uint16, payload []byte) []byte {
	n := ipHeaderLen + len(payload)
	if proto == lneto.IPProtoUDP {
		n += udpHeaderLen
	}
	b := make([]byte, n)
	f, _ := ipv6.NewFrame(b)
	f.SetVersionTrafficAndFlow(6, ipv6.ToS(tc), flow)
	f.SetPayloadLength(uint16(n - ipHeaderLen))
	f.SetNextHeader(proto)
	f.SetHopLimit(hop)
	*f.SourceAddr(), *f.DestinationAddr() = src, dst
	p := b[ipHeaderLen:]
	if proto == lneto.IPProtoUDP {
		binary.BigEndian.PutUint16(p, sp)
		binary.BigEndian.PutUint16(p[2:], dp)
		binary.BigEndian.PutUint16(p[4:], uint16(n-ipHeaderLen))
		binary.BigEndian.PutUint16(p[6:], 0xbeef)
		p = p[udpHeaderLen:]
	}
	copy(p, payload)
	return b
}

// An MLE Parent Request as OpenThread sends it.
func TestCompressMLE(t *testing.T) {
	src := ieee802154.ExtAddress(pan, extA)
	dst := ieee802154.ShortAddress(pan, 0xffff)
	pkt := packet(LinkLocal(IIDFromExt(extA)), [16]byte{0xff, 0x02, 15: 2}, lneto.IPProtoUDP, 255, 0, 0, 19788, 19788, []byte{0})
	var out [64]byte
	w, r, err := Compress(out[:], pkt, &src, &dst, nil)
	if err != nil || r != 48 {
		t.Fatal(w, r, err)
	}
	if got := hex.EncodeToString(out[:w]); got != "7f3b02f04d4c4d4cbeef" {
		t.Fatalf("compressed %s", got)
	}
}

func TestRoundTrip(t *testing.T) {
	ctx := testCtx()
	omr := ctx[1].Prefix
	extSrc := ieee802154.ExtAddress(pan, extA)
	shortSrc := ieee802154.ShortAddress(pan, 0x4401)
	shortDst := ieee802154.ShortAddress(pan, 0x4400)
	extDst := ieee802154.ExtAddress(pan, extB)
	global := [16]byte{0x20, 0x01, 0x0d, 0xb8, 15: 9}
	for i, tt := range []struct {
		src, dst   [16]byte
		macS, macD ieee802154.Address
		proto      lneto.IPProto
		hop, tc    uint8
		flow       uint32
		sp, dp     uint16
		wantLen    int
	}{
		{LinkLocal(IIDFromExt(extA)), LinkLocal(IIDFromExt(extB)), extSrc, extDst, lneto.IPProtoUDP, 255, 0, 0, 19788, 19788, 9},
		{addr(t, mlPrefix, IIDFromShort(0x4401)), addr(t, mlPrefix, IIDFromShort(0x4400)), shortSrc, shortDst, lneto.IPProtoUDP, 64, 0, 0, 0xf0b1, 0xf0b2, 6},
		{addr(t, mlPrefix, 0x1234567812345678), addr(t, omr, 0xabcdef), shortSrc, shortDst, lneto.IPProtoUDP, 64, 0, 0, 0xf012, 1234, 0},
		{addr(t, omr, 0x99), global, shortSrc, shortDst, lneto.IPProtoUDP, 64, 0, 0, 5683, 0xf045, 0},
		{global, global, shortSrc, shortDst, lneto.IPProtoIPv6ICMP, 7, 0xb8, 0, 0, 0, 0},
		{LinkLocal(IIDFromShort(0x4401)), [16]byte{0xff, 0x03, 15: 1}, shortSrc, shortDst, lneto.IPProtoIPv6ICMP, 1, 0x02, 0x12345, 0, 0, 0},
		{[16]byte{}, [16]byte{0xff, 0x05, 11: 0x12, 15: 3}, extSrc, shortDst, lneto.IPProtoUDP, 255, 0, 0, 1, 2, 0},
		{[16]byte{}, [16]byte{0xff, 0x33, 0, 0x40, 1, 2, 3, 4, 5, 6, 7, 8, 0, 0, 0, 1}, extSrc, shortDst, lneto.IPProtoUDP, 255, 0, 0, 1, 2, 0},
	} {
		payload := []byte("thread")
		pkt := packet(tt.src, tt.dst, tt.proto, tt.hop, tt.tc, tt.flow, tt.sp, tt.dp, payload)
		var c [128]byte
		w, r, err := Compress(c[:], pkt, &tt.macS, &tt.macD, ctx)
		if err != nil {
			t.Fatalf("%d: compress %v", i, err)
		}
		if tt.wantLen != 0 && w != tt.wantLen {
			t.Errorf("%d: compressed to %d bytes % x", i, w, c[:w])
		}
		frame := append(c[:w:w], pkt[r:]...)
		var d Decoder
		got, err := d.Decode(frame, tt.macS, tt.macD, ctx, time.Now())
		if err != nil {
			t.Fatalf("%d: decode %v", i, err)
		}
		if !bytes.Equal(got, pkt) {
			t.Fatalf("%d: got\n% x\nwant\n% x", i, got, pkt)
		}
	}
}

func TestDecompressContextMulticast(t *testing.T) {
	ctx := []Context{{ID: 2, Prefix: mlPrefix, Len: 64}}
	// The realm-local all Thread nodes address ff33:40:fdde:ad00:beef:0:0:1 with context 2.
	p := []byte{0x7b, 0xfc, 0x22, 0x3a, 0x33, 0x00, 0x00, 0x00, 0x00, 0x01, 1, 2}
	src := ieee802154.ShortAddress(pan, 0x4400)
	var out [64]byte
	w, r, err := Decompress(out[:], p, &src, &src, ctx, 0)
	if err != nil || w != 40 || r != 10 {
		t.Fatal(w, r, err)
	}
	f, _ := ipv6.NewFrame(out[:])
	want := [16]byte{0xff, 0x33, 0x00, 0x40, 0xfd, 0xde, 0xad, 0x00, 0xbe, 0xef, 0, 0, 0, 0, 0, 1}
	if *f.DestinationAddr() != want || f.PayloadLength() != 2 || f.NextHeader() != lneto.IPProtoIPv6ICMP {
		t.Fatalf("got % x", out[:w])
	}
	if *f.SourceAddr() != Addr([8]byte(mlPrefix[:8]), IIDFromShort(0x4400)) {
		t.Fatalf("source % x", f.SourceAddr())
	}
	p[2] = 0x55
	if _, _, err := Decompress(out[:], p, &src, &src, ctx, 0); err != ErrContext {
		t.Fatalf("unknown context got %v", err)
	}
}

// A hop-by-hop header with an MPL option in NHC form, then UDP, behind a mesh header.
func TestDecodeMeshAndHopByHop(t *testing.T) {
	p := []byte{
		0xbf, 0x0a, 0x44, 0x00, 0x48, 0x01, // mesh header, deep hops left, short addresses
		0x7e, 0x3b, 0x01, // IPHC, ff02::1
		0xe1, 0x04, 0x6d, 0x04, 0x40, 0x07, // NHC hop-by-hop with the MPL option
		0xf0, 0x30, 0x39, 0x30, 0x3a, 0x00, 0x00, 'h', 'i',
	}
	var d Decoder
	mac := ieee802154.ShortAddress(pan, 0xffff)
	got, err := d.Decode(p, mac, mac, nil, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	want := []byte{
		0x60, 0, 0, 0, 0, 18, 0, 64,
		0xfe, 0x80, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0xff, 0xfe, 0, 0x44, 0x00,
		0xff, 0x02, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1,
		17, 0, 0x6d, 0x04, 0x40, 0x07, 0x01, 0x00,
		0x30, 0x39, 0x30, 0x3a, 0, 10, 0, 0, 'h', 'i',
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("got\n% x\nwant\n% x", got, want)
	}
}

func TestFragments(t *testing.T) {
	ctx := testCtx()
	src := ieee802154.ShortAddress(pan, 0x4401)
	dst := ieee802154.ShortAddress(pan, 0x4400)
	payload := make([]byte, 400)
	for i := range payload {
		payload[i] = byte(i * 7)
	}
	pkt := packet(addr(t, mlPrefix, 0x1234), addr(t, ctx[1].Prefix, 0x5678), lneto.IPProtoUDP, 64, 0, 0, 1000, 2000, payload)

	var f Fragmenter
	if err := f.Init(pkt, &src, &dst, ctx, 7); err != nil {
		t.Fatal(err)
	}
	var frames [][]byte
	for {
		var out [90]byte
		n, err := f.Next(out[:])
		if err != nil {
			t.Fatal(err)
		}
		if n == 0 {
			break
		}
		frames = append(frames, append([]byte(nil), out[:n]...))
	}
	if len(frames) < 5 || frames[0][0]&fragMask != dispatchFrag1 || frames[1][0]&fragMask != dispatchFragN {
		t.Fatalf("%d frames", len(frames))
	}

	for _, order := range [][]int{{0, 1, 2, 3, 4, 5}, {5, 4, 3, 2, 1, 0}, {2, 0, 2, 5, 1, 4, 3}} {
		var d Decoder
		var got []byte
		now := time.Now()
		for k, i := range order {
			if i >= len(frames) {
				continue
			}
			out, err := d.Decode(frames[i], src, dst, ctx, now)
			if err != nil {
				t.Fatal(err)
			}
			if out != nil {
				if k != len(order)-1 && order[len(order)-1] < len(frames) {
					t.Fatalf("order %v done early at %d", order, k)
				}
				got = out
			}
		}
		if !bytes.Equal(got, pkt) {
			t.Fatalf("order %v reassembled\n% x\nwant\n% x", order, got, pkt)
		}
	}

	// A fragment after the timeout starts a new datagram.
	var d Decoder
	now := time.Now()
	d.Decode(frames[0], src, dst, ctx, now)
	for _, fr := range frames[1:] {
		if out, _ := d.Decode(fr, src, dst, ctx, now.Add(ReassemblyTimeout+time.Second)); out != nil {
			t.Fatal("reassembled across the timeout")
		}
	}

	small := packet(addr(t, mlPrefix, 1), addr(t, mlPrefix, 2), lneto.IPProtoUDP, 64, 0, 0, 1, 2, []byte("x"))
	f.Init(small, &src, &dst, ctx, 8)
	var out [90]byte
	if n, _ := f.Next(out[:]); n == 0 || out[0]&iphcMask != iphcDispatch {
		t.Fatal("small packet fragmented")
	}
	if n, _ := f.Next(out[:]); n != 0 {
		t.Fatal("more after a single frame")
	}
}

func TestDecodeErrors(t *testing.T) {
	var d Decoder
	mac := ieee802154.ShortAddress(pan, 1)
	for i, p := range [][]byte{
		{},
		{0x00},
		{0x7f},
		{0x7f, 0x3b},
		{0x78, 0x00, 0x11},
		{0x7f, 0x3b, 0x02, 0xf4, 1, 2, 3, 4},
		{0x7f, 0x3b, 0x02, 0xe8, 0},
		{0xc6, 0x00, 0x00, 0x01},
		{0xe0, 0x50, 0x00, 0x01, 0x01, 0xaa},
		{0x80},
	} {
		if out, err := d.Decode(p, mac, mac, nil, time.Now()); err == nil {
			t.Errorf("%d: decoded % x to % x", i, p, out)
		}
	}
	if out, err := d.Decode([]byte{0x41, 0x60, 0, 0, 0}, mac, mac, nil, time.Now()); err != nil || len(out) != 4 {
		t.Errorf("uncompressed dispatch %v", err)
	}
}

func TestIID(t *testing.T) {
	if IIDFromExt(0x0012_4b00_0102_0304) != 0x0212_4b00_0102_0304 {
		t.Fatal("ext IID")
	}
	if s, ok := ShortFromIID(IIDFromShort(0xfc00)); !ok || s != 0xfc00 {
		t.Fatal("short IID")
	}
	if _, ok := ShortFromIID(0x1234); ok {
		t.Fatal("short from random IID")
	}
}
