package ieee802154

// Superframe is the superframe specification field, section 7.3.1.3.
type Superframe struct {
	BeaconOrder       uint8
	SuperframeOrder   uint8
	FinalCAPSlot      uint8
	BatteryLifeExt    bool
	PANCoordinator    bool
	AssociationPermit bool
}

func decodeSuperframe(v uint16) Superframe {
	return Superframe{
		BeaconOrder:       uint8(v & 0xf),
		SuperframeOrder:   uint8(v>>4) & 0xf,
		FinalCAPSlot:      uint8(v>>8) & 0xf,
		BatteryLifeExt:    v&(1<<12) != 0,
		PANCoordinator:    v&(1<<14) != 0,
		AssociationPermit: v&(1<<15) != 0,
	}
}

func (s Superframe) encode() uint16 {
	return uint16(s.BeaconOrder&0xf) | uint16(s.SuperframeOrder&0xf)<<4 |
		uint16(s.FinalCAPSlot&0xf)<<8 | flag(s.BatteryLifeExt, 1<<12) |
		flag(s.PANCoordinator, 1<<14) | flag(s.AssociationPermit, 1<<15)
}

// DecodeBeacon reads the MAC payload of a beacon frame, section 7.3.1. It
// returns the superframe specification and the beacon payload.
func DecodeBeacon(p []byte) (Superframe, []byte, error) {
	if len(p) < 4 {
		return Superframe{}, nil, ErrInvalidFrame
	}
	sf := decodeSuperframe(getU16(p))
	i := 2
	gts := int(p[i] & 7)
	i++
	if gts > 0 {
		// GTS directions byte and 3 bytes per descriptor.
		i += 1 + 3*gts
	}
	if len(p) <= i {
		return Superframe{}, nil, ErrInvalidFrame
	}
	pend := p[i]
	i += 1 + 2*int(pend&7) + 8*int((pend>>4)&7)
	if len(p) < i {
		return Superframe{}, nil, ErrInvalidFrame
	}
	return sf, p[i:], nil
}

// EncodeBeacon writes a beacon MAC payload with no GTS and no pending
// addresses, and returns its length.
func EncodeBeacon(b []byte, sf Superframe, payload []byte) (int, error) {
	n := 4 + len(payload)
	if len(b) < n {
		return 0, ErrShortBuffer
	}
	putU16(b, sf.encode())
	b[2], b[3] = 0, 0
	copy(b[4:], payload)
	return n, nil
}
