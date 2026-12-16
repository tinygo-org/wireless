package meshcore

import (
	"bytes"
	"errors"
)

var ErrPublicKeyLen = errors.New("meshcore: public key must be 32 bytes")

const (
	maxContacts = 16
	maxNameLen  = 32
)

// Contact is a node this node knows from an advert or from AddContact. When the
// table is full a new contact takes the place of the oldest, so keep the public
// key and look the contact up again with Node.Contact before a later send.
type Contact struct {
	PublicKey  [PublicKeySize]byte
	Type       NodeType
	LastAdvert uint32 // timestamp of the newest advert, to drop replays
	Lat, Lon   int32  // degrees times 1e6, 0 without a location

	name    [maxNameLen]byte
	nameLen uint8
	secret  secret
	// pathLen and path are the route to the contact from its last PATH
	// packet. Without one, messages to it are flooded.
	pathLen uint8
	path    [MaxPathLen]byte
	hasPath bool
}

// Name returns the name of the contact.
func (c *Contact) Name() []byte { return c.name[:c.nameLen] }

// Hash returns the first byte of the public key, which packets use as the
// address of the contact.
func (c *Contact) Hash() byte { return c.PublicKey[0] }

// HasPath reports whether messages to the contact go direct.
func (c *Contact) HasPath() bool { return c.hasPath }

// ResetPath makes messages to the contact flood again, such as after a direct
// message is not acked.
func (c *Contact) ResetPath() { c.hasPath = false }

func (c *Contact) setName(name []byte) {
	c.nameLen = uint8(copy(c.name[:], name))
}

func (c *Contact) setPath(pathLen uint8, path []byte) {
	c.pathLen = pathLen
	copy(c.path[:], path)
	c.hasPath = true
}

// contacts is a fixed table. When it is full a new contact replaces the
// oldest one added.
type contacts struct {
	list [maxContacts]Contact
	n    int
	next int
}

func (t *contacts) find(pub []byte) *Contact {
	for i := range t.n {
		if bytes.Equal(t.list[i].PublicKey[:], pub) {
			return &t.list[i]
		}
	}
	return nil
}

// add returns a new contact for pub with its shared secret.
func (t *contacts) add(id *identity, pub []byte) (*Contact, error) {
	if len(pub) != PublicKeySize {
		return nil, ErrPublicKeyLen
	}
	var s [secretLen]byte
	if err := id.shared(&s, pub); err != nil {
		return nil, err
	}
	c := &t.list[t.next]
	*c = Contact{}
	err := c.secret.set(s[:])
	clear(s[:])
	if err != nil {
		return nil, err
	}
	copy(c.PublicKey[:], pub)
	t.next = (t.next + 1) % maxContacts
	if t.n < maxContacts {
		t.n++
	}
	return c, nil
}
