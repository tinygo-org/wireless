package meshtastic

// PortNum says what a payload holds. Values from portnums.proto.
type PortNum uint32

const (
	PortText       PortNum = 1
	PortPosition   PortNum = 3
	PortNodeInfo   PortNum = 4
	PortRouting    PortNum = 5
	PortTelemetry  PortNum = 67
	PortTraceroute PortNum = 70
)

// Bitfield bits from MeshTypes.h of the firmware.
const (
	BitOKToMQTT     = 1 << 0
	BitWantResponse = 1 << 1
)

// MaxDataLen is the largest Data payload, DATA_PAYLOAD_LEN in mesh.proto.
const MaxDataLen = 233

// Data is the decrypted payload of a packet, message Data in mesh.proto.
type Data struct {
	Port         PortNum
	Payload      []byte
	WantResponse bool
	Dest         uint32
	Source       uint32
	RequestID    uint32
	ReplyID      uint32
	Emoji        uint32
	Bitfield     uint32
}

// Append appends the encoded message to b.
func (d *Data) Append(b []byte) []byte {
	b = appendUint(b, 1, uint64(d.Port))
	b = appendBytes(b, 2, d.Payload)
	b = appendBool(b, 3, d.WantResponse)
	b = appendFixed32(b, 4, d.Dest)
	b = appendFixed32(b, 5, d.Source)
	b = appendFixed32(b, 6, d.RequestID)
	b = appendFixed32(b, 7, d.ReplyID)
	b = appendFixed32(b, 8, d.Emoji)
	return appendUint(b, 9, uint64(d.Bitfield))
}

// Decode reads the message from b. Payload is part of b.
func (d *Data) Decode(b []byte) error {
	*d = Data{}
	r := pbReader{b: b}
	for r.next() {
		switch r.field {
		case 1:
			d.Port = PortNum(r.val)
		case 2:
			d.Payload = r.bytes
		case 3:
			d.WantResponse = r.val != 0
		case 4:
			d.Dest = uint32(r.val)
		case 5:
			d.Source = uint32(r.val)
		case 6:
			d.RequestID = uint32(r.val)
		case 7:
			d.ReplyID = uint32(r.val)
		case 8:
			d.Emoji = uint32(r.val)
		case 9:
			d.Bitfield = uint32(r.val)
		}
	}
	if d.Bitfield&BitWantResponse != 0 {
		d.WantResponse = true
	}
	return r.err
}
