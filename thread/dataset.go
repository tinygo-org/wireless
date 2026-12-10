package thread

import (
	"encoding/binary"
	"encoding/hex"
	"errors"
)

var ErrDataset = errors.New("thread: invalid or incomplete dataset")

// MeshCoP TLV types of the operational dataset, Thread specification section 8.10.
const (
	dsChannel         = 0
	dsPANID           = 1
	dsExtPANID        = 2
	dsNetworkName     = 3
	dsNetworkKey      = 5
	dsMeshLocalPrefix = 7
	dsActiveTimestamp = 14
)

// Dataset is the part of an active operational dataset that a device needs to
// attach. Get one from a border router with "ot-ctl dataset active -x".
type Dataset struct {
	Channel         uint8
	PANID           uint16
	ExtPANID        uint64
	NetworkName     string
	NetworkKey      [16]byte
	MeshLocalPrefix [8]byte
	// ActiveTimestamp is zero when the dataset has none.
	ActiveTimestamp uint64
}

// ParseDataset reads the TLVs of an operational dataset.
func ParseDataset(tlvs []byte) (Dataset, error) {
	var d Dataset
	var have uint8
	for len(tlvs) >= 2 {
		t, l := tlvs[0], int(tlvs[1])
		if len(tlvs) < 2+l {
			return d, ErrDataset
		}
		v := tlvs[2 : 2+l]
		tlvs = tlvs[2+l:]
		switch {
		case t == dsChannel && l == 3 && v[0] == 0:
			ch := binary.BigEndian.Uint16(v[1:])
			if ch < 11 || ch > 26 {
				return d, ErrDataset
			}
			d.Channel = uint8(ch)
			have |= 1
		case t == dsPANID && l == 2:
			d.PANID = binary.BigEndian.Uint16(v)
			have |= 2
		case t == dsExtPANID && l == 8:
			d.ExtPANID = binary.BigEndian.Uint64(v)
		case t == dsNetworkName && l <= 16:
			d.NetworkName = string(v)
		case t == dsNetworkKey && l == 16:
			d.NetworkKey = [16]byte(v)
			have |= 4
		case t == dsMeshLocalPrefix && l == 8:
			d.MeshLocalPrefix = [8]byte(v)
			have |= 8
		case t == dsActiveTimestamp && l == 8:
			d.ActiveTimestamp = binary.BigEndian.Uint64(v)
		}
	}
	if len(tlvs) != 0 || have != 15 {
		return d, ErrDataset
	}
	return d, nil
}

// ParseDatasetHex reads a dataset in hex, as "ot-ctl dataset active -x" prints it.
func ParseDatasetHex(s string) (Dataset, error) {
	b, err := hex.DecodeString(s)
	if err != nil {
		return Dataset{}, ErrDataset
	}
	return ParseDataset(b)
}
