// Package thread implements a Thread minimal end device that is always on, from
// the Thread 1.1 specification. It attaches with an operational dataset.
package thread

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"time"

	"github.com/soypat/lneto"
	"github.com/soypat/lneto/ipv6"
	"github.com/soypat/lneto/udp"
	"tinygo.org/x/wireless/ieee802154"
	"tinygo.org/x/wireless/thread/mle"
	"tinygo.org/x/wireless/thread/sixlowpan"
)

var (
	ErrNoParent    = errors.New("thread: no parent found")
	ErrNotAttached = errors.New("thread: not attached")
	ErrDetached    = errors.New("thread: detached from the parent")
	ErrHandlers    = errors.New("thread: too many UDP handlers")
	ErrTooBig      = errors.New("thread: packet too big")
)

const (
	defaultTimeout = 240 * time.Second
	updateRetries  = 3
	noiseFloor     = -100
	hopLimit       = 64
	maxHandlers    = 4
	ipHeaderLen    = 40
	udpHeaderLen   = 8
	// mode is a minimal end device that is always on and wants the full network data.
	mode = mle.ModeRxOnWhenIdle | mle.ModeReserved | mle.ModeFullNetworkData
)

var (
	// Parent Request waits from the Thread specification section 4.7.1.1.
	routerWait  = 750 * time.Millisecond
	reedWait    = 1250 * time.Millisecond
	childIDWait = 3 * time.Second
	updateWait  = 2 * time.Second
)

type state uint8

const (
	stateDetached state = iota
	stateParentRequest
	stateChildIDRequest
	stateChild
)

// UDPHandler gets a UDP datagram sent to the port it handles.
type UDPHandler func(src [16]byte, srcPort uint16, payload []byte)

// Config sets up a Device.
type Config struct {
	Dataset Dataset
	// Timeout is the child timeout that the parent keeps. Zero means 240 s.
	Timeout time.Duration
	// FrameCounter is the first outgoing MAC and MLE frame counter. Restore
	// it from Device.FrameCounter after a restart so the parent takes the frames.
	FrameCounter uint32
	// KeySequence is the key sequence to start with. Restore it from
	// Device.KeySequence after a restart.
	KeySequence uint32
	// NewBlock returns an AES-128 block for one key. Nil means
	// ieee802154.SoftBlock. Set it to use a hardware AES.
	NewBlock func() ieee802154.Block
}

type neighbor struct {
	ext        uint64
	rloc16     uint16
	keySeq     uint32
	macCounter uint32
	mleCounter uint32
	challenge  [8]byte
	nchallenge int
	margin     int
	leader     mle.LeaderData
}

type handler struct {
	port uint16
	fn   UDPHandler
}

// Device is a Thread end device. It is not safe for use by more than one goroutine.
type Device struct {
	mac    *ieee802154.MAC
	cfg    Config
	ext    uint64
	state  state
	rloc16 uint16
	parent neighbor
	cand   neighbor
	leader mle.LeaderData
	nd     netData

	keySeq     uint32
	mleBlock   ieee802154.Block
	macBlock   ieee802154.Block
	tmpMLE     ieee802154.Block
	tmpMAC     ieee802154.Block
	tmpSeq     uint32
	tmpValid   bool
	macCounter uint32
	mleCounter uint32

	ll    [16]byte
	mleid [16]byte
	slaac [maxSLAAC][16]byte

	challenge   [8]byte
	lastUpdate  time.Time
	updateSent  time.Time
	updateTries int

	handlers  [maxHandlers]handler
	nhandlers int

	rnd   uint32
	tag   uint16
	rssi  int8
	frame ieee802154.Frame
	dec   sixlowpan.Decoder
	frag  sixlowpan.Fragmenter
	tx    [sixlowpan.MaxDatagram]byte
	out   [ieee802154.MaxFrame]byte
}

// New returns a Device with extended address ext on radio r.
func New(r ieee802154.Radio, ext uint64, cfg Config) *Device {
	if cfg.Timeout == 0 {
		cfg.Timeout = defaultTimeout
	}
	newBlock := cfg.NewBlock
	if newBlock == nil {
		newBlock = func() ieee802154.Block { return &ieee802154.SoftBlock{} }
	}
	d := &Device{
		mac:      ieee802154.New(r, ext, ieee802154.DefaultConfig()),
		cfg:      cfg,
		ext:      ext,
		mleBlock: newBlock(),
		macBlock: newBlock(),
		tmpMLE:   newBlock(),
		tmpMAC:   newBlock(),
		rnd:      uint32(ext) | 1,
	}
	ml := cfg.Dataset.MeshLocalPrefix
	d.ll = sixlowpan.LinkLocal(sixlowpan.IIDFromExt(ext))
	d.mleid = sixlowpan.Addr(ml, d.iid(ml))
	d.nd.parse(nil, ml)
	d.setKeySeq(cfg.KeySequence, false)
	d.macCounter, d.mleCounter = cfg.FrameCounter, cfg.FrameCounter
	return d
}

// Attached reports whether the device has a parent.
func (d *Device) Attached() bool { return d.state == stateChild }

// RLOC16 returns the short address from the parent.
func (d *Device) RLOC16() uint16 { return d.rloc16 }

// LinkLocal returns the link-local address.
func (d *Device) LinkLocal() [16]byte { return d.ll }

// MeshLocalEID returns the mesh-local address that stays the same across attaches.
func (d *Device) MeshLocalEID() [16]byte { return d.mleid }

// ExtAddr returns the 64 bit extended address.
func (d *Device) ExtAddr() uint64 { return d.ext }

// KeySequence returns the key sequence in use. Save it and pass it as
// Config.KeySequence after a restart.
func (d *Device) KeySequence() uint32 { return d.keySeq }

// FrameCounter returns the next outgoing frame counter. Save it with some
// margin and pass it as Config.FrameCounter after a restart.
func (d *Device) FrameCounter() uint32 { return max(d.macCounter, d.mleCounter) }

// Addresses returns the unicast addresses of the device.
func (d *Device) Addresses() [][16]byte {
	a := [][16]byte{d.ll, d.mleid}
	if d.state == stateChild {
		a = append(a, d.rloc())
	}
	return append(a, d.slaac[:d.nd.nslaac]...)
}

// HandleUDP calls fn for datagrams sent to port.
func (d *Device) HandleUDP(port uint16, fn UDPHandler) error {
	if d.nhandlers == maxHandlers {
		return ErrHandlers
	}
	d.handlers[d.nhandlers] = handler{port, fn}
	d.nhandlers++
	return nil
}

// Attach finds a parent and attaches to it as a child, Thread specification
// section 4.7.1.
func (d *Device) Attach() error {
	d.detach()
	ds := &d.cfg.Dataset
	if err := d.mac.SetChannel(ds.Channel); err != nil {
		return err
	}
	d.mac.SetPANID(ds.PANID)
	for range 3 {
		d.cand = neighbor{}
		d.state = stateParentRequest
		if err := d.sendParentRequest(mle.ScanRouters); err != nil {
			return err
		}
		d.listen(routerWait, stateParentRequest)
		if d.cand.ext == 0 {
			if err := d.sendParentRequest(mle.ScanRouters | mle.ScanEndDevices); err != nil {
				return err
			}
			d.listen(reedWait, stateParentRequest)
		}
		if d.cand.ext == 0 {
			continue
		}
		if d.cand.keySeq != d.keySeq {
			d.setKeySeq(d.cand.keySeq, false)
		}
		d.state = stateChildIDRequest
		if d.sendChildIDRequest() != nil {
			continue
		}
		d.listen(childIDWait, stateChildIDRequest)
		if d.state == stateChild {
			d.lastUpdate = time.Now()
			if d.nd.nslaac > 0 {
				d.sendChildUpdate()
			}
			return nil
		}
	}
	d.detach()
	return ErrNoParent
}

// listen handles frames until wait ends or the state changes from st.
func (d *Device) listen(wait time.Duration, st state) {
	deadline := time.Now().Add(wait)
	for d.state == st {
		left := time.Until(deadline)
		if left <= 0 {
			return
		}
		err := d.mac.Receive(&d.frame, left)
		if err != nil {
			if err != ieee802154.ErrTimeout {
				return
			}
			continue
		}
		d.handleFrame(&d.frame)
	}
}

func (d *Device) detach() {
	d.state = stateDetached
	d.rloc16 = ieee802154.NoShortAddr
	d.mac.SetShortAddr(ieee802154.BroadcastShort)
	d.parent = neighbor{}
	d.updateTries = 0
}

// Process handles received frames for up to timeout and keeps the link to the
// parent. Call it in a loop. It returns ErrDetached when the parent is lost.
func (d *Device) Process(timeout time.Duration) error {
	if d.state != stateChild {
		return ErrNotAttached
	}
	if timeout <= 0 {
		timeout = time.Second
	}
	err := d.mac.Receive(&d.frame, timeout)
	if err == nil {
		d.handleFrame(&d.frame)
	} else if err != ieee802154.ErrTimeout {
		return err
	}
	if d.state != stateChild {
		return ErrDetached
	}
	now := time.Now()
	switch {
	case d.updateTries > 0 && now.Sub(d.updateSent) >= updateWait:
		if d.updateTries >= updateRetries {
			d.detach()
			return ErrDetached
		}
		d.sendChildUpdate()
	case d.updateTries == 0 && now.Sub(d.lastUpdate) >= d.cfg.Timeout/3:
		d.sendChildUpdate()
	}
	return nil
}

// SendUDP sends payload from srcPort to dst and dstPort.
func (d *Device) SendUDP(dst [16]byte, dstPort, srcPort uint16, payload []byte) error {
	if d.state != stateChild {
		return ErrNotAttached
	}
	n := udpHeaderLen + len(payload)
	if ipHeaderLen+n > len(d.tx) {
		return ErrTooBig
	}
	copy(d.tx[ipHeaderLen+udpHeaderLen:], payload)
	d.putUDP(srcPort, dstPort, n)
	return d.sendIP(d.sourceFor(&dst), dst, lneto.IPProtoUDP, hopLimit, n, true)
}

func (d *Device) putUDP(srcPort, dstPort uint16, n int) {
	u := d.tx[ipHeaderLen:]
	binary.BigEndian.PutUint16(u, srcPort)
	binary.BigEndian.PutUint16(u[2:], dstPort)
	binary.BigEndian.PutUint16(u[4:], uint16(n))
}

// sourceFor picks the source address for dst.
func (d *Device) sourceFor(dst *[16]byte) [16]byte {
	if isLinkLocal(dst) || dst[0] == 0xff && dst[1]&0xf <= 2 {
		return d.ll
	}
	p := [8]byte(dst[:8])
	if dst[0] == 0xff || p == d.cfg.Dataset.MeshLocalPrefix || d.nd.nslaac == 0 {
		return d.mleid
	}
	for i := range d.nd.nslaac {
		if d.nd.slaac[i] == p {
			return d.slaac[i]
		}
	}
	return d.slaac[0]
}

func (d *Device) rloc() [16]byte {
	return sixlowpan.Addr(d.cfg.Dataset.MeshLocalPrefix, sixlowpan.IIDFromShort(d.rloc16))
}

// iid returns a stable interface identifier for a prefix, in the manner of RFC 7217.
func (d *Device) iid(prefix [8]byte) uint64 {
	var b [32]byte
	copy(b[:16], d.cfg.Dataset.NetworkKey[:])
	copy(b[16:24], prefix[:])
	binary.BigEndian.PutUint64(b[24:], d.ext)
	sum := sha256.Sum256(b[:])
	return binary.BigEndian.Uint64(sum[:8])
}

func (d *Device) random(b []byte) {
	if _, err := rand.Read(b); err == nil {
		return
	}
	for i := range b {
		d.rnd ^= d.rnd << 13
		d.rnd ^= d.rnd >> 17
		d.rnd ^= d.rnd << 5
		b[i] = byte(d.rnd)
	}
}

// setKeySeq switches keys. A key rotation resets the frame counters, Thread
// specification section 7.1.4, but taking the network key sequence on attach does not.
func (d *Device) setKeySeq(seq uint32, rotate bool) {
	mk, ak := mle.Keys(&d.cfg.Dataset.NetworkKey, seq)
	d.mleBlock.SetKey(&mk)
	d.macBlock.SetKey(&ak)
	d.keySeq = seq
	if rotate {
		d.macCounter, d.mleCounter = 0, 0
	}
	d.tmpValid = false
}

// keys returns the MLE and MAC keys of a key sequence.
func (d *Device) keys(seq uint32) (mleKey, macKey ieee802154.Block) {
	if seq == d.keySeq {
		return d.mleBlock, d.macBlock
	}
	if !d.tmpValid || d.tmpSeq != seq {
		mk, ak := mle.Keys(&d.cfg.Dataset.NetworkKey, seq)
		d.tmpMLE.SetKey(&mk)
		d.tmpMAC.SetKey(&ak)
		d.tmpSeq, d.tmpValid = seq, true
	}
	return d.tmpMLE, d.tmpMAC
}

func (d *Device) handleFrame(f *ieee802154.Frame) {
	if f.Type != ieee802154.FrameData {
		return
	}
	secured := f.SecurityEnabled
	if secured && !d.unsecure(f) {
		return
	}
	d.rssi = f.RSSI
	pkt, err := d.dec.Decode(f.Payload, f.Src, f.Dst, d.nd.ctx[:d.nd.nctx], time.Now())
	if err != nil || pkt == nil {
		return
	}
	d.handleIPv6(pkt, secured)
}

// unsecure checks a frame with MAC security, Thread specification section 7.2.2.
func (d *Device) unsecure(f *ieee802154.Frame) bool {
	s := &f.Security
	if s.Level != 5 || s.KeyIDMode != 1 {
		return false
	}
	var src uint64
	switch {
	case f.Src.Mode == ieee802154.AddrExt:
		src = f.Src.Ext
	case f.Src.Mode == ieee802154.AddrShort && d.parent.ext != 0 && f.Src.Short == d.parent.rloc16:
		src = d.parent.ext
	default:
		return false
	}
	fromParent := d.parent.ext != 0 && src == d.parent.ext
	seq := d.keySeq
	if s.KeyIndex != mle.KeyIndex(seq) {
		if !fromParent || s.KeyIndex != mle.KeyIndex(seq+1) {
			return false
		}
		seq++
	}
	if fromParent && seq == d.parent.keySeq && s.FrameCounter < d.parent.macCounter {
		return false
	}
	_, macKey := d.keys(seq)
	if f.Unsecure(macKey, src) != nil {
		return false
	}
	if fromParent {
		if seq != d.keySeq {
			d.setKeySeq(seq, true)
		}
		d.parent.keySeq = seq
		d.parent.macCounter = s.FrameCounter + 1
	}
	return true
}

func (d *Device) handleIPv6(pkt []byte, secured bool) {
	ip, err := ipv6.NewFrame(pkt)
	if err != nil {
		return
	}
	if v, _, _ := ip.VersionTrafficAndFlow(); v != 6 {
		return
	}
	end := ipHeaderLen + int(ip.PayloadLength())
	src, dst := ip.SourceAddr(), ip.DestinationAddr()
	if end > len(pkt) || !d.isMine(dst) {
		return
	}
	next, off := ip.NextHeader(), ipHeaderLen
	for next == lneto.IPProtoHopByHop || next == lneto.IPProtoIPv6Opts {
		if off+2 > end {
			return
		}
		next = lneto.IPProto(pkt[off])
		off += (int(pkt[off+1]) + 1) * 8
	}
	if off > end {
		return
	}
	b := pkt[off:end]
	switch next {
	case lneto.IPProtoUDP:
		d.handleUDP(src, dst, ip.HopLimit(), b, secured)
	case lneto.IPProtoIPv6ICMP:
		if secured && d.state == stateChild {
			d.handleICMP(src, dst, b)
		}
	}
}

func (d *Device) isMine(a *[16]byte) bool {
	ml := d.cfg.Dataset.MeshLocalPrefix
	if a[0] == 0xff {
		if *a == [16]byte{0xff, 0x02, 15: 1} || *a == [16]byte{0xff, 0x03, 15: 1} {
			return true
		}
		// The link-local and realm-local all Thread nodes addresses, Thread specification section 5.2.2.
		all := [16]byte{0xff, a[1], 0, 64, ml[0], ml[1], ml[2], ml[3], ml[4], ml[5], ml[6], ml[7], 15: 1}
		return (a[1] == 0x32 || a[1] == 0x33) && *a == all
	}
	if *a == d.ll || *a == d.mleid {
		return true
	}
	if d.state != stateChild {
		return false
	}
	if *a == d.rloc() {
		return true
	}
	for i := range d.nd.nslaac {
		if *a == d.slaac[i] {
			return true
		}
	}
	return false
}

func (d *Device) handleUDP(src, dst *[16]byte, hop uint8, b []byte, secured bool) {
	u, err := udp.NewFrame(b)
	if err != nil || int(u.Length()) != len(b) || checksum(src, dst, lneto.IPProtoUDP, b) != 0 {
		return
	}
	payload := b[udpHeaderLen:]
	if u.DestinationPort() == mle.Port {
		if u.SourcePort() == mle.Port && hop == mle.HopLimit && isLinkLocal(src) {
			d.handleMLE(src, dst, payload)
		}
		return
	}
	if !secured || d.state != stateChild {
		return
	}
	for _, h := range d.handlers[:d.nhandlers] {
		if h.port == u.DestinationPort() {
			h.fn(*src, u.SourcePort(), payload)
			return
		}
	}
}

// handleICMP answers an echo request, RFC 4443 section 4.2.
func (d *Device) handleICMP(src, dst *[16]byte, b []byte) {
	if len(b) < 8 || b[0] != 128 || b[1] != 0 || checksum(src, dst, lneto.IPProtoIPv6ICMP, b) != 0 {
		return
	}
	from := *dst
	if from[0] == 0xff {
		from = d.sourceFor(src)
	}
	n := copy(d.tx[ipHeaderLen:], b)
	d.tx[ipHeaderLen] = 129
	d.sendIP(from, *src, lneto.IPProtoIPv6ICMP, hopLimit, n, true)
}

func checksum(src, dst *[16]byte, proto lneto.IPProto, b []byte) uint16 {
	var crc lneto.CRC791
	crc.WriteEven(src[:])
	crc.WriteEven(dst[:])
	crc.AddUint32(uint32(len(b)))
	crc.AddUint32(uint32(proto))
	return crc.PayloadSum16(b)
}

// sendIP sends an IPv6 packet with n bytes of UDP or ICMPv6 at d.tx[40:].
func (d *Device) sendIP(src, dst [16]byte, proto lneto.IPProto, hop uint8, n int, secure bool) error {
	pkt := d.tx[:ipHeaderLen+n]
	ip, _ := ipv6.NewFrame(pkt)
	ip.SetVersionTrafficAndFlow(6, 0, 0)
	ip.SetPayloadLength(uint16(n))
	ip.SetNextHeader(proto)
	ip.SetHopLimit(hop)
	*ip.SourceAddr(), *ip.DestinationAddr() = src, dst
	p := pkt[ipHeaderLen:]
	ck := 2
	if proto == lneto.IPProtoUDP {
		ck = 6
	}
	p[ck], p[ck+1] = 0, 0
	c := checksum(&src, &dst, proto, p)
	if proto == lneto.IPProtoUDP {
		c = lneto.NeverZeroSum(c)
	}
	binary.BigEndian.PutUint16(p[ck:], c)
	return d.sendPacket(pkt, secure)
}

// sendPacket picks the MAC addresses for pkt, then fragments and sends it.
func (d *Device) sendPacket(pkt []byte, secure bool) error {
	ip, _ := ipv6.NewFrame(pkt)
	src, dst := ip.SourceAddr(), ip.DestinationAddr()
	pan := d.mac.PANID()
	attached := d.state == stateChild
	macSrc := ieee802154.ExtAddress(pan, d.ext)
	if attached && binary.BigEndian.Uint64(src[8:]) != sixlowpan.IIDFromExt(d.ext) {
		macSrc = ieee802154.ShortAddress(pan, d.rloc16)
	}
	var macDst ieee802154.Address
	switch {
	case dst[0] == 0xff && secure && attached:
		macDst = ieee802154.ShortAddress(pan, d.parent.rloc16)
	case dst[0] == 0xff:
		macDst = ieee802154.ShortAddress(pan, ieee802154.BroadcastShort)
	case isLinkLocal(dst):
		macDst = ieee802154.ExtAddress(pan, sixlowpan.IIDFromExt(binary.BigEndian.Uint64(dst[8:])))
	case attached:
		macDst = ieee802154.ShortAddress(pan, d.parent.rloc16)
	default:
		return ErrNotAttached
	}
	if err := d.frag.Init(pkt, &macSrc, &macDst, d.nd.ctx[:d.nd.nctx], d.tag); err != nil {
		return err
	}
	d.tag++
	h := ieee802154.Header{Type: ieee802154.FrameData, Version: ieee802154.Version2006, PANIDCompression: true,
		AckRequest: macDst.Mode != ieee802154.AddrShort || macDst.Short != ieee802154.BroadcastShort,
		Dst:        macDst, Src: macSrc, SecurityEnabled: secure,
		Security: ieee802154.Security{Level: 5, KeyIDMode: 1, KeyIndex: mle.KeyIndex(d.keySeq)}}
	max := ieee802154.MaxFrame - h.Len()
	if secure {
		max -= ieee802154.MICLen(5)
	}
	for {
		n, err := d.frag.Next(d.out[:max])
		if err != nil || n == 0 {
			return err
		}
		fh := h
		if secure {
			fh.Security.FrameCounter = d.macCounter
			d.macCounter++
			err = d.mac.SendSecured(&fh, d.out[:n], d.macBlock)
		} else {
			fh.SecurityEnabled = false
			err = d.mac.Send(&fh, d.out[:n])
		}
		if err != nil {
			return err
		}
	}
}

func isLinkLocal(a *[16]byte) bool {
	return a[0] == 0xfe && a[1] == 0x80 && a[2]|a[3]|a[4]|a[5]|a[6]|a[7] == 0
}

// mleStart begins an MLE message in d.tx after the IPv6 and UDP headers.
func (d *Device) mleStart(cmd mle.Command) []byte {
	h := mle.Header{FrameCounter: d.mleCounter, KeySeq: d.keySeq}
	b := h.AppendHeader(d.tx[ipHeaderLen+udpHeaderLen : ipHeaderLen+udpHeaderLen])
	return append(b, byte(cmd))
}

func (d *Device) mleSend(msg []byte, dst [16]byte) error {
	out, err := mle.Seal(d.mleBlock, msg, &d.ll, &dst, d.ext)
	if err != nil {
		return err
	}
	d.mleCounter++
	n := udpHeaderLen + len(out)
	d.putUDP(mle.Port, mle.Port, n)
	return d.sendIP(d.ll, dst, lneto.IPProtoUDP, mle.HopLimit, n, false)
}

func (d *Device) parentLL() [16]byte {
	return sixlowpan.LinkLocal(sixlowpan.IIDFromExt(d.parent.ext))
}

func (d *Device) timeoutSecs() uint32 {
	return uint32(d.cfg.Timeout / time.Second)
}

func (d *Device) appendTimestamp(b []byte) []byte {
	if ts := d.cfg.Dataset.ActiveTimestamp; ts != 0 {
		b = append(b, mle.TLVActiveTimestamp, 8)
		b = binary.BigEndian.AppendUint64(b, ts)
	}
	return b
}

// appendAddresses adds the Address Registration TLV with the mesh-local EID
// and the SLAAC addresses, Thread specification section 4.5.26.
func (d *Device) appendAddresses(b []byte) []byte {
	b = append(b, mle.TLVAddressRegistration, 0)
	start := len(b)
	b = append(b, 0x80)
	b = binary.BigEndian.AppendUint64(b, binary.BigEndian.Uint64(d.mleid[8:]))
	for i := range d.nd.nslaac {
		a := &d.slaac[i]
		if id, ok := d.nd.contextFor([8]byte(a[:8])); ok {
			b = append(b, 0x80|id)
			b = append(b, a[8:]...)
		} else {
			b = append(b, 0)
			b = append(b, a[:]...)
		}
	}
	b[start-1] = byte(len(b) - start)
	return b
}

func (d *Device) sendParentRequest(scan uint8) error {
	d.random(d.challenge[:])
	b := d.mleStart(mle.CmdParentRequest)
	b = mle.AppendTLV(b, mle.TLVMode, mode)
	b = mle.AppendTLV(b, mle.TLVChallenge, d.challenge[:]...)
	b = mle.AppendTLV(b, mle.TLVScanMask, scan)
	b = mle.AppendU16(b, mle.TLVVersion, mle.Version)
	return d.mleSend(b, [16]byte{0xff, 0x02, 15: 2})
}

func (d *Device) sendChildIDRequest() error {
	b := d.mleStart(mle.CmdChildIDRequest)
	b = mle.AppendTLV(b, mle.TLVResponse, d.cand.challenge[:d.cand.nchallenge]...)
	b = mle.AppendU32(b, mle.TLVLinkFrameCounter, d.macCounter)
	b = mle.AppendU32(b, mle.TLVMLEFrameCounter, d.mleCounter)
	b = mle.AppendTLV(b, mle.TLVMode, mode)
	b = mle.AppendU32(b, mle.TLVTimeout, d.timeoutSecs())
	b = mle.AppendU16(b, mle.TLVVersion, mle.Version)
	b = d.appendAddresses(b)
	b = mle.AppendTLV(b, mle.TLVRequest, mle.TLVAddress16, mle.TLVNetworkData)
	b = d.appendTimestamp(b)
	return d.mleSend(b, sixlowpan.LinkLocal(sixlowpan.IIDFromExt(d.cand.ext)))
}

func (d *Device) sendChildUpdate() error {
	b := d.mleStart(mle.CmdChildUpdateRequest)
	b = mle.AppendTLV(b, mle.TLVMode, mode)
	b = mle.AppendU16(b, mle.TLVSourceAddress, d.rloc16)
	b = d.leader.Append(b)
	b = mle.AppendU32(b, mle.TLVTimeout, d.timeoutSecs())
	b = d.appendAddresses(b)
	d.updateTries++
	d.updateSent = time.Now()
	return d.mleSend(b, d.parentLL())
}

func (d *Device) sendChildUpdateResponse(challenge []byte) error {
	b := d.mleStart(mle.CmdChildUpdateResponse)
	b = mle.AppendU16(b, mle.TLVSourceAddress, d.rloc16)
	b = mle.AppendTLV(b, mle.TLVMode, mode)
	b = d.leader.Append(b)
	b = mle.AppendU32(b, mle.TLVTimeout, d.timeoutSecs())
	b = d.appendAddresses(b)
	if len(challenge) > 0 {
		b = mle.AppendTLV(b, mle.TLVResponse, challenge...)
		b = mle.AppendU32(b, mle.TLVLinkFrameCounter, d.macCounter)
		b = mle.AppendU32(b, mle.TLVMLEFrameCounter, d.mleCounter)
	}
	return d.mleSend(b, d.parentLL())
}

func (d *Device) sendDataRequest() error {
	b := d.mleStart(mle.CmdDataRequest)
	b = mle.AppendTLV(b, mle.TLVRequest, mle.TLVNetworkData)
	b = d.appendTimestamp(b)
	return d.mleSend(b, d.parentLL())
}

func (d *Device) handleMLE(src, dst *[16]byte, msg []byte) {
	h, err := mle.DecodeHeader(msg)
	if err != nil {
		return
	}
	sender := sixlowpan.IIDFromExt(binary.BigEndian.Uint64(src[8:]))
	mleKey, _ := d.keys(h.KeySeq)
	cmd, tlvs, err := mle.Open(mleKey, msg, src, dst, sender)
	if err != nil {
		return
	}
	fromParent := d.state == stateChild && sender == d.parent.ext
	if fromParent {
		p := &d.parent
		if h.KeySeq < p.keySeq || h.KeySeq == p.keySeq && h.FrameCounter < p.mleCounter {
			return
		}
		if h.KeySeq > p.keySeq {
			p.keySeq, p.macCounter = h.KeySeq, 0
		}
		p.mleCounter = h.FrameCounter + 1
		if h.KeySeq > d.keySeq {
			d.setKeySeq(h.KeySeq, true)
		}
	}
	switch {
	case cmd == mle.CmdParentResponse && d.state == stateParentRequest:
		d.handleParentResponse(sender, &h, tlvs)
	case cmd == mle.CmdChildIDResponse && d.state == stateChildIDRequest && sender == d.cand.ext:
		d.handleChildIDResponse(&h, tlvs)
	case fromParent && cmd == mle.CmdChildUpdateResponse:
		if _, ok := mle.Find(tlvs, mle.TLVStatus); ok {
			// The parent no longer has this child, Thread specification section 4.7.4.
			d.detach()
			return
		}
		d.updateTries = 0
		d.lastUpdate = time.Now()
		d.updateLeader(tlvs)
	case fromParent && cmd == mle.CmdChildUpdateRequest:
		challenge, _ := mle.Find(tlvs, mle.TLVChallenge)
		d.updateLeader(tlvs)
		d.sendChildUpdateResponse(challenge)
	case fromParent && cmd == mle.CmdDataResponse:
		d.updateLeader(tlvs)
	}
}

func (d *Device) handleParentResponse(sender uint64, h *mle.Header, tlvs []byte) {
	resp, ok := mle.Find(tlvs, mle.TLVResponse)
	if !ok || !bytes.Equal(resp, d.challenge[:]) {
		return
	}
	rloc, ok1 := mle.FindU16(tlvs, mle.TLVSourceAddress)
	lfc, ok2 := mle.FindU32(tlvs, mle.TLVLinkFrameCounter)
	ch, ok3 := mle.Find(tlvs, mle.TLVChallenge)
	lm, ok4 := mle.Find(tlvs, mle.TLVLinkMargin)
	ldv, _ := mle.Find(tlvs, mle.TLVLeaderData)
	ld, ok5 := mle.DecodeLeaderData(ldv)
	_, ok6 := mle.FindU16(tlvs, mle.TLVVersion)
	if !ok1 || !ok2 || !ok3 || !ok4 || !ok5 || !ok6 || len(ch) < 4 || len(ch) > 8 || len(lm) < 1 {
		return
	}
	mfc, ok := mle.FindU32(tlvs, mle.TLVMLEFrameCounter)
	if !ok {
		mfc = lfc
	}
	margin := min(int(d.rssi)-noiseFloor, int(lm[0]))
	if d.cand.ext != 0 && margin <= d.cand.margin {
		return
	}
	c := neighbor{ext: sender, rloc16: rloc, keySeq: h.KeySeq, macCounter: lfc, mleCounter: mfc, margin: margin, leader: ld}
	c.nchallenge = copy(c.challenge[:], ch)
	d.cand = c
}

func (d *Device) handleChildIDResponse(h *mle.Header, tlvs []byte) {
	src, ok1 := mle.FindU16(tlvs, mle.TLVSourceAddress)
	a16, ok2 := mle.FindU16(tlvs, mle.TLVAddress16)
	ldv, _ := mle.Find(tlvs, mle.TLVLeaderData)
	ld, ok3 := mle.DecodeLeaderData(ldv)
	nd, ok4 := mle.Find(tlvs, mle.TLVNetworkData)
	// A child RLOC16 has the router ID of its parent and a child ID, Thread specification section 5.2.1.
	if !ok1 || !ok2 || !ok3 || !ok4 || a16&0x1ff == 0 || a16&0xfc00 != src || h.FrameCounter < d.cand.mleCounter {
		return
	}
	d.parent = d.cand
	d.parent.rloc16 = src
	d.parent.mleCounter = h.FrameCounter + 1
	d.leader = ld
	d.rloc16 = a16
	d.mac.SetShortAddr(a16)
	d.setNetData(nd)
	d.state = stateChild
	d.updateTries = 0
}

// updateLeader takes new network data, or asks for it when the leader data
// shows a new version, Thread specification section 4.7.6.
func (d *Device) updateLeader(tlvs []byte) {
	v, _ := mle.Find(tlvs, mle.TLVLeaderData)
	ld, ok := mle.DecodeLeaderData(v)
	if !ok || ld.PartitionID == d.leader.PartitionID && ld.DataVersion == d.leader.DataVersion {
		return
	}
	if nd, ok := mle.Find(tlvs, mle.TLVNetworkData); ok {
		d.leader = ld
		d.setNetData(nd)
		return
	}
	d.sendDataRequest()
}

func (d *Device) setNetData(v []byte) {
	old, oldN := d.slaac, d.nd.nslaac
	d.nd.parse(v, d.cfg.Dataset.MeshLocalPrefix)
	d.slaac = [maxSLAAC][16]byte{}
	for i := range d.nd.nslaac {
		p := d.nd.slaac[i]
		d.slaac[i] = sixlowpan.Addr(p, d.iid(p))
	}
	if oldN != d.nd.nslaac || old != d.slaac {
		// Register the new addresses with the next Process.
		d.lastUpdate = time.Time{}
	}
}
