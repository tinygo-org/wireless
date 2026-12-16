package meshcore

import (
	"bytes"
	"io"

	"github.com/soypat/lcrypto/ed25519"
	"github.com/soypat/lcrypto/sha512"
	"github.com/soypat/lcrypto/x25519"
)

const (
	PublicKeySize = 32
	// PrivateKeySize is the size of a private key: the clamped Ed25519 scalar
	// then the signing prefix, the form the MeshCore app exports.
	PrivateKeySize = 64
	SeedSize       = 32
	SignatureSize  = 64
)

// NewPrivateKey returns the private key of a 32 byte random seed, as
// ed25519_create_keypair in lib/ed25519 of the firmware.
func NewPrivateKey(seed *[SeedSize]byte) [PrivateKeySize]byte {
	var d sha512.Digest
	var key [PrivateKeySize]byte
	d.Init()
	d.Write(seed[:])
	d.Sum(key[:0])
	key[0] &= 248
	key[31] &= 63
	key[31] |= 64
	return key
}

// GenerateKey returns a new private key from rand, or from crypto/rand when rand
// is nil. It draws again for the 1 in 128 keys that
// LocalIdentity::validatePrivateKey in the firmware refuses.
func GenerateKey(rand io.Reader) ([PrivateKeySize]byte, error) {
	var seed [SeedSize]byte
	var s ed25519.Signer
	defer s.Zeroize()
	defer clear(seed[:])
	for {
		var err error
		if rand == nil {
			_, err = randRead(seed[:])
		} else {
			_, err = io.ReadFull(rand, seed[:])
		}
		if err != nil {
			return [PrivateKeySize]byte{}, ErrRandom
		}
		key := NewPrivateKey(&seed)
		if err := s.SetExpanded(key[:]); err != nil {
			return [PrivateKeySize]byte{}, err
		}
		if pub, _ := s.PublicKey(); validKey(pub) {
			return key, nil
		}
	}
}

// identity is the key pair of the node. It signs adverts and makes the
// secrets shared with peers.
type identity struct {
	signer   ed25519.Signer
	verifier ed25519.Verifier
	x        x25519.Exchanger
	pub      [PublicKeySize]byte
}

func (id *identity) init(priv *[PrivateKeySize]byte) error {
	if err := id.signer.SetExpanded(priv[:]); err != nil {
		return err
	}
	pub, err := id.signer.PublicKey()
	if err != nil {
		return err
	}
	copy(id.pub[:], pub)
	// X25519 clamps the scalar again, as ed25519_key_exchange does.
	var share [x25519.ShareSize]byte
	_, err = id.x.ClientGenerateRekey(share[:], bytes.NewReader(priv[:32]))
	return err
}

// shared writes the secret shared with the node of the Ed25519 key pub.
func (id *identity) shared(dst *[secretLen]byte, pub []byte) error {
	var u [x25519.ShareSize]byte
	if _, err := x25519.PublicFromEd25519(u[:], pub); err != nil {
		return err
	}
	_, err := id.x.ClientShared(dst[:], u[:])
	return err
}

func (id *identity) sign(sig *[SignatureSize]byte, msg []byte) error {
	return id.signer.Sign(sig[:], msg)
}

func (id *identity) verify(pub, msg, sig []byte) bool {
	return id.verifier.Verify(pub, msg, sig) == nil
}

// validKey reports whether a public key is usable. The firmware refuses keys
// whose hash would be 0x00 or 0xFF, see LocalIdentity::validatePrivateKey.
func validKey(pub []byte) bool {
	return pub[0] != 0x00 && pub[0] != 0xFF
}
