package meshtastic

// RoutingError values from Routing.Error in mesh.proto.
const (
	RoutingNone       = 0
	RoutingNoRoute    = 1
	RoutingGotNak     = 2
	RoutingTimeout    = 3
	RoutingNoChannel  = 6
	RoutingTooLarge   = 7
	RoutingNoResponse = 8
	RoutingPKIFailed  = 34
	RoutingPKIUnknown = 35 // PKI_UNKNOWN_PUBKEY, the receiver has no key for the sender
)

// Routing is the error_reason form of message Routing in mesh.proto. An ack is
// Routing with RoutingNone and Data.RequestID set to the acked packet ID.
type Routing struct {
	Error uint32
}

// Append appends the encoded message to b. The error is always sent since it
// is part of a oneof.
func (r *Routing) Append(b []byte) []byte {
	return appendVarint(appendTag(b, 3, wireVarint), uint64(r.Error))
}

// Decode reads the message from b. Route requests and replies are skipped.
func (r *Routing) Decode(b []byte) error {
	*r = Routing{}
	p := pbReader{b: b}
	for p.next() {
		if p.field == 3 {
			r.Error = uint32(p.val)
		}
	}
	return p.err
}
