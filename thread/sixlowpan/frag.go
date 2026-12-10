package sixlowpan

import (
	"encoding/binary"
	"time"

	"tinygo.org/x/wireless/ieee802154"
)

// Dispatch values from RFC 4944 section 5.1.
const (
	dispatchFrag1 = 0xc0
	dispatchFragN = 0xe0
	fragMask      = 0xf8
	dispatchMesh  = 0x80
	meshMask      = 0xc0
	dispatchBC0   = 0x50

	frag1Len = 4
	fragNLen = 5

	// ReassemblyTimeout is how long a datagram waits for its fragments.
	ReassemblyTimeout = 5 * time.Second
)

// Decoder turns frame payloads into IPv6 packets. It reassembles one
// fragmented datagram at a time.
type Decoder struct {
	buf     [MaxDatagram]byte
	have    [(MaxDatagram/8 + 63) / 64]uint64
	size    int
	tag     uint16
	src     ieee802154.Address
	started time.Time
	active  bool
}

// Decode returns the IPv6 packet in data frame payload p, or nil while it waits
// for more fragments. The packet is valid until the next call.
func (d *Decoder) Decode(p []byte, src, dst ieee802154.Address, ctx []Context, now time.Time) ([]byte, error) {
	if d.active && now.Sub(d.started) > ReassemblyTimeout {
		d.active = false
	}
	if len(p) > 0 && p[0]&meshMask == dispatchMesh {
		n, err := parseMesh(p, &src, &dst)
		if err != nil {
			return nil, err
		}
		p = p[n:]
	}
	if len(p) >= 2 && p[0] == dispatchBC0 {
		p = p[2:]
	}
	if len(p) == 0 {
		return nil, ErrInvalid
	}
	switch {
	case p[0]&fragMask == dispatchFrag1:
		if len(p) < frag1Len {
			return nil, ErrInvalid
		}
		size, tag := int(binary.BigEndian.Uint16(p)&0x7ff), binary.BigEndian.Uint16(p[2:])
		if size > MaxDatagram {
			return nil, ErrTooBig
		}
		d.start(size, tag, &src, now)
		w, r, err := Decompress(d.buf[:size], p[frag1Len:], &src, &dst, ctx, size)
		if err != nil {
			d.active = false
			return nil, err
		}
		return d.add(0, w, p[frag1Len+r:])
	case p[0]&fragMask == dispatchFragN:
		if len(p) < fragNLen {
			return nil, ErrInvalid
		}
		size, tag := int(binary.BigEndian.Uint16(p)&0x7ff), binary.BigEndian.Uint16(p[2:])
		if size > MaxDatagram {
			return nil, ErrTooBig
		}
		d.start(size, tag, &src, now)
		off := int(p[4]) * 8
		return d.add(off, 0, p[fragNLen:])
	case p[0]&iphcMask == iphcDispatch:
		w, r, err := Decompress(d.buf[:], p, &src, &dst, ctx, 0)
		if err != nil {
			return nil, err
		}
		d.active = false
		return d.buf[:w+copy(d.buf[w:], p[r:])], nil
	case p[0] == ipv6Dispatch:
		d.active = false
		return d.buf[:copy(d.buf[:], p[1:])], nil
	}
	return nil, ErrDispatch
}

// start begins a datagram unless it is the one in progress.
func (d *Decoder) start(size int, tag uint16, src *ieee802154.Address, now time.Time) {
	if d.active && d.size == size && d.tag == tag && d.src == *src {
		return
	}
	*d = Decoder{size: size, tag: tag, src: *src, started: now, active: true}
}

// add puts data at off+skip in the datagram. skip is the length of the
// decompressed headers in the first fragment, which are already in place.
func (d *Decoder) add(off, skip int, data []byte) ([]byte, error) {
	end := off + skip + len(data)
	if end > d.size || off%8 != 0 || end%8 != 0 && end != d.size {
		d.active = false
		return nil, ErrInvalid
	}
	copy(d.buf[off+skip:], data)
	for u := off / 8; u < (end+7)/8; u++ {
		d.have[u/64] |= 1 << (u % 64)
	}
	for u := 0; u < (d.size+7)/8; u++ {
		if d.have[u/64]&(1<<(u%64)) == 0 {
			return nil, nil
		}
	}
	d.active = false
	return d.buf[:d.size], nil
}

// parseMesh reads a mesh header, RFC 4944 section 5.2, and sets src and dst
// to the originator and final destination.
func parseMesh(p []byte, src, dst *ieee802154.Address) (int, error) {
	i := 1
	if p[0]&0xf == 0xf {
		i++
	}
	addrs := [2]*ieee802154.Address{src, dst}
	for k, short := range [2]bool{p[0]&0x20 != 0, p[0]&0x10 != 0} {
		a := addrs[k]
		if short {
			if len(p) < i+2 {
				return 0, ErrInvalid
			}
			*a = ieee802154.ShortAddress(a.PANID, binary.BigEndian.Uint16(p[i:]))
			i += 2
		} else {
			if len(p) < i+8 {
				return 0, ErrInvalid
			}
			*a = ieee802154.ExtAddress(a.PANID, binary.BigEndian.Uint64(p[i:]))
			i += 8
		}
	}
	return i, nil
}

// Fragmenter splits one IPv6 packet into frame payloads, RFC 4944 section 5.3.
type Fragmenter struct {
	hdr  [48]byte
	hlen int
	rest []byte
	read int
	size int
	tag  uint16
	off  int
	done bool
}

// Init compresses the header of pkt for link-layer addresses src and dst.
// pkt must stay unchanged until the last call to Next.
func (f *Fragmenter) Init(pkt []byte, src, dst *ieee802154.Address, ctx []Context, tag uint16) error {
	if len(pkt) > MaxDatagram {
		return ErrTooBig
	}
	w, r, err := Compress(f.hdr[:], pkt, src, dst, ctx)
	if err != nil {
		return err
	}
	*f = Fragmenter{hdr: f.hdr, hlen: w, rest: pkt[r:], read: r, size: len(pkt), tag: tag, off: -1}
	return nil
}

// Next writes the next frame payload to out, which is as long as the frame
// allows. It returns 0 after the last one.
func (f *Fragmenter) Next(out []byte) (int, error) {
	if f.done {
		return 0, nil
	}
	if f.off < 0 {
		if f.hlen+len(f.rest) <= len(out) {
			f.done = true
			n := copy(out, f.hdr[:f.hlen])
			return n + copy(out[n:], f.rest), nil
		}
		k := (f.read+len(out)-frag1Len-f.hlen)&^7 - f.read
		if k <= 0 {
			return 0, ErrShort
		}
		f.putFragHeader(out, dispatchFrag1)
		n := frag1Len + copy(out[frag1Len:], f.hdr[:f.hlen])
		n += copy(out[n:], f.rest[:k])
		f.rest, f.off = f.rest[k:], f.read+k
		return n, nil
	}
	if len(f.rest) == 0 {
		f.done = true
		return 0, nil
	}
	k := min(len(f.rest), (len(out)-fragNLen)&^7)
	if k <= 0 {
		return 0, ErrShort
	}
	f.putFragHeader(out, dispatchFragN)
	out[4] = byte(f.off / 8)
	n := fragNLen + copy(out[fragNLen:], f.rest[:k])
	f.rest, f.off = f.rest[k:], f.off+k
	return n, nil
}

func (f *Fragmenter) putFragHeader(out []byte, dispatch byte) {
	binary.BigEndian.PutUint16(out, uint16(dispatch)<<8|uint16(f.size))
	binary.BigEndian.PutUint16(out[2:], f.tag)
}
