package meshcore

import (
	"crypto/rand"
	"encoding/binary"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/soypat/lcrypto/sha256"
	"tinygo.org/x/drivers/lora"
)

var (
	ErrTooBig      = errors.New("meshcore: message too big")
	ErrKey         = errors.New("meshcore: private key gives a reserved hash, make another")
	ErrRandom      = errors.New("meshcore: no random number generator for a private key")
	ErrChannel     = errors.New("meshcore: too many channels")
	ErrChannelInit = errors.New("meshcore: channel not made with NewChannel")
	ErrName        = errors.New("meshcore: an advert needs a name")
	ErrText        = errors.New("meshcore: text has a zero byte, a control byte or bad UTF-8")
	ErrContact     = errors.New("meshcore: contact not from this node")
	ErrQueueFull   = errors.New("meshcore: send queue full, call Process")
)

var randRead = rand.Read

const (
	defaultTxPower = 20 // LORA_TX_POWER in the firmware
	maxChannels    = 4
	seenLen        = 32
	pendingLen     = 4
	txTimeoutMs    = 15000
	ackLen         = 6 // the ACK hash, the extra attempt byte and a random byte
	// Delays from src/helpers/BaseChatMesh.cpp and src/Mesh.cpp.
	ackDelay  = 200 * time.Millisecond // TXT_ACK_DELAY
	pathDelay = 500 * time.Millisecond
	// defaultEpoch is the Unix time without a Clock, 2026-01-01.
	defaultEpoch = 1767225600
	// maxCombinedPath is MAX_COMBINED_PATH in src/Mesh.cpp.
	maxCombinedPath = MaxPayloadLen - 2 - blockLen
)

// Config sets up a Node.
type Config struct {
	// PrivateKey is the 64 byte MeshCore key, such as one exported from the
	// app. Keep it across restarts, since contacts know a node by its key.
	// Nil makes a new one.
	PrivateKey  *[PrivateKeySize]byte
	Name        string
	HasLocation bool
	Lat, Lon    int32      // degrees times 1e6
	Preset      *Preset    // nil is USA
	SyncWord    uint16     // 0 is SyncWordSX126x, use SyncWord for SX127x
	TxPower     int8       // dBm, 0 is 20
	Channels    []*Channel // nil is the Public channel, at most 4
	// Clock returns the Unix time. Nil counts from 2026-01-01 at each start,
	// and then other nodes drop new adverts until the count passes the last one.
	Clock func() uint32
}

// TextHandler gets a direct text message from a contact.
type TextHandler func(c *Contact, timestamp uint32, text []byte)

// ChannelHandler gets a channel message, which holds "sender: text".
type ChannelHandler func(ch *Channel, timestamp uint32, text []byte)

// AdvertHandler gets a valid advert and the contact it added or updated.
type AdvertHandler func(c *Contact, a *Advert)

// AckHandler gets the ACK code of a message that arrived, as SendText returns.
type AckHandler func(ack uint32)

type pending struct {
	at time.Time
	n  int
	b  [MaxPacketLen]byte
}

// Node is a MeshCore chat node. It is not safe for concurrent use.
type Node struct {
	radio    lora.Radio
	cfg      Config
	preset   *Preset
	id       identity
	contacts contacts
	channels [maxChannels]*Channel
	nch      int
	rng      uint32
	start    time.Time
	lastTime uint32

	seen     [seenLen][HashLen]byte
	seenNext int
	pending  [pendingLen]pending

	onText    TextHandler
	onChannel ChannelHandler
	onAdvert  AdvertHandler
	onAck     AckHandler

	pkt    Packet
	advert Advert
	ack    [ackLen]byte
	rx     [MaxPacketLen]byte
	tx     [MaxPacketLen]byte
	plain  [MaxPayloadLen]byte
	body   [MaxPayloadLen]byte
	ret    [maxCombinedPath]byte
	msg    [PublicKeySize + 4 + maxAppData]byte
}

// New returns a node on the radio. Call Configure before use.
func New(radio lora.Radio, cfg Config) (*Node, error) {
	var seed [SeedSize + 4]byte
	_, randErr := randRead(seed[:])
	if strings.IndexByte(cfg.Name, 0) >= 0 {
		// Receivers end the name at a zero byte, see AdvertDataParser.
		return nil, ErrText
	}
	if cfg.Preset == nil {
		cfg.Preset = &USA
	}
	if cfg.SyncWord == 0 {
		cfg.SyncWord = SyncWordSX126x
	}
	if cfg.TxPower == 0 {
		cfg.TxPower = defaultTxPower
	}
	n := &Node{radio: radio, cfg: cfg, preset: cfg.Preset, start: time.Now()}
	n.rng = binary.LittleEndian.Uint32(seed[SeedSize:]) | 1
	if cfg.PrivateKey != nil {
		if err := n.id.init(cfg.PrivateKey); err != nil {
			return nil, err
		}
		if !validKey(n.id.pub[:]) {
			return nil, ErrKey
		}
	} else {
		if randErr != nil {
			return nil, ErrRandom
		}
		// LocalIdentity::validatePrivateKey refuses 1 in 128 keys, so draw again.
		for {
			key := NewPrivateKey((*[SeedSize]byte)(seed[:SeedSize]))
			err := n.id.init(&key)
			clear(key[:])
			if err != nil {
				return nil, err
			}
			if validKey(n.id.pub[:]) {
				break
			}
			if _, err := randRead(seed[:SeedSize]); err != nil {
				return nil, ErrRandom
			}
		}
	}
	clear(seed[:SeedSize])
	chs := cfg.Channels
	if chs == nil {
		chs = []*Channel{NewPublicChannel()}
	}
	if len(chs) > maxChannels {
		return nil, ErrChannel
	}
	for _, ch := range chs {
		if ch == nil || ch.secret.block == nil {
			return nil, ErrChannelInit
		}
	}
	n.nch = copy(n.channels[:], chs)
	return n, nil
}

// PublicKey returns the public key, which other nodes know this node by.
func (n *Node) PublicKey() [PublicKeySize]byte { return n.id.pub }

// Configure sets up the radio for the preset.
func (n *Node) Configure() {
	p := n.preset
	r := n.radio
	// LoraConfig is the only way to set Ldr, and it changes the sync word, so the setters follow.
	r.LoraConfig(lora.Config{Ldr: p.lowDataRate()})
	r.SetFrequency(p.FrequencyHz)
	r.SetBandwidth(p.Bandwidth)
	r.SetSpreadingFactor(p.SpreadingFactor)
	r.SetCodingRate(p.CodingRate)
	r.SetPreambleLength(p.Preamble())
	r.SetSyncWord(n.cfg.SyncWord)
	r.SetHeaderType(lora.HeaderExplicit)
	r.SetCrc(true)
	r.SetIqMode(lora.IQStandard)
	r.SetTxPower(n.cfg.TxPower)
}

// HandleText sets the handler of direct text messages.
func (n *Node) HandleText(h TextHandler) { n.onText = h }

// HandleChannel sets the handler of channel messages.
func (n *Node) HandleChannel(h ChannelHandler) { n.onChannel = h }

// HandleAdvert sets the handler of adverts.
func (n *Node) HandleAdvert(h AdvertHandler) { n.onAdvert = h }

// HandleAck sets the handler of ACKs.
func (n *Node) HandleAck(h AckHandler) { n.onAck = h }

// Contacts returns the known contacts.
func (n *Node) Contacts() []Contact { return n.contacts.list[:n.contacts.n] }

// Contact returns the contact with a public key, or nil.
func (n *Node) Contact(pub []byte) *Contact { return n.contacts.find(pub) }

// AddContact adds a node by its public key, so messages from it are read before
// its advert comes.
func (n *Node) AddContact(pub []byte, name string) (*Contact, error) {
	c := n.contacts.find(pub)
	if c == nil {
		var err error
		if c, err = n.contacts.add(&n.id, pub); err != nil {
			return nil, err
		}
		c.Type = NodeChat
	}
	c.nameLen = uint8(copy(c.name[:], name))
	return c, nil
}

// now returns the Unix time, always more than the last, as
// RTCClock::getCurrentTimeUnique.
func (n *Node) now() uint32 {
	var t uint32
	if n.cfg.Clock != nil {
		t = n.cfg.Clock()
	} else {
		t = defaultEpoch + uint32(time.Since(n.start)/time.Second)
	}
	if t <= n.lastTime {
		t = n.lastTime + 1
	}
	n.lastTime = t
	return t
}

// SendAdvert sends the advert of this node. A flood advert crosses repeaters,
// and a zero hop one only reaches nodes in range.
func (n *Node) SendAdvert(flood bool) error {
	a := Advert{Type: NodeChat, HasLocation: n.cfg.HasLocation, Lat: n.cfg.Lat, Lon: n.cfg.Lon}
	appData := a.appendAppData(n.plain[:0], n.cfg.Name)
	if appData[0]&advName == 0 {
		// Receivers drop an advert without a name, see BaseChatMesh::onAdvertRecv.
		return ErrName
	}
	ts := n.now()
	var sig [SignatureSize]byte
	if err := n.id.sign(&sig, signedMessage(n.msg[:0], &n.id.pub, ts, appData)); err != nil {
		return err
	}
	b := signedMessage(n.body[:0], &n.id.pub, ts, nil)
	b = append(b, sig[:]...)
	b = append(b, appData...)
	if flood {
		return n.sendFlood(PayloadAdvert, b)
	}
	return n.sendDirect(PayloadAdvert, 0, nil, b)
}

// SendText sends a text message to a contact, direct when its path is known
// and flooded otherwise. It returns the ACK code the contact answers with.
func (n *Node) SendText(c *Contact, text string) (uint32, error) {
	if c == nil || c.secret.block == nil {
		return 0, ErrContact
	}
	if len(text) > MaxTextLen {
		return 0, ErrTooBig
	}
	if !validText(text) {
		return 0, ErrText
	}
	data := appendText(n.plain[:0], n.now(), txtPlain, "", text)
	ack := n.ackHash(data, &n.id.pub)
	b := n.datagram(c, data)
	if c.hasPath {
		return ack, n.sendDirect(PayloadText, c.pathLen, c.path[:], b)
	}
	return ack, n.sendFlood(PayloadText, b)
}

// SendChannel sends a text message to a channel as "name: text".
func (n *Node) SendChannel(ch *Channel, text string) error {
	if ch == nil || ch.secret.block == nil {
		return ErrChannelInit
	}
	if len(n.cfg.Name)+2+len(text) > MaxTextLen {
		return ErrTooBig
	}
	if strings.IndexByte(text, 0) >= 0 {
		// The receiver ends the text at a zero byte, see parseText.
		return ErrText
	}
	data := appendText(n.plain[:0], n.now(), txtPlain, n.cfg.Name, ": ")
	data = append(data, text...)
	b := append(n.body[:0], ch.hash)
	b = ch.secret.seal(b, data)
	return n.sendFlood(PayloadGroupText, b)
}

// validText reports whether stock nodes take text in a direct message. They
// drop bad UTF-8 and control bytes, see isValidUtf8TextAndPadding.
func validText(text string) bool {
	for i := range len(text) {
		if c := text[i]; c < 0x20 && c != '\t' && c != '\n' && c != '\r' {
			return false
		}
	}
	return utf8.ValidString(text)
}

// ackHash is the first 4 bytes of the SHA-256 of the message and the sender's
// key, as in BaseChatMesh::composeMsgPacket.
func (n *Node) ackHash(msg []byte, pub *[PublicKeySize]byte) uint32 {
	var d sha256.Digest
	var sum [32]byte
	d.Init()
	d.Write(msg)
	d.Write(pub[:])
	d.Sum(sum[:0])
	return binary.LittleEndian.Uint32(sum[:])
}

// datagram builds an encrypted payload to a contact into n.body, as
// Mesh::createDatagram.
func (n *Node) datagram(c *Contact, data []byte) []byte {
	b := append(n.body[:0], c.Hash(), n.id.pub[0])
	return c.secret.seal(b, data)
}

// pathReturn builds a PATH payload into n.body that tells c the route path to
// this node and carries an extra payload, as Mesh::createPathReturn.
func (n *Node) pathReturn(c *Contact, pathLen uint8, path []byte, extraType PayloadType, extra []byte) []byte {
	if len(path)+len(extra)+5 > maxCombinedPath {
		return nil
	}
	d := append(n.ret[:0], pathLen)
	d = append(d, path...)
	if len(extra) > 0 {
		d = append(d, byte(extraType))
		d = append(d, extra...)
	} else {
		// A random tail makes the packet hash unique.
		d = append(d, 0xFF)
		d = binary.LittleEndian.AppendUint32(d, n.random())
	}
	return n.datagram(c, d)
}

func (n *Node) sendFlood(t PayloadType, payload []byte) error {
	p := Packet{Route: RouteFlood, Type: t, PathLen: encodePathLen(n.preset.pathHashSize(), 0), Payload: payload}
	return n.transmit(&p, 0)
}

func (n *Node) sendDirect(t PayloadType, pathLen uint8, path []byte, payload []byte) error {
	p := Packet{Route: RouteDirect, Type: t, PathLen: pathLen, Payload: payload}
	copy(p.Path[:], path)
	return n.transmit(&p, 0)
}

// transmit sends p now or queues it to send after delay. It marks p seen, so a
// copy that comes back from a repeater is dropped. A send leaves one queue slot
// free for the replies that later queues.
func (n *Node) transmit(p *Packet, delay time.Duration) error {
	at := time.Now().Add(delay)
	if delay == 0 {
		// Wait behind queued packets, so an ACK goes before a reply to the message.
		last, ok := n.lastDue()
		if !ok {
			n.markSeen(p.Hash())
			return n.radio.Tx(p.Append(n.tx[:0]), txTimeoutMs)
		}
		at = last.Add(time.Nanosecond)
	}
	var free *pending
	nfree := 0
	for i := range pendingLen {
		if q := &n.pending[i]; q.n == 0 {
			free = q
			nfree++
		}
	}
	if nfree == 0 || (delay == 0 && nfree == 1) {
		return ErrQueueFull
	}
	n.markSeen(p.Hash())
	free.n = len(p.Append(free.b[:0]))
	free.at = at
	return nil
}

// later queues a reply. When the queue is full the reply is dropped, and the
// sender tries again.
func (n *Node) later(route uint8, t PayloadType, pathLen uint8, path []byte, payload []byte, delay time.Duration) {
	p := Packet{Route: route, Type: t, PathLen: pathLen, Payload: payload}
	if route == RouteFlood {
		p.PathLen = encodePathLen(n.preset.pathHashSize(), 0)
	} else {
		copy(p.Path[:], path)
	}
	n.transmit(&p, delay)
}

// Process receives and handles packets and sends queued packets until timeout.
func (n *Node) Process(timeout time.Duration) error {
	end := time.Now().Add(timeout)
	for {
		now := time.Now()
		if b := n.due(now); b != nil {
			if err := n.radio.Tx(b, txTimeoutMs); err != nil {
				return err
			}
			continue
		}
		wait := end.Sub(now)
		if wait <= 0 {
			return nil
		}
		if at, ok := n.nextDue(); ok && at.Sub(now) < wait {
			wait = at.Sub(now)
		}
		ms := uint32(wait / time.Millisecond)
		if ms == 0 {
			ms = 1
		}
		b, err := n.radio.Rx(ms)
		if err != nil {
			return err
		}
		if len(b) > 0 {
			n.receive(b)
		}
	}
}

// receive handles a packet as Mesh::onRecvPacket does with forwarding off.
func (n *Node) receive(b []byte) {
	p := &n.pkt
	if p.Parse(n.rx[:copy(n.rx[:], b)]) != nil {
		return
	}
	if !p.IsFlood() && p.Hops() > 0 && p.Type != PayloadAck {
		// A direct packet for other nodes. An ACK on its way back may be ours.
		return
	}
	h := p.Hash()
	if n.wasSeen(h) {
		return
	}
	n.markSeen(h)
	switch p.Type {
	case PayloadAck:
		if len(p.Payload) >= 4 && n.onAck != nil {
			n.onAck(binary.LittleEndian.Uint32(p.Payload))
		}
	case PayloadText, PayloadPath:
		n.receiveDatagram(p)
	case PayloadGroupText:
		n.receiveGroup(p)
	case PayloadAdvert:
		n.receiveAdvert(p)
	}
}

func (n *Node) receiveDatagram(p *Packet) {
	if len(p.Payload) <= 2+macLen || p.Payload[0] != n.id.pub[0] {
		return
	}
	src := p.Payload[1]
	for i := range n.contacts.n {
		c := &n.contacts.list[i]
		if c.Hash() != src {
			continue
		}
		// Decrypt in place, so a send from the handler keeps the text.
		data, ok := c.secret.open(p.Payload[2+macLen:], p.Payload[2:])
		if !ok {
			continue
		}
		if p.Type == PayloadText {
			n.receiveText(p, c, data)
		} else {
			n.receivePath(p, c, data)
		}
		return
	}
}

func (n *Node) receiveText(p *Packet, c *Contact, data []byte) {
	ts, flags, text, ok := parseText(data)
	if !ok || len(data) <= textHeadLen || flags>>2 != txtPlain {
		return
	}
	m := textHeadLen + len(text)
	ack := &n.ack
	binary.LittleEndian.PutUint32(ack[:], n.ackHash(data[:m], &c.PublicKey))
	ack[4] = 0
	if m+1 < len(data) {
		// The attempt number past 3 hides after the text, see composeMsgPacket.
		ack[4] = data[m+1]
	}
	ack[5] = byte(n.random())
	// Queue the ACK first, so a reply from the handler goes after it.
	switch {
	case p.IsFlood():
		// Tell the sender the route here and carry the ACK, as BaseChatMesh::onPeerDataRecv.
		if b := n.pathReturn(c, p.PathLen, p.PathBytes(), PayloadAck, ack[:]); b != nil {
			n.later(RouteFlood, PayloadPath, 0, nil, b, ackDelay)
		}
	case c.hasPath:
		n.later(RouteDirect, PayloadAck, c.pathLen, c.path[:], ack[:], ackDelay)
	default:
		n.later(RouteFlood, PayloadAck, 0, nil, ack[:], ackDelay)
	}
	if n.onText != nil {
		n.onText(c, ts, text)
	}
}

func (n *Node) receivePath(p *Packet, c *Contact, data []byte) {
	pathLen := data[0]
	k := pathBytes(pathLen)
	if k < 0 || 1+k >= len(data) {
		return
	}
	c.setPath(pathLen, data[1:1+k])
	extraType := PayloadType(data[1+k] & 0x0F)
	extra := data[2+k:]
	if extraType == PayloadAck && len(extra) >= 4 && n.onAck != nil {
		n.onAck(binary.LittleEndian.Uint32(extra))
	}
	if p.IsFlood() {
		// Send the reciprocal path back direct, as Mesh::onRecvPacket.
		if b := n.pathReturn(c, p.PathLen, p.PathBytes(), 0, nil); b != nil {
			n.later(RouteDirect, PayloadPath, c.pathLen, c.path[:], b, pathDelay)
		}
	}
}

func (n *Node) receiveGroup(p *Packet) {
	if len(p.Payload) <= 1+macLen {
		return
	}
	for _, ch := range n.channels[:n.nch] {
		if ch.hash != p.Payload[0] {
			continue
		}
		data, ok := ch.secret.open(p.Payload[1+macLen:], p.Payload[1:])
		if !ok {
			continue
		}
		ts, flags, text, ok := parseText(data)
		if ok && flags>>2 == txtPlain && n.onChannel != nil {
			n.onChannel(ch, ts, text)
		}
		return
	}
}

func (n *Node) receiveAdvert(p *Packet) {
	a := &n.advert
	sig, appData, err := parseAdvert(a, p.Payload)
	if err != nil || a.PublicKey == n.id.pub || len(a.Name) == 0 {
		return
	}
	if !n.id.verify(a.PublicKey[:], signedMessage(n.msg[:0], &a.PublicKey, a.Timestamp, appData), sig) {
		return
	}
	c := n.contacts.find(a.PublicKey[:])
	if c != nil && a.Timestamp <= c.LastAdvert {
		// A replay, as BaseChatMesh::onAdvertRecv drops.
		return
	}
	if c == nil {
		if c, err = n.contacts.add(&n.id, a.PublicKey[:]); err != nil {
			return
		}
	}
	c.Type = a.Type
	c.LastAdvert = a.Timestamp
	c.setName(a.Name)
	if a.HasLocation {
		c.Lat, c.Lon = a.Lat, a.Lon
	}
	if n.onAdvert != nil {
		n.onAdvert(c, a)
	}
}

// due returns a queued packet to send now and removes it from the queue.
// due returns the earliest queued packet that is due, or nil.
func (n *Node) due(now time.Time) []byte {
	var first *pending
	for i := range pendingLen {
		q := &n.pending[i]
		if q.n != 0 && !now.Before(q.at) && (first == nil || q.at.Before(first.at)) {
			first = q
		}
	}
	if first == nil {
		return nil
	}
	b := first.b[:first.n]
	first.n = 0
	return b
}

func (n *Node) lastDue() (time.Time, bool) {
	var at time.Time
	ok := false
	for i := range pendingLen {
		q := &n.pending[i]
		if q.n != 0 && (!ok || q.at.After(at)) {
			at, ok = q.at, true
		}
	}
	return at, ok
}

func (n *Node) nextDue() (time.Time, bool) {
	var at time.Time
	ok := false
	for i := range pendingLen {
		q := &n.pending[i]
		if q.n != 0 && (!ok || q.at.Before(at)) {
			at, ok = q.at, true
		}
	}
	return at, ok
}

func (n *Node) wasSeen(h [HashLen]byte) bool {
	for i := range seenLen {
		if n.seen[i] == h {
			return true
		}
	}
	return false
}

func (n *Node) markSeen(h [HashLen]byte) {
	n.seen[n.seenNext] = h
	n.seenNext = (n.seenNext + 1) % seenLen
}

// random is xorshift32.
func (n *Node) random() uint32 {
	x := n.rng
	x ^= x << 13
	x ^= x >> 17
	x ^= x << 5
	n.rng = x
	return x
}
