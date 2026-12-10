// Package sixlowpan carries IPv6 packets in IEEE 802.15.4 frames, from RFC 6282
// header compression and RFC 4944 fragmentation and mesh headers.
package sixlowpan

import (
	"encoding/binary"
	"errors"

	"github.com/soypat/lneto"
	"github.com/soypat/lneto/ipv6"
	"tinygo.org/x/wireless/ieee802154"
)

var (
	ErrDispatch = errors.New("sixlowpan: unsupported dispatch")
	ErrInvalid  = errors.New("sixlowpan: invalid frame")
	ErrShort    = errors.New("sixlowpan: buffer too short")
	ErrContext  = errors.New("sixlowpan: unknown context")
	ErrTooBig   = errors.New("sixlowpan: datagram too big")
)

const (
	ipHeaderLen  = 40
	udpHeaderLen = 8
	// MaxDatagram is the IPv6 minimum MTU, RFC 8200 section 5, which is the
	// largest datagram this package reassembles.
	MaxDatagram = 1280
)

// Context is a 6LoWPAN compression context, RFC 6282 section 3.1.2. Thread
// gives them out in the network data, and context 0 is the mesh-local prefix.
type Context struct {
	ID     uint8
	Prefix [16]byte
	// Len is the prefix length in bits.
	Len uint8
	// Compress allows sending with this context. Without it the context is
	// only used to decompress.
	Compress bool
}

func findContext(ctx []Context, id uint8) *Context {
	for i := range ctx {
		if ctx[i].ID == id {
			return &ctx[i]
		}
	}
	return nil
}

// matchContext returns a context with a 64 bit prefix that a has.
func matchContext(ctx []Context, a *[16]byte) *Context {
	for i := range ctx {
		if ctx[i].Compress && ctx[i].Len == 64 && [8]byte(ctx[i].Prefix[:8]) == [8]byte(a[:8]) {
			return &ctx[i]
		}
	}
	return nil
}

// IIDFromExt returns the interface identifier of an extended address, with
// the U/L bit inverted, RFC 4944 section 6.
func IIDFromExt(ext uint64) uint64 {
	return ext ^ 0x0200000000000000
}

// IIDFromShort returns the interface identifier 0000:00ff:fe00:XXXX of a
// short address, RFC 4944 section 6.
func IIDFromShort(short uint16) uint64 {
	return 0x000000fffe000000 | uint64(short)
}

// ShortFromIID returns the short address of an interface identifier of the
// form 0000:00ff:fe00:XXXX.
func ShortFromIID(iid uint64) (uint16, bool) {
	return uint16(iid), iid&^0xffff == 0x000000fffe000000
}

// IID returns the interface identifier of a link-layer address.
func IID(a *ieee802154.Address) uint64 {
	if a.Mode == ieee802154.AddrExt {
		return IIDFromExt(a.Ext)
	}
	return IIDFromShort(a.Short)
}

// Addr returns the IPv6 address with a 64 bit prefix and an interface identifier.
func Addr(prefix [8]byte, iid uint64) [16]byte {
	var a [16]byte
	copy(a[:], prefix[:])
	binary.BigEndian.PutUint64(a[8:], iid)
	return a
}

// LinkLocal returns the fe80::/64 address with an interface identifier.
func LinkLocal(iid uint64) [16]byte {
	return Addr([8]byte{0xfe, 0x80}, iid)
}

func addrIID(a *[16]byte) uint64 {
	return binary.BigEndian.Uint64(a[8:])
}

func isLinkLocal(a *[16]byte) bool {
	return a[0] == 0xfe && a[1] == 0x80 && a[2]|a[3]|a[4]|a[5]|a[6]|a[7] == 0
}

// IPHC dispatch and fields, RFC 6282 section 3.1.1.
const (
	iphcDispatch = 0x60
	iphcMask     = 0xe0
	ipv6Dispatch = 0x41
	nhcUDP       = 0xf0
	nhcUDPMask   = 0xf8
	nhcExt       = 0xe0
	nhcExtMask   = 0xf0
)

// Decompress writes the IPv6 header and NHC headers at the start of p to out.
// size is the datagram size of a fragment, or 0. It returns bytes written and read.
func Decompress(out, p []byte, src, dst *ieee802154.Address, ctx []Context, size int) (written, read int, err error) {
	if len(p) < 2 || p[0]&iphcMask != iphcDispatch {
		return 0, 0, ErrDispatch
	}
	if len(out) < ipHeaderLen {
		return 0, 0, ErrShort
	}
	tf, nh, hlim := (p[0]>>3)&3, p[0]&4 != 0, p[0]&3
	cid, sac, sam := p[1]&0x80 != 0, p[1]&0x40 != 0, (p[1]>>4)&3
	m, dac, dam := p[1]&8 != 0, p[1]&4 != 0, p[1]&3
	r := reader{b: p, i: 2}
	var sci, dci uint8
	if cid {
		c := r.byte()
		sci, dci = c>>4, c&0xf
	}

	var tc uint8
	var flow uint32
	switch tf {
	case 0:
		b := r.next(4)
		tc = b[0]>>6 | b[0]<<2
		flow = uint32(b[1]&0xf)<<16 | uint32(b[2])<<8 | uint32(b[3])
	case 1:
		b := r.next(3)
		tc = b[0] >> 6
		flow = uint32(b[0]&0xf)<<16 | uint32(b[1])<<8 | uint32(b[2])
	case 2:
		b := r.byte()
		tc = b>>6 | b<<2
	}
	var next uint8
	if !nh {
		next = r.byte()
	}
	hop := [4]uint8{0, 1, 64, 255}[hlim]
	if hlim == 0 {
		hop = r.byte()
	}

	frm, _ := ipv6.NewFrame(out)
	if err := unicastAddr(&r, frm.SourceAddr(), sac, sam, sci, src, ctx, true); err != nil {
		return 0, 0, err
	}
	if m {
		err = multicastAddr(&r, frm.DestinationAddr(), dac, dam, dci, ctx)
	} else {
		if dac && dam == 0 {
			return 0, 0, ErrInvalid
		}
		err = unicastAddr(&r, frm.DestinationAddr(), dac, dam, dci, dst, ctx, false)
	}
	if err != nil {
		return 0, 0, err
	}
	if r.bad {
		return 0, 0, ErrInvalid
	}
	frm.SetVersionTrafficAndFlow(6, ipv6.ToS(tc), flow)
	frm.SetHopLimit(hop)
	if !nh {
		frm.SetNextHeader(lneto.IPProto(next))
	}

	w := ipHeaderLen
	nextField := 6
	udpOff := -1
	for nh {
		if r.i >= len(p) {
			return 0, 0, ErrInvalid
		}
		h := p[r.i]
		switch {
		case h&nhcUDPMask == nhcUDP:
			if len(out) < w+udpHeaderLen {
				return 0, 0, ErrShort
			}
			r.i++
			u := out[w : w+udpHeaderLen]
			switch h & 3 {
			case 0:
				copy(u[0:4], r.next(4))
			case 1:
				copy(u[0:2], r.next(2))
				u[2], u[3] = 0xf0, r.byte()
			case 2:
				u[0], u[1] = 0xf0, r.byte()
				copy(u[2:4], r.next(2))
			case 3:
				b := r.byte()
				u[0], u[1], u[2], u[3] = 0xf0, 0xb0|b>>4, 0xf0, 0xb0|b&0xf
			}
			// An elided checksum needs the whole datagram, RFC 6282 section
			// 4.3.2, and Thread does not use it.
			if h&4 != 0 {
				return 0, 0, ErrInvalid
			}
			copy(u[6:8], r.next(2))
			out[nextField] = uint8(lneto.IPProtoUDP)
			udpOff = w
			w += udpHeaderLen
			nh = false
		case h&nhcExtMask == nhcExt:
			r.i++
			eid := (h >> 1) & 7
			proto := [8]lneto.IPProto{lneto.IPProtoHopByHop, lneto.IPProtoIPv6Route,
				lneto.IPProtoIPv6Frag, lneto.IPProtoIPv6Opts, 255, 255, 255, 255}[eid]
			if proto == 255 {
				return 0, 0, ErrDispatch
			}
			out[nextField] = uint8(proto)
			nh = h&1 != 0
			var hn uint8
			if !nh {
				hn = r.byte()
			}
			l := int(r.byte())
			data := r.next(l)
			// The decompressed header is a multiple of 8 bytes. Fill the
			// gap with a PadN option, RFC 6282 section 4.2 and RFC 8200 section 4.2.
			total := (2 + l + 7) &^ 7
			if r.bad || len(out) < w+total {
				return 0, 0, ErrInvalid
			}
			e := out[w : w+total]
			e[0], e[1] = hn, uint8(total/8-1)
			copy(e[2:], data)
			pad := e[2+l:]
			clear(pad)
			if len(pad) > 1 {
				pad[0], pad[1] = 1, uint8(len(pad)-2)
			}
			nextField = w
			w += total
		default:
			return 0, 0, ErrDispatch
		}
	}
	if r.bad {
		return 0, 0, ErrInvalid
	}
	total := size
	if total == 0 {
		total = w + len(p) - r.i
	}
	if total < w || total > MaxDatagram {
		return 0, 0, ErrInvalid
	}
	frm.SetPayloadLength(uint16(total - ipHeaderLen))
	if udpOff >= 0 {
		binary.BigEndian.PutUint16(out[udpOff+4:], uint16(total-udpOff))
	}
	return w, r.i, nil
}

func unicastAddr(r *reader, a *[16]byte, ac bool, am, ci uint8, ll *ieee802154.Address, ctx []Context, src bool) error {
	if ac && am == 0 {
		// The unspecified address, only for the source.
		if !src {
			return ErrInvalid
		}
		*a = [16]byte{}
		return nil
	}
	var iid uint64
	switch am {
	case 0:
		copy(a[:], r.next(16))
		return nil
	case 1:
		iid = binary.BigEndian.Uint64(r.next(8))
	case 2:
		iid = IIDFromShort(binary.BigEndian.Uint16(r.next(2)))
	case 3:
		iid = IID(ll)
	}
	if !ac {
		*a = LinkLocal(iid)
		return nil
	}
	c := findContext(ctx, ci)
	if c == nil {
		return ErrContext
	}
	*a = Addr([8]byte{}, iid)
	copyBits(a, &c.Prefix, c.Len)
	return nil
}

// copyBits copies the first n bits of src to dst.
func copyBits(dst, src *[16]byte, n uint8) {
	full := int(n / 8)
	copy(dst[:full], src[:full])
	if rem := n % 8; rem != 0 && full < 16 {
		mask := byte(0xff << (8 - rem))
		dst[full] = dst[full]&^mask | src[full]&mask
	}
}

func multicastAddr(r *reader, a *[16]byte, dac bool, dam, dci uint8, ctx []Context) error {
	*a = [16]byte{0xff}
	if dac {
		// Unicast prefix based multicast, RFC 6282 section 3.1.1 and RFC 3306.
		if dam != 0 {
			return ErrInvalid
		}
		c := findContext(ctx, dci)
		if c == nil {
			return ErrContext
		}
		b := r.next(6)
		if r.bad {
			return nil
		}
		a[1], a[2], a[3] = b[0], b[1], c.Len
		copy(a[4:12], c.Prefix[:8])
		copy(a[12:], b[2:])
		return nil
	}
	switch dam {
	case 0:
		copy(a[:], r.next(16))
	case 1:
		b := r.next(6)
		if !r.bad {
			a[1] = b[0]
			copy(a[11:], b[1:])
		}
	case 2:
		b := r.next(4)
		if !r.bad {
			a[1] = b[0]
			copy(a[13:], b[1:])
		}
	case 3:
		a[1], a[15] = 0x02, r.byte()
	}
	return nil
}

// Compress writes the IPHC form of the IPv6 and UDP headers of pkt to out. It
// returns the bytes written and read. The rest of pkt follows as is.
func Compress(out, pkt []byte, src, dst *ieee802154.Address, ctx []Context) (written, read int, err error) {
	frm, err := ipv6.NewFrame(pkt)
	if err != nil {
		return 0, 0, ErrShort
	}
	var b [2 + 1 + 4 + 1 + 1 + 16 + 16 + 7]byte
	w := 2
	b[0] = iphcDispatch

	sa, da := frm.SourceAddr(), frm.DestinationAddr()
	sc, dc := matchContext(ctx, sa), matchContext(ctx, da)
	if da[0] == 0xff {
		dc = nil
	}
	if sc != nil && sc.ID != 0 || dc != nil && dc.ID != 0 {
		b[1] |= 0x80
		if sc != nil {
			b[w] = sc.ID << 4
		}
		if dc != nil {
			b[w] |= dc.ID
		}
		w++
	}

	_, tos, flow := frm.VersionTrafficAndFlow()
	tc := uint8(tos)
	switch {
	case tc == 0 && flow == 0:
		b[0] |= 3 << 3
	case flow == 0:
		b[0] |= 2 << 3
		b[w] = tc>>2 | tc<<6
		w++
	default:
		b[w] = tc>>2 | tc<<6
		b[w+1], b[w+2], b[w+3] = byte(flow>>16)&0xf, byte(flow>>8), byte(flow)
		w += 4
	}

	proto := frm.NextHeader()
	udp := proto == lneto.IPProtoUDP && len(pkt) >= ipHeaderLen+udpHeaderLen
	if udp {
		b[0] |= 4
	} else {
		b[w] = uint8(proto)
		w++
	}

	switch frm.HopLimit() {
	case 1:
		b[0] |= 1
	case 64:
		b[0] |= 2
	case 255:
		b[0] |= 3
	default:
		b[w] = frm.HopLimit()
		w++
	}

	var mode uint8
	if *sa == [16]byte{} {
		b[1] |= 0x40
	} else {
		mode, w = compressUnicast(b[:], w, sa, src, sc != nil || isLinkLocal(sa))
		if sc != nil {
			b[1] |= 0x40
		}
		b[1] |= mode << 4
	}

	if da[0] == 0xff {
		b[1] |= 8
		switch {
		case da[1] == 0x02 && allZero(da[2:15]):
			b[1] |= 3
			b[w] = da[15]
			w++
		case allZero(da[2:13]):
			b[1] |= 2
			b[w] = da[1]
			w += 1 + copy(b[w+1:], da[13:])
		case allZero(da[2:11]):
			b[1] |= 1
			b[w] = da[1]
			w += 1 + copy(b[w+1:], da[11:])
		default:
			w += copy(b[w:], da[:])
		}
	} else {
		mode, w = compressUnicast(b[:], w, da, dst, dc != nil || isLinkLocal(da))
		if dc != nil {
			b[1] |= 4
		}
		b[1] |= mode
	}

	read = ipHeaderLen
	if udp {
		u := pkt[ipHeaderLen:]
		sp, dp := binary.BigEndian.Uint16(u), binary.BigEndian.Uint16(u[2:])
		switch {
		case sp&0xfff0 == 0xf0b0 && dp&0xfff0 == 0xf0b0:
			b[w], b[w+1] = nhcUDP|3, byte(sp&0xf)<<4|byte(dp&0xf)
			w += 2
		case dp&0xff00 == 0xf000:
			b[w] = nhcUDP | 1
			w += 1 + copy(b[w+1:], u[0:2])
			b[w] = byte(dp)
			w++
		case sp&0xff00 == 0xf000:
			b[w], b[w+1] = nhcUDP|2, byte(sp)
			w += 2 + copy(b[w+2:], u[2:4])
		default:
			b[w] = nhcUDP
			w += 1 + copy(b[w+1:], u[0:4])
		}
		w += copy(b[w:], u[6:8])
		read += udpHeaderLen
	}
	if len(out) < w {
		return 0, 0, ErrShort
	}
	return copy(out, b[:w]), read, nil
}

// compressUnicast writes the shortest form of a and returns the address mode.
// short allows modes other than the full address.
func compressUnicast(b []byte, w int, a *[16]byte, ll *ieee802154.Address, short bool) (uint8, int) {
	if !short {
		return 0, w + copy(b[w:], a[:])
	}
	iid := addrIID(a)
	if ll != nil && ll.Mode != ieee802154.AddrNone && iid == IID(ll) {
		return 3, w
	}
	if s, ok := ShortFromIID(iid); ok {
		binary.BigEndian.PutUint16(b[w:], s)
		return 2, w + 2
	}
	binary.BigEndian.PutUint64(b[w:], iid)
	return 1, w + 8
}

func allZero(b []byte) bool {
	for _, c := range b {
		if c != 0 {
			return false
		}
	}
	return true
}

// zeros is what a reader returns past the end of its input.
var zeros [256]byte

type reader struct {
	b   []byte
	i   int
	bad bool
}

func (r *reader) next(n int) []byte {
	if r.i+n > len(r.b) {
		r.bad = true
		return zeros[:n]
	}
	s := r.b[r.i : r.i+n]
	r.i += n
	return s
}

func (r *reader) byte() byte {
	if r.i >= len(r.b) {
		r.bad = true
		return 0
	}
	r.i++
	return r.b[r.i-1]
}
