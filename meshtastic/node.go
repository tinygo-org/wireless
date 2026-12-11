package meshtastic

import (
	"crypto/rand"
	"encoding/binary"
	"errors"
	"time"

	"tinygo.org/x/drivers/lora"
)

var (
	ErrTooBig   = errors.New("meshtastic: payload too big")
	ErrHandlers = errors.New("meshtastic: too many handlers")
	ErrRandom   = errors.New("meshtastic: PKI needs a random number generator")
)

var randRead = rand.Read

const (
	defaultHopLimit = 3
	// Node numbers below 4 are reserved, NUM_RESERVED in the firmware.
	numReserved  = 4
	maxHandlers  = 8
	seenLen      = 32
	pendingLen   = 4
	txTimeoutMs  = 15000
	nodeInfoWait = time.Minute
	// Contention window sizes, CWmin and CWmax in RadioInterface.h.
	cwMid = 5
	cwMax = 8
)

// Config sets up a Node. The zero value is a client on the US LongFast channel.
type Config struct {
	NodeNum       uint32   // 0 picks a random one, see NodeNumFrom for a stable one
	Region        *Region  // nil is US
	Preset        Preset   // modem preset
	Slot          uint32   // frequency slot from 1, 0 picks it from the channel name
	Channel       *Channel // nil is the default channel of the preset
	User          User     // sent in NodeInfo, ID is set from NodeNum when empty
	HopLimit      uint8    // 0 is 3
	SyncWord      uint16   // 0 is SyncWordSX126x, use SyncWord for SX127x
	TxPower       int8     // dBm, 0 or above the region limit is the region limit
	NoRebroadcast bool     // like the CLIENT_MUTE role

	// PrivateKey is the X25519 key for direct messages. Keep it across restarts,
	// since other nodes keep the first public key they see. Nil or a licensed
	// User turns direct messages off.
	PrivateKey *[KeySize]byte
	// PKIBlock is the AES for direct messages, nil is a SoftBlock. It may be the
	// Block of the channel.
	PKIBlock Block
}

// Handler gets a packet sent to this node or to everyone on its channel.
type Handler func(h *Header, d *Data)

type packetKey struct {
	from, id uint32
}

type pending struct {
	key packetKey
	at  time.Time
	n   int
	b   [MaxPacketLen]byte
}

// Node is a Meshtastic client node. It is not safe for concurrent use.
type Node struct {
	radio    lora.Radio
	cfg      Config
	ch       *Channel
	freq     uint32
	slotTime time.Duration
	nextID   uint32
	rng      uint32

	seen     [seenLen]packetKey
	seenNext int
	pending  [pendingLen]pending

	handlers  [maxHandlers]Handler
	ports     [maxHandlers]PortNum
	nhandlers int
	lastInfo  time.Time
	pki       *pki
	shared    bool

	rx    [MaxPacketLen]byte
	tx    [MaxPacketLen]byte
	data  [MaxPayloadLen]byte
	inner [MaxPayloadLen]byte
}

// New returns a node on the radio. Call Configure before use.
func New(radio lora.Radio, cfg Config) (*Node, error) {
	var seed [12]byte
	_, randErr := randRead(seed[:])
	if cfg.NodeNum == 0 {
		cfg.NodeNum = binary.LittleEndian.Uint32(seed[0:])
	}
	cfg.NodeNum = validNodeNum(cfg.NodeNum)
	if cfg.Region == nil {
		cfg.Region = &US
	}
	if cfg.HopLimit == 0 {
		cfg.HopLimit = defaultHopLimit
	}
	if cfg.HopLimit > flagHopLimit {
		cfg.HopLimit = flagHopLimit
	}
	if cfg.SyncWord == 0 {
		cfg.SyncWord = SyncWordSX126x
	}
	if cfg.TxPower == 0 || cfg.TxPower > cfg.Region.PowerLimit {
		cfg.TxPower = cfg.Region.PowerLimit
	}
	if cfg.User.ID == "" {
		cfg.User.ID = NodeID(cfg.NodeNum)
	}
	if cfg.User.Hardware == HardwareUnset {
		cfg.User.Hardware = HardwarePrivate
	}
	if cfg.Channel == nil {
		ch, err := NewChannel(cfg.Preset.String(), DefaultPSK)
		if err != nil {
			return nil, err
		}
		cfg.Channel = ch
	}
	if cfg.Channel.Name == "" {
		// An unnamed channel hashes the preset name, see Channels::getName in the firmware.
		ch := *cfg.Channel
		ch.Name = cfg.Preset.String()
		ch.hash = xorHash([]byte(ch.Name)) ^ xorHash(ch.key[:ch.n])
		cfg.Channel = &ch
	}
	n := &Node{
		radio:  radio,
		cfg:    cfg,
		ch:     cfg.Channel,
		nextID: binary.LittleEndian.Uint32(seed[4:]),
		rng:    binary.LittleEndian.Uint32(seed[8:]) | 1,
	}
	m := cfg.Preset.Modem(cfg.Region.Wide)
	n.slotTime = slotTime(m, cfg.Region.Wide)
	freq, err := cfg.Region.Frequency(cfg.Preset, n.ch.Name, cfg.Slot)
	if err != nil {
		return nil, err
	}
	n.freq = freq
	if cfg.PrivateKey != nil && !cfg.User.IsLicensed {
		if randErr != nil {
			// Without a seed the packet IDs and nonces repeat after a restart, and
			// CCM must never reuse a nonce with the same key.
			return nil, ErrRandom
		}
		b := cfg.PKIBlock
		if b == nil {
			b = &SoftBlock{}
		}
		n.pki = &pki{}
		if err := n.pki.init(cfg.PrivateKey, b); err != nil {
			return nil, err
		}
		n.shared = n.ch.block != nil && n.ch.block == b
		n.cfg.User.PublicKey = n.pki.pub[:]
	}
	return n, nil
}

// restoreKey loads the channel key again when PKI uses the same Block.
func (n *Node) restoreKey() error {
	if !n.shared {
		return nil
	}
	return n.ch.block.SetKey(n.ch.key[:n.ch.n])
}

// PublicKey returns the public key that goes in NodeInfo, or nil without a
// private key.
func (n *Node) PublicKey() []byte {
	if n.pki == nil {
		return nil
	}
	return n.pki.pub[:]
}

// AddPeer adds the public key of a node for direct messages. The node also
// learns keys from NodeInfo. A node keeps its first key.
func (n *Node) AddPeer(num uint32, pub []byte) error {
	if n.pki == nil {
		return ErrNoPublicKey
	}
	return n.pki.add(num, pub)
}

// slotTime is the time to detect a transmission, from computeSlotTimeMsec in
// RadioInterface.cpp of the firmware.
func slotTime(m Modem, wide bool) time.Duration {
	sym := time.Duration(uint64(time.Second) * (1 << m.SpreadingFactor) / uint64(m.BandwidthHz))
	cad := 5 * sym / 2
	if wide {
		cad = 4 * sym
	}
	return cad + 7600*time.Microsecond
}

// NodeNumFrom returns a node number from a unique ID such as machine.DeviceID,
// so the node keeps its number after a restart. It is the FNV-1a hash of id.
func NodeNumFrom(id []byte) uint32 {
	h := uint32(2166136261)
	for _, b := range id {
		h ^= uint32(b)
		h *= 16777619
	}
	return validNodeNum(h)
}

// validNodeNum moves n off the reserved numbers and the broadcast address.
func validNodeNum(n uint32) uint32 {
	if n < numReserved || n == Broadcast {
		n ^= 0x80000000 | numReserved
	}
	return n
}

// NodeNum returns the node number.
func (n *Node) NodeNum() uint32 {
	return n.cfg.NodeNum
}

// Frequency returns the radio frequency in Hz.
func (n *Node) Frequency() uint32 {
	return n.freq
}

// Configure sets up the radio for the region, preset and channel.
func (n *Node) Configure() {
	m := n.cfg.Preset.Modem(n.cfg.Region.Wide)
	r := n.radio
	// LoraConfig is the only way to set Ldr, and it changes the sync word, so the setters follow.
	r.LoraConfig(lora.Config{Ldr: m.lowDataRate()})
	r.SetFrequency(n.freq)
	r.SetBandwidth(m.Bandwidth)
	r.SetSpreadingFactor(m.SpreadingFactor)
	r.SetCodingRate(m.CodingRate)
	r.SetPreambleLength(m.Preamble)
	r.SetSyncWord(n.cfg.SyncWord)
	r.SetHeaderType(lora.HeaderExplicit)
	r.SetCrc(true)
	r.SetIqMode(lora.IQStandard)
	r.SetTxPower(n.cfg.TxPower)
}

// Handle calls h for each packet on a port.
func (n *Node) Handle(port PortNum, h Handler) error {
	if n.nhandlers == maxHandlers {
		return ErrHandlers
	}
	n.ports[n.nhandlers] = port
	n.handlers[n.nhandlers] = h
	n.nhandlers++
	return nil
}

// SendText sends a text message. To is a node number or Broadcast.
func (n *Node) SendText(to uint32, text string) (uint32, error) {
	if len(text) > MaxDataLen {
		return 0, ErrTooBig
	}
	k := copy(n.inner[:], text)
	return n.Send(to, &Data{Port: PortText, Payload: n.inner[:k]}, to != Broadcast)
}

// SendNodeInfo sends the user of this node. Set wantResponse to ask other nodes
// to send theirs.
func (n *Node) SendNodeInfo(to uint32, wantResponse bool) (uint32, error) {
	b := n.cfg.User.Append(n.inner[:0])
	return n.Send(to, &Data{Port: PortNodeInfo, Payload: b, WantResponse: wantResponse}, false)
}

// SendPosition sends a position to everyone.
func (n *Node) SendPosition(p *Position) (uint32, error) {
	b := p.Append(n.inner[:0])
	return n.Send(Broadcast, &Data{Port: PortPosition, Payload: b}, false)
}

// Send sends a payload and returns the packet ID. The payload may use the same
// memory as an earlier Send.
func (n *Node) Send(to uint32, d *Data, wantAck bool) (uint32, error) {
	k, id, err := n.build(n.tx[:], to, d, wantAck)
	if err != nil {
		return 0, err
	}
	return id, n.radio.Tx(n.tx[:k], txTimeoutMs)
}

// build puts a packet from this node in b and returns its length and ID.
func (n *Node) build(b []byte, to uint32, d *Data, wantAck bool) (int, uint32, error) {
	if len(d.Payload) > MaxDataLen {
		return 0, 0, ErrTooBig
	}
	if d.WantResponse {
		d.Bitfield |= BitWantResponse
	}
	p := d.Append(n.data[:0])
	var e *peer
	if n.pki != nil && usesPKI(to, d.Port) {
		// Router::send in the firmware refuses a direct message without a key.
		if e = n.pki.find(to); e == nil {
			return 0, 0, ErrNoPublicKey
		}
		if len(p)+pkiOverhead > MaxPayloadLen {
			return 0, 0, ErrTooBig
		}
	}
	if len(p) > MaxPayloadLen {
		return 0, 0, ErrTooBig
	}
	h := Header{
		To:        to,
		From:      n.cfg.NodeNum,
		ID:        n.newID(),
		HopLimit:  n.cfg.HopLimit,
		HopStart:  n.cfg.HopLimit,
		WantAck:   wantAck,
		Channel:   n.ch.Hash(),
		RelayNode: byte(n.cfg.NodeNum),
	}
	k := HeaderLen + copy(b[HeaderLen:], p)
	if e != nil {
		h.Channel = 0
		sealed, err := n.pki.seal(e, h.From, h.ID, n.random(), b[HeaderLen:k])
		if err == nil {
			err = n.restoreKey()
		}
		if err != nil {
			return 0, 0, err
		}
		k = HeaderLen + len(sealed)
	} else {
		n.ch.Crypt(h.From, h.ID, b[HeaderLen:k])
	}
	h.Put(b)
	n.markSeen(packetKey{h.From, h.ID})
	return k, h.ID, nil
}

// sendLater queues a packet after the random delay of getTxDelayMsec in
// RadioInterface.cpp, so nodes answering the same request do not collide.
func (n *Node) sendLater(to uint32, d *Data) {
	p := n.free()
	if p == nil {
		return
	}
	k, id, err := n.build(p.b[:], to, d, false)
	if err != nil {
		return
	}
	p.key = packetKey{n.cfg.NodeNum, id}
	p.n = k
	slots := n.random() % (1 << cwMid)
	p.at = time.Now().Add(time.Duration(slots) * n.slotTime)
}

// Process receives and handles packets and sends rebroadcasts until timeout.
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

func (n *Node) receive(b []byte) {
	h, err := ParseHeader(b)
	if err != nil || h.From == n.cfg.NodeNum {
		return
	}
	toUs := h.To == n.cfg.NodeNum
	key := packetKey{h.From, h.ID}
	dup := n.wasSeen(key)
	if dup {
		// Someone else relayed it first, as perhapsCancelDupe in FloodingRouter.cpp.
		n.cancel(key)
		if !toUs || !h.WantAck {
			return
		}
	} else if !toUs {
		n.markSeen(key)
	}

	var d Data
	ok := false
	payload := n.rx[:copy(n.rx[:], b[HeaderLen:])]
	if h.Channel == 0 && toUs && n.pki != nil {
		// Router.cpp perhapsDecode tries PKI first for a direct message.
		if e := n.pki.find(h.From); e != nil {
			if p, good := n.pki.open(e, h.From, h.ID, payload); good {
				ok = d.Decode(p) == nil && d.Port != 0
				h.PKI = ok
			}
			if n.restoreKey() != nil {
				return
			}
		}
		if !ok {
			payload = n.rx[:copy(n.rx[:], b[HeaderLen:])]
		}
	}
	if !ok && h.Channel == n.ch.Hash() {
		n.ch.Crypt(h.From, h.ID, payload)
		ok = d.Decode(payload) == nil && d.Port != 0
		if ok && toUs && n.pki != nil && d.Port == PortText {
			// Router.cpp perhapsDecode in the firmware rejects a legacy direct message.
			ok = false
		}
	}
	if dup {
		// Our ack may have been lost, as shouldFilterReceived in ReliableRouter.cpp.
		if ok {
			n.ack(&h, RoutingNone)
		}
		return
	}
	if toUs && ok {
		// A message we cannot decode yet is handled when a retry comes after its key.
		n.markSeen(key)
	}

	if ok && !toUs && h.To != Broadcast {
		// Stop relaying a direct message that was answered, as sniffReceived in FloodingRouter.cpp.
		if d.RequestID != 0 {
			n.cancel(packetKey{h.To, d.RequestID})
		}
		if d.ReplyID != 0 {
			n.cancel(packetKey{h.To, d.ReplyID})
		}
	}
	if !toUs && h.HopLimit > 0 && !n.cfg.NoRebroadcast {
		n.rebroadcast(h, b)
	}
	if !ok && toUs && h.WantAck {
		// ReliableRouter::sniffReceived in the firmware answers a direct message
		// it cannot decode, so the sender stops and can send its key.
		reason := uint32(RoutingNoChannel)
		if h.Channel == 0 && n.pki != nil && n.pki.find(h.From) == nil {
			reason = RoutingPKIUnknown
		}
		n.ack(&h, reason)
	}
	if !ok || !(toUs || h.To == Broadcast) {
		return
	}
	if d.Port == PortNodeInfo && n.pki != nil {
		if pub := userPublicKey(d.Payload); len(pub) == KeySize && n.pki.add(h.From, pub) == ErrPublicKey {
			// NodeDB::updateUser in the firmware drops NodeInfo with a new key.
			return
		}
	}
	if toUs && h.WantAck {
		n.ack(&h, RoutingNone)
	}
	if toUs && d.Port == PortRouting && n.pki != nil {
		var r Routing
		if r.Decode(d.Payload) == nil && r.Error == RoutingPKIUnknown {
			// The receiver has no key for us, so send it our NodeInfo.
			n.SendNodeInfo(h.From, false)
		}
	}
	if d.Port == PortNodeInfo && d.WantResponse && time.Since(n.lastInfo) > nodeInfoWait {
		n.lastInfo = time.Now()
		n.sendLater(h.From, &Data{Port: PortNodeInfo, Payload: n.cfg.User.Append(n.inner[:0])})
	}
	for i := range n.nhandlers {
		if n.ports[i] == d.Port {
			n.handlers[i](&h, &d)
		}
	}
}

func (n *Node) ack(h *Header, reason uint32) {
	r := Routing{Error: reason}
	b := r.Append(n.inner[:0])
	n.Send(h.From, &Data{Port: PortRouting, Payload: b, RequestID: h.ID}, false)
}

// rebroadcast queues the packet with one hop less after the delay of a client
// from getTxDelayMsecWeighted in RadioInterface.cpp.
func (n *Node) rebroadcast(h Header, b []byte) {
	if p := n.free(); p != nil {
		h.HopLimit--
		h.RelayNode = byte(n.cfg.NodeNum)
		// A flooded packet has no next hop, as NextHopRouter::send in the firmware.
		h.NextHop = 0
		p.key = packetKey{h.From, h.ID}
		p.n = copy(p.b[:], b)
		h.Put(p.b[:])
		slots := 2*cwMax + n.random()%(1<<cwMid)
		p.at = time.Now().Add(time.Duration(slots) * n.slotTime)
	}
}

// free returns an empty queue entry or nil.
func (n *Node) free() *pending {
	for i := range n.pending {
		if n.pending[i].n == 0 {
			return &n.pending[i]
		}
	}
	return nil
}

// due returns a queued packet to send now and removes it from the queue.
func (n *Node) due(now time.Time) []byte {
	for i := range n.pending {
		p := &n.pending[i]
		if p.n != 0 && !now.Before(p.at) {
			b := p.b[:p.n]
			p.n = 0
			return b
		}
	}
	return nil
}

func (n *Node) nextDue() (time.Time, bool) {
	var at time.Time
	ok := false
	for i := range n.pending {
		p := &n.pending[i]
		if p.n != 0 && (!ok || p.at.Before(at)) {
			at, ok = p.at, true
		}
	}
	return at, ok
}

func (n *Node) cancel(key packetKey) {
	for i := range n.pending {
		if n.pending[i].n != 0 && n.pending[i].key == key {
			n.pending[i].n = 0
		}
	}
}

func (n *Node) wasSeen(key packetKey) bool {
	for _, k := range n.seen {
		if k == key {
			return true
		}
	}
	return false
}

func (n *Node) markSeen(key packetKey) {
	n.seen[n.seenNext] = key
	n.seenNext = (n.seenNext + 1) % seenLen
}

func (n *Node) newID() uint32 {
	n.nextID++
	if n.nextID == 0 {
		n.nextID++
	}
	return n.nextID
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
