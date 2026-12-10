package ieee802154

import (
	"errors"
	"time"
)

// A Radio returns these errors so the MAC can tell the cases apart.
var (
	ErrNoAck       = errors.New("ieee802154: no ACK")
	ErrChannelBusy = errors.New("ieee802154: channel busy")
	ErrTimeout     = errors.New("ieee802154: timeout")
)

// RxInfo describes a received frame.
type RxInfo struct {
	// Length of the frame without the FCS.
	Length int
	RSSI   int8
	LQI    uint8
}

// Radio is an IEEE 802.15.4 radio in the 2.4 GHz band. It adds and checks the
// FCS, filters frames by address, and sends ACKs on its own.
type Radio interface {
	// Transmit sends a frame without its FCS and waits for the ACK it asks for.
	// It returns ErrNoAck, or ErrChannelBusy when cca finds the channel in use.
	Transmit(frame []byte, cca bool) error
	// AckFramePending reports the frame pending bit of the last ACK received.
	AckFramePending() bool
	// Receive waits for a frame and copies it without the FCS into buf. It
	// returns ErrTimeout after timeout, and a zero timeout waits forever.
	Receive(buf []byte, timeout time.Duration) (RxInfo, error)
	// SetChannel sets the channel, 11 to 26.
	SetChannel(ch uint8) error
	SetPANID(id uint16)
	SetShortAddr(addr uint16)
	SetExtAddr(addr uint64)
}

// AllChannels is the channel mask for channels 11 to 26.
const AllChannels uint32 = 0x07fff800
