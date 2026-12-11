package meshtastic

// HardwareModel values from mesh.proto.
const (
	HardwareUnset   = 0
	HardwarePrivate = 255
)

// Role values from Config.DeviceConfig.Role in config.proto.
const (
	RoleClient     = 0
	RoleClientMute = 1
)

// User is the NodeInfo payload, message User in mesh.proto.
type User struct {
	ID         string // node number as !aabbccdd
	LongName   string
	ShortName  string // up to 4 characters
	Hardware   uint32
	IsLicensed bool
	Role       uint32
	PublicKey  []byte
}

// Append appends the encoded message to b.
func (u *User) Append(b []byte) []byte {
	b = appendString(b, 1, u.ID)
	b = appendString(b, 2, u.LongName)
	b = appendString(b, 3, u.ShortName)
	b = appendUint(b, 5, uint64(u.Hardware))
	b = appendBool(b, 6, u.IsLicensed)
	b = appendUint(b, 7, uint64(u.Role))
	return appendBytes(b, 8, u.PublicKey)
}

// Decode reads the message from b. It allocates the strings.
func (u *User) Decode(b []byte) error {
	*u = User{}
	r := pbReader{b: b}
	for r.next() {
		switch r.field {
		case 1:
			u.ID = string(r.bytes)
		case 2:
			u.LongName = string(r.bytes)
		case 3:
			u.ShortName = string(r.bytes)
		case 5:
			u.Hardware = uint32(r.val)
		case 6:
			u.IsLicensed = r.val != 0
		case 7:
			u.Role = uint32(r.val)
		case 8:
			u.PublicKey = r.bytes
		}
	}
	return r.err
}

// userPublicKey returns the last public key field of an encoded User, as
// User.Decode keeps, without decoding the strings.
func userPublicKey(b []byte) []byte {
	var pub []byte
	r := pbReader{b: b}
	for r.next() {
		if r.field == 8 {
			pub = r.bytes
		}
	}
	return pub
}

// NodeID returns the node number in the !aabbccdd form.
func NodeID(num uint32) string {
	const hex = "0123456789abcdef"
	var b [9]byte
	b[0] = '!'
	for i := 8; i > 0; i-- {
		b[i] = hex[num&0xf]
		num >>= 4
	}
	return string(b[:])
}
