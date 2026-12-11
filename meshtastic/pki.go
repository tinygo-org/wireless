package meshtastic

import (
	"bytes"
	"encoding/binary"
	"errors"

	"github.com/soypat/lcrypto/sha256"
	"github.com/soypat/lcrypto/x25519"
)

var (
	ErrNoPublicKey  = errors.New("meshtastic: no public key for the destination")
	ErrPublicKey    = errors.New("meshtastic: public key differs from the known one")
	ErrPublicKeyLen = errors.New("meshtastic: public key must be 32 bytes")
)

const (
	// KeySize is the size of an X25519 private or public key.
	KeySize = 32
	// pkiOverhead is the CCM tag and the extra nonce after the ciphertext,
	// MESHTASTIC_PKC_OVERHEAD in RadioInterface.h.
	pkiOverhead = ccmTagLen + 4
	maxPeers    = 16
)

// peer is a node whose public key is known. Shared is the SHA-256 of the X25519
// secret, the AES-256 key of CryptoEngine::encryptCurve25519 in the firmware.
type peer struct {
	num    uint32
	pub    [KeySize]byte
	shared [KeySize]byte
}

// pki holds the key pair of the node and the keys of its peers.
type pki struct {
	x     x25519.Exchanger
	pub   [KeySize]byte
	block Block
	peers [maxPeers]peer
	n     int
	next  int
}

func (p *pki) init(priv *[KeySize]byte, b Block) error {
	p.block = b
	_, err := p.x.ClientGenerateRekey(p.pub[:], bytes.NewReader(priv[:]))
	return err
}

func (p *pki) find(num uint32) *peer {
	for i := range p.n {
		if p.peers[i].num == num {
			return &p.peers[i]
		}
	}
	return nil
}

// add keeps the first key seen for a node, as NodeDB::updateUser does in the
// firmware. When the table is full it replaces the oldest peer.
func (p *pki) add(num uint32, pub []byte) error {
	if len(pub) != KeySize {
		return ErrPublicKeyLen
	}
	if bytes.Equal(pub, p.pub[:]) {
		return ErrPublicKey
	}
	if old := p.find(num); old != nil {
		if !bytes.Equal(pub, old.pub[:]) {
			return ErrPublicKey
		}
		return nil
	}
	var secret [KeySize]byte
	if _, err := p.x.ClientShared(secret[:], pub); err != nil {
		return err
	}
	e := &p.peers[p.next]
	e.num = num
	copy(e.pub[:], pub)
	var d sha256.Digest
	d.Init()
	d.Write(secret[:])
	d.Sum(e.shared[:0])
	clear(secret[:])
	p.next = (p.next + 1) % maxPeers
	if p.n < maxPeers {
		p.n++
	}
	return nil
}

// pkiNonce is the nonce of CryptoEngine::initNonce in the firmware: the packet
// ID as a uint64 with extra over its top half, then the sender, little endian.
func pkiNonce(from, id, extra uint32) (n [ccmNonceLen]byte) {
	binary.LittleEndian.PutUint32(n[0:], id)
	binary.LittleEndian.PutUint32(n[4:], extra)
	binary.LittleEndian.PutUint32(n[8:], from)
	return n
}

// seal encrypts b in place and appends the tag and the extra nonce. B must have
// room for pkiOverhead more bytes.
func (p *pki) seal(e *peer, from, id, extra uint32, b []byte) ([]byte, error) {
	if err := p.block.SetKey(e.shared[:]); err != nil {
		return nil, err
	}
	nonce := pkiNonce(from, id, extra)
	tag := ccmSeal(p.block, &nonce, b)
	b = append(b, tag[:]...)
	return binary.LittleEndian.AppendUint32(b, extra), nil
}

// open decrypts b in place and returns the plaintext, or false when the tag is
// wrong or the key does not load.
func (p *pki) open(e *peer, from, id uint32, b []byte) ([]byte, bool) {
	if len(b) <= pkiOverhead {
		return nil, false
	}
	n := len(b) - pkiOverhead
	var tag [ccmTagLen]byte
	copy(tag[:], b[n:])
	extra := binary.LittleEndian.Uint32(b[n+ccmTagLen:])
	if p.block.SetKey(e.shared[:]) != nil {
		return nil, false
	}
	nonce := pkiNonce(from, id, extra)
	if !ccmOpen(p.block, &nonce, b[:n], &tag) {
		return nil, false
	}
	return b[:n], true
}

// usesPKI reports whether a payload to a single node goes with PKI. Some ports
// never do, from Router::send in the firmware.
func usesPKI(to uint32, port PortNum) bool {
	switch port {
	case PortNodeInfo, PortRouting, PortPosition, PortTraceroute:
		return false
	}
	return to != Broadcast
}
