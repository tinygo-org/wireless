package meshtastic

import "encoding/binary"

// Position is the position payload, the main fields of message Position in
// mesh.proto. Latitude and longitude are degrees times 1e7.
type Position struct {
	Latitude      int32
	Longitude     int32
	Altitude      int32 // meters above sea level
	Time          uint32
	PrecisionBits uint32 // 0 or 32 for full precision
}

// Append appends the encoded message to b. Latitude and longitude are always
// sent since they are optional fields.
func (p *Position) Append(b []byte) []byte {
	b = binary.LittleEndian.AppendUint32(appendTag(b, 1, wireFixed32), uint32(p.Latitude))
	b = binary.LittleEndian.AppendUint32(appendTag(b, 2, wireFixed32), uint32(p.Longitude))
	if p.Altitude != 0 {
		b = appendVarint(appendTag(b, 3, wireVarint), uint64(int64(p.Altitude)))
	}
	b = appendFixed32(b, 4, p.Time)
	return appendUint(b, 23, uint64(p.PrecisionBits))
}

// Decode reads the message from b.
func (p *Position) Decode(b []byte) error {
	*p = Position{}
	r := pbReader{b: b}
	for r.next() {
		switch r.field {
		case 1:
			p.Latitude = int32(uint32(r.val))
		case 2:
			p.Longitude = int32(uint32(r.val))
		case 3:
			p.Altitude = int32(int64(r.val))
		case 4:
			p.Time = uint32(r.val)
		case 23:
			p.PrecisionBits = uint32(r.val)
		}
	}
	return r.err
}
