package meshcore

import (
	"encoding/binary"
	"errors"
	"unicode/utf8"
)

var ErrAdvert = errors.New("meshcore: bad advert")

// NodeType is the kind of node in an advert, ADV_TYPE_* in the firmware.
type NodeType uint8

const (
	NodeChat     NodeType = 1
	NodeRepeater NodeType = 2
	NodeRoom     NodeType = 3
	NodeSensor   NodeType = 4
)

// Advert flags, from src/helpers/AdvertDataHelpers.h.
const (
	advLocation = 0x10
	advFeature1 = 0x20
	advFeature2 = 0x40
	advName     = 0x80
	// maxAppData is MAX_ADVERT_DATA_SIZE. The firmware signs and reads no more.
	maxAppData = 32
	// advertHeaderLen is the public key, the timestamp and the signature.
	advertHeaderLen = PublicKeySize + 4 + SignatureSize
)

// Advert tells other nodes that a node exists, see docs/payloads.md.
type Advert struct {
	PublicKey   [PublicKeySize]byte
	Timestamp   uint32 // Unix time of the sender
	Type        NodeType
	HasLocation bool
	Lat, Lon    int32 // degrees times 1e6
	// Name aliases the received packet and is only valid in a handler.
	Name []byte
}

// appendAppData appends the app data of a with name, as
// AdvertDataBuilder::encodeTo. The name is cut to fit 32 bytes on a UTF-8 boundary.
func (a *Advert) appendAppData(b []byte, name string) []byte {
	start := len(b)
	flags := byte(a.Type) & 0x0F
	b = append(b, 0)
	if a.HasLocation {
		flags |= advLocation
		b = binary.LittleEndian.AppendUint32(b, uint32(a.Lat))
		b = binary.LittleEndian.AppendUint32(b, uint32(a.Lon))
	}
	if room := maxAppData - (len(b) - start); len(name) > room {
		name = name[:room]
		for len(name) > 0 && !utf8.ValidString(name) {
			name = name[:len(name)-1]
		}
	}
	if len(name) > 0 {
		flags |= advName
		b = append(b, name...)
	}
	b[start] = flags
	return b
}

// decodeAppData reads app data, as AdvertDataParser. Name aliases b.
func (a *Advert) decodeAppData(b []byte) error {
	if len(b) == 0 {
		return ErrAdvert
	}
	flags := b[0]
	a.Type = NodeType(flags & 0x0F)
	a.HasLocation = flags&advLocation != 0
	a.Lat, a.Lon = 0, 0
	a.Name = nil
	i := 1
	if a.HasLocation {
		if len(b) < i+8 {
			return ErrAdvert
		}
		a.Lat = int32(binary.LittleEndian.Uint32(b[i:]))
		a.Lon = int32(binary.LittleEndian.Uint32(b[i+4:]))
		i += 8
	}
	if flags&advFeature1 != 0 {
		i += 2
	}
	if flags&advFeature2 != 0 {
		i += 2
	}
	if len(b) < i {
		return ErrAdvert
	}
	if flags&advName != 0 {
		a.Name = b[i:]
	}
	return nil
}

// parseAdvert reads an advert payload and returns its signature and app data,
// cut to 32 bytes as in Mesh::onRecvPacket.
func parseAdvert(a *Advert, payload []byte) (sig, appData []byte, err error) {
	if len(payload) < advertHeaderLen {
		return nil, nil, ErrAdvert
	}
	copy(a.PublicKey[:], payload)
	a.Timestamp = binary.LittleEndian.Uint32(payload[PublicKeySize:])
	sig = payload[PublicKeySize+4 : advertHeaderLen]
	appData = payload[advertHeaderLen:]
	if len(appData) > maxAppData {
		appData = appData[:maxAppData]
	}
	return sig, appData, a.decodeAppData(appData)
}

// signedMessage appends what an advert signs: the public key, the timestamp
// and the app data.
func signedMessage(b []byte, pub *[PublicKeySize]byte, timestamp uint32, appData []byte) []byte {
	b = append(b, pub[:]...)
	b = binary.LittleEndian.AppendUint32(b, timestamp)
	return append(b, appData...)
}
