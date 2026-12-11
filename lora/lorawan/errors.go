package lorawan

import "errors"

var (
	ErrNoRadioAttached      = errors.New("no LoRa radio attached")
	ErrNoPlan               = errors.New("no region plan")
	ErrNoJoinAcceptReceived = errors.New("no JoinAccept packet received")
	ErrNotActivated         = errors.New("device has not joined")
	ErrInvalidPacketLength  = errors.New("invalid packet length")
	ErrInvalidFrame         = errors.New("invalid frame")
	ErrInvalidMic           = errors.New("invalid Mic")
	ErrFrmPayloadTooLarge   = errors.New("FRM payload too large")
	ErrFCntOverflow         = errors.New("frame counter overflow")
	ErrDevNonceOverflow     = errors.New("no DevNonce left")
	ErrInvalidDataRate      = errors.New("invalid data rate")
	ErrInvalidPort          = errors.New("invalid FPort")
	ErrNoChannel            = errors.New("no channel for the data rate")
	ErrNoAck                = errors.New("no ACK for confirmed uplink")
	ErrDutyCycle            = errors.New("duty cycle limit, wait before sending")
)
