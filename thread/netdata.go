package thread

import "tinygo.org/x/wireless/thread/sixlowpan"

// Network data TLV types, Thread specification section 5.18.
const (
	ndPrefix       = 1
	ndBorderRouter = 2
	ndContext      = 3
)

// Border router flags, Thread specification section 5.18.3.
const (
	brSLAAC  = 1 << 12
	brOnMesh = 1 << 8
)

const (
	maxContexts = 16
	maxSLAAC    = 4
)

// netData is what this device uses from the network data.
type netData struct {
	ctx    [maxContexts]sixlowpan.Context
	nctx   int
	slaac  [maxSLAAC][8]byte
	nslaac int
}

// parse reads the network data TLVs. Context 0 is always the mesh-local prefix.
func (n *netData) parse(tlvs []byte, mlPrefix [8]byte) {
	*n = netData{nctx: 1}
	copy(n.ctx[0].Prefix[:], mlPrefix[:])
	n.ctx[0].Len, n.ctx[0].Compress = 64, true
	for len(tlvs) >= 2 {
		t, l := tlvs[0]>>1, int(tlvs[1])
		if len(tlvs) < 2+l {
			return
		}
		if t == ndPrefix {
			n.prefix(tlvs[2 : 2+l])
		}
		tlvs = tlvs[2+l:]
	}
}

func (n *netData) prefix(v []byte) {
	if len(v) < 2 {
		return
	}
	plen := int(v[1])
	pbytes := (plen + 7) / 8
	if plen > 128 || len(v) < 2+pbytes {
		return
	}
	var prefix [16]byte
	copy(prefix[:], v[2:2+pbytes])
	slaac := false
	for sub := v[2+pbytes:]; len(sub) >= 2; {
		t, l := sub[0]>>1, int(sub[1])
		if len(sub) < 2+l {
			return
		}
		s := sub[2 : 2+l]
		sub = sub[2+l:]
		switch t {
		case ndBorderRouter:
			for ; len(s) >= 4; s = s[4:] {
				flags := uint16(s[2])<<8 | uint16(s[3])
				if flags&(brSLAAC|brOnMesh) == brSLAAC|brOnMesh {
					slaac = true
				}
			}
		case ndContext:
			if len(s) >= 2 && n.nctx < maxContexts && s[0]&0xf != 0 {
				n.ctx[n.nctx] = sixlowpan.Context{ID: s[0] & 0xf, Prefix: prefix, Len: s[1], Compress: s[0]&0x10 != 0}
				n.nctx++
			}
		}
	}
	if slaac && plen == 64 && n.nslaac < maxSLAAC {
		n.slaac[n.nslaac] = [8]byte(prefix[:8])
		n.nslaac++
	}
}

// contextFor returns the ID of a compression context for a 64 bit prefix.
func (n *netData) contextFor(prefix [8]byte) (uint8, bool) {
	for _, c := range n.ctx[:n.nctx] {
		if c.Compress && c.Len == 64 && [8]byte(c.Prefix[:8]) == prefix {
			return c.ID, true
		}
	}
	return 0, false
}
