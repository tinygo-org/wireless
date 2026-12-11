package lorawan

import (
	"time"

	"tinygo.org/x/drivers/lora"
	"tinygo.org/x/wireless/lora/lorawan/region"
)

// Class A timing, TS001-1.0.4 section 3.3, with the region defaults of Semtech
// LoRa Basics Modem.
const (
	joinAcceptDelay1 = 5 * time.Second
	receiveDelay1    = 1 * time.Second
	rx2Delay         = 1 * time.Second
	rxMargin         = 50 * time.Millisecond
	txTimeoutMs      = 5000
	preambleLength   = 8
	dutyCycleSlack   = time.Millisecond
)

// Session is the state of a joined or activated device. Save it to resume
// after a reset without a new join.
type Session struct {
	DevAddr     uint32
	NetID       uint32
	NwkSKey     [16]byte
	AppSKey     [16]byte
	FCntUp      uint32
	FCntDown    uint32 // the next downlink frame counter to accept
	DataRate    uint8
	TxPower     uint8 // TXPower index of the region
	NbTrans     uint8
	RX1Delay    uint8 // seconds, 0 is 1
	RX1DROffset uint8
	RX2Freq     uint32
	RX2DataRate uint8
	// MaxDutyCycle limits the time on air of all channels to 1/2^n.
	MaxDutyCycle uint8
	// ADRAckCnt counts uplinks since the last downlink.
	ADRAckCnt uint32
}

// Device is a LoRaWAN 1.0.4 Class A end device. It does not allocate after
// a join or activation, except in the Block when a key changes.
type Device struct {
	Radio lora.Radio
	Plan  region.Plan

	DevEUI  [8]byte
	JoinEUI [8]byte
	AppKey  [16]byte
	// DevNonce is the next join DevNonce. Save it, since the network
	// rejects a DevNonce it has seen, TS001-1.0.4 section 6.2.4.
	DevNonce uint16

	// ADR lets the network set the data rate and TX power, and backs off
	// when the network does not answer.
	ADR bool

	// MaxTxPower limits the TX power in dBm. 0 is no limit.
	MaxTxPower int8
	// RXTimeout is how long RX2 listens. It covers a whole downlink, since
	// some radios drop a packet that is still arriving at the timeout.
	RXTimeout time.Duration
	// Battery returns the battery level for DevStatusAns: 0 on external
	// power, 1 to 254 from empty to full, 255 when not known.
	Battery func() uint8

	Session   Session
	activated bool

	appKey, nwkSKey, appSKey cipherKey
	joinAttempt              int
	ackPending               bool
	mac                      macQueue
	bandFree                 [region.MaxBands]time.Time
	aggFree                  time.Time
	chMask                   region.ChannelMask
	txEnd                    time.Time

	linkCheck   LinkCheck
	linkCheckOK bool
	gpsTime     time.Duration
	gpsTimeAt   time.Time
	gpsTimeOK   bool

	tx [MaxPHYPayload]byte
	rx [MaxPHYPayload]byte

	now   func() time.Time
	sleep func(time.Duration)
}

// SetBlocks sets the AES blocks for the AppKey, NwkSKey and AppSKey, such as a
// hardware AES. Without it the device uses SoftBlock. After activation it sets
// the session keys in the new blocks.
func (d *Device) SetBlocks(appKey, nwkSKey, appSKey Block) error {
	d.appKey.b = appKey
	d.nwkSKey.b = nwkSKey
	d.appSKey.b = appSKey
	if !d.activated {
		return nil
	}
	return d.setKeys(&d.Session)
}

// Activated reports if the device has joined or has a session.
func (d *Device) Activated() bool { return d.activated }

func (d *Device) check() error {
	if d.Radio == nil {
		return ErrNoRadioAttached
	}
	if d.Plan == nil {
		return ErrNoPlan
	}
	if d.now == nil {
		d.now = time.Now
		d.sleep = time.Sleep
	}
	return nil
}

// Join sends one join request with OTAA and waits for the join accept. Call it
// again to retry on the next channel.
func (d *Device) Join() error {
	if err := d.check(); err != nil {
		return err
	}
	if d.DevNonce == 0xffff {
		return ErrDevNonceOverflow
	}
	if d.joinAttempt == 0 {
		d.Plan.Reset()
	}
	if err := d.appKey.set(&d.AppKey); err != nil {
		return err
	}
	devNonce := d.DevNonce
	n, err := encodeJoinRequest(d.tx[:], &d.JoinEUI, &d.DevEUI, devNonce, &d.appKey)
	if err != nil {
		return err
	}
	freq, dr := d.Plan.JoinChannel(d.joinAttempt)
	d.joinAttempt++
	d.DevNonce++
	end, err := d.transmit(freq, dr, 0, d.tx[:n], false)
	if err != nil {
		return err
	}

	var ja joinAccept
	f1, dr1 := d.Plan.RX1(freq, dr, 0)
	f2, dr2 := d.Plan.RX2()
	rx1 := end.Add(joinAcceptDelay1)
	if b, err := d.rxWindow(rx1, rx1.Add(rx2Delay), f1, dr1); err != nil {
		return err
	} else if b != nil && decodeJoinAccept(b, &d.appKey, &ja) == nil {
		return d.joined(&ja, devNonce)
	}
	if b, err := d.rxWindow(rx1.Add(rx2Delay), time.Time{}, f2, dr2); err != nil {
		return err
	} else if b != nil {
		if err := decodeJoinAccept(b, &d.appKey, &ja); err != nil {
			return err
		}
		return d.joined(&ja, devNonce)
	}
	return ErrNoJoinAcceptReceived
}

// ActivateABP activates the device with a DevAddr and keys from the network,
// without a join. The frame counters start at 0.
func (d *Device) ActivateABP(devAddr uint32, nwkSKey, appSKey [16]byte) error {
	if err := d.check(); err != nil {
		return err
	}
	d.Plan.Reset()
	s := Session{DevAddr: devAddr, NwkSKey: nwkSKey, AppSKey: appSKey, DataRate: d.Plan.DefaultDataRate()}
	s.RX2Freq, s.RX2DataRate = d.Plan.RX2()
	return d.setSession(&s)
}

// Resume activates the device with a saved Session.
func (d *Device) Resume(s Session) error {
	if err := d.check(); err != nil {
		return err
	}
	return d.setSession(&s)
}

func (d *Device) joined(ja *joinAccept, devNonce uint16) error {
	s := Session{
		DevAddr:     ja.devAddr,
		NetID:       ja.netID,
		NwkSKey:     d.appKey.deriveKey(1, ja.joinNonceNetID[:], devNonce),
		AppSKey:     d.appKey.deriveKey(2, ja.joinNonceNetID[:], devNonce),
		DataRate:    d.Plan.DefaultDataRate(),
		RX1Delay:    ja.rxDelay & 0x0f,
		RX1DROffset: ja.dlSettings >> 4 & 0x07,
		RX2DataRate: ja.dlSettings & 0x0f,
	}
	s.RX2Freq, _ = d.Plan.RX2()
	if err := d.setSession(&s); err != nil {
		return err
	}
	if ja.hasCFList {
		d.Plan.ApplyCFList(&ja.cfList)
	}
	d.joinAttempt = 0
	return nil
}

func (d *Device) setSession(s *Session) error {
	if err := d.setKeys(s); err != nil {
		return err
	}
	d.Plan.Reset()
	d.Session = *s
	d.activated = true
	d.ackPending = false
	d.mac = macQueue{}
	d.linkCheckOK = false
	d.gpsTimeOK = false
	return nil
}

func (d *Device) setKeys(s *Session) error {
	if err := d.nwkSKey.set(&s.NwkSKey); err != nil {
		return err
	}
	return d.appSKey.set(&s.AppSKey)
}

func (d *Device) setModulation(freq uint32, dr uint8) (region.DataRate, error) {
	m, ok := d.Plan.DataRate(dr)
	if !ok {
		return m, ErrInvalidDataRate
	}
	d.Radio.SetFrequency(freq)
	d.Radio.SetBandwidth(m.Bandwidth)
	d.Radio.SetSpreadingFactor(m.SpreadingFactor)
	d.Radio.SetCodingRate(m.CodingRate)
	d.Radio.SetPreambleLength(preambleLength)
	d.Radio.SetHeaderType(lora.HeaderExplicit)
	return m, nil
}

// DutyCycleWait returns how long to wait until the duty cycle limits allow
// an uplink on any band.
func (d *Device) DutyCycleWait() time.Duration {
	if d.now == nil {
		return 0
	}
	free := d.aggFree
	for _, t := range d.bandFree {
		if t.After(free) {
			free = t
		}
	}
	return max(free.Sub(d.now()), 0)
}

// txWait returns how long to wait before sending on a band. A divisor of 0 is
// a frequency outside all bands.
func (d *Device) txWait(band int, divisor uint16) time.Duration {
	free := d.aggFree
	if divisor > 0 && d.bandFree[band].After(free) {
		free = d.bandFree[band]
	}
	return max(free.Sub(d.now()), 0)
}

// transmit sends b and returns the time the transmission ended. When the
// duty cycle does not allow it yet, it waits if wait is set and otherwise
// returns ErrDutyCycle.
func (d *Device) transmit(freq uint32, dr, power uint8, b []byte, wait bool) (time.Time, error) {
	band, divisor := d.Plan.Band(freq)
	// A sleep for DutyCycleWait can end a timer tick early, so a wait under
	// dutyCycleSlack is slept and not an error.
	if w := d.txWait(band, divisor); w > 0 {
		if !wait && w > dutyCycleSlack {
			return time.Time{}, ErrDutyCycle
		}
		d.sleep(w)
	}
	m, err := d.setModulation(freq, dr)
	if err != nil {
		return time.Time{}, err
	}
	dBm, ok := d.Plan.TxPower(power)
	if !ok {
		dBm, _ = d.Plan.TxPower(0)
	}
	if d.MaxTxPower != 0 && dBm > d.MaxTxPower {
		dBm = d.MaxTxPower
	}
	d.Radio.SetTxPower(dBm)
	d.Radio.SetIqMode(lora.IQStandard)
	d.Radio.SetCrc(true)
	if err := d.Radio.Tx(b, txTimeoutMs); err != nil {
		return time.Time{}, err
	}
	d.txEnd = d.now()
	toa := m.TimeOnAir(len(b))
	if divisor > 0 {
		d.bandFree[band] = d.txEnd.Add(toa * time.Duration(divisor-1))
	}
	if n := d.Session.MaxDutyCycle; n > 0 {
		d.aggFree = d.txEnd.Add(toa * time.Duration(1<<n-1))
	}
	return d.txEnd, nil
}

// rxWindow listens from start until end, or for RXTimeout when end is zero.
// It returns a copy of the packet in d.rx, or nil.
func (d *Device) rxWindow(start, end time.Time, freq uint32, dr uint8) ([]byte, error) {
	if _, err := d.setModulation(freq, dr); err != nil {
		return nil, err
	}
	d.Radio.SetIqMode(lora.IQInverted)
	d.Radio.SetCrc(false)
	if w := start.Add(-rxMargin).Sub(d.now()); w > 0 {
		d.sleep(w)
	}
	timeout := d.RXTimeout
	if timeout == 0 {
		timeout = 3 * time.Second
	}
	if !end.IsZero() {
		timeout = end.Add(-2 * rxMargin).Sub(d.now())
	}
	if timeout < rxMargin {
		timeout = rxMargin
	}
	b, err := d.Radio.Rx(uint32(timeout / time.Millisecond))
	if err != nil || len(b) == 0 {
		return nil, err
	}
	n := copy(d.rx[:], b)
	return d.rx[:n], nil
}

// Downlink is a frame from the network. Payload points into the Device and is
// valid until the next call.
type Downlink struct {
	Received bool
	Port     uint8
	Payload  []byte
	Ack      bool
	FPending bool
}

// Send sends an unconfirmed uplink on port 1 to 223 and listens in RX1 and RX2
// for a downlink. It repeats the uplink up to NbTrans times until a downlink
// arrives. Port 0 with no data sends only the pending MAC commands.
func (d *Device) Send(port uint8, data []byte) (Downlink, error) {
	return d.send(port, data, false)
}

// SendConfirmed sends a confirmed uplink and waits for the ACK. It repeats the
// uplink up to NbTrans times until a downlink arrives, and returns ErrNoAck
// when the downlink has no ACK or none arrives.
func (d *Device) SendConfirmed(port uint8, data []byte) (Downlink, error) {
	return d.send(port, data, true)
}

// ackTimeout is the wait before a confirmed uplink is sent again, 1 to 3 s as
// ACK_TIMEOUT in Semtech LoRa Basics Modem.
func (d *Device) ackTimeout() time.Duration {
	return time.Second + time.Duration(d.now().UnixNano()%int64(2*time.Second))
}

func (d *Device) send(port uint8, data []byte, confirmed bool) (Downlink, error) {
	if !d.activated {
		return Downlink{}, ErrNotActivated
	}
	if port > 223 || port == 0 && len(data) > 0 {
		return Downlink{}, ErrInvalidPort
	}
	s := &d.Session
	if s.FCntUp == 0xffffffff {
		return Downlink{}, ErrFCntOverflow
	}
	f := dataFrame{mtype: mtypeUnconfirmedUp, devAddr: s.DevAddr, fCnt: s.FCntUp, hasPort: port != 0, port: port, payload: data}
	if d.ADR {
		f.fctrl |= fctrlADR
	}
	d.adrUplink(&f)
	dr := s.DataRate
	maxPayload := int(d.Plan.MaxPayload(dr))
	if maxPayload == 0 {
		return Downlink{}, ErrInvalidDataRate
	}
	room := maxPayload - 7 - len(data)
	if f.hasPort {
		room--
	}
	if room < 0 {
		return Downlink{}, ErrFrmPayloadTooLarge
	}
	f.fopts = d.mac.pendingIn(room)
	if confirmed {
		f.mtype = mtypeConfirmedUp
	}
	if d.ackPending {
		f.fctrl |= fctrlACK
	}
	n, err := encodeData(d.tx[:], &f, &d.nwkSKey, &d.appSKey)
	if err != nil {
		return Downlink{}, err
	}
	nb := max(int(s.NbTrans), 1)
	var dl Downlink
	for i := range nb {
		if i > 0 && confirmed {
			d.sleep(d.ackTimeout())
		}
		freq, ok := d.Plan.UplinkChannel(dr)
		if !ok {
			return Downlink{}, ErrNoChannel
		}
		end, err := d.transmit(freq, dr, s.TxPower, d.tx[:n], i > 0)
		if err != nil {
			return Downlink{}, err
		}
		if i == 0 && d.ADR {
			s.ADRAckCnt++
		}
		s.FCntUp = f.fCnt + 1
		d.ackPending = false
		if i == 0 {
			d.mac.sent()
		}
		if dl, err = d.receive(end, freq, dr); err != nil {
			return dl, err
		}
		if dl.Received {
			break
		}
	}
	if confirmed && !dl.Ack {
		return dl, ErrNoAck
	}
	return dl, nil
}

// receive listens in RX1 and RX2 after an uplink. A frame that is not for the
// device does not stop it from listening in RX2, TS001-1.0.4 section 3.3.
func (d *Device) receive(end time.Time, freq uint32, dr uint8) (Downlink, error) {
	s := &d.Session
	rx1 := end.Add(time.Duration(max(s.RX1Delay, 1)) * time.Second)
	f1, dr1 := d.Plan.RX1(freq, dr, s.RX1DROffset)
	b, err := d.rxWindow(rx1, rx1.Add(rx2Delay), f1, dr1)
	if err != nil {
		return Downlink{}, err
	}
	if b != nil {
		if dl, err := d.downlink(b); err == nil {
			return dl, nil
		}
	}
	b, err = d.rxWindow(rx1.Add(rx2Delay), time.Time{}, s.RX2Freq, s.RX2DataRate)
	if err != nil {
		return Downlink{}, err
	}
	if b != nil {
		if dl, err := d.downlink(b); err == nil {
			return dl, nil
		}
	}
	return Downlink{}, nil
}

// downlink decodes a downlink frame for this device.
func (d *Device) downlink(b []byte) (Downlink, error) {
	var f dataFrame
	if err := decodeData(b, &f, &d.nwkSKey, &d.appSKey, d.Session.FCntDown); err != nil {
		return Downlink{}, err
	}
	if f.dir() != dirDown || f.devAddr != d.Session.DevAddr {
		return Downlink{}, ErrInvalidFrame
	}
	if f.fCnt == 0xffffffff {
		return Downlink{}, ErrFCntOverflow
	}
	d.Session.FCntDown = f.fCnt + 1
	d.Session.ADRAckCnt = 0
	d.ackPending = f.mtype == mtypeConfirmedDown
	d.mac.downlink()
	d.handleMAC(f.fopts)
	dl := Downlink{Received: true, Ack: f.fctrl&fctrlACK != 0, FPending: f.fctrl&fctrlFPending != 0}
	if f.hasPort && f.port == 0 {
		d.handleMAC(f.payload)
	} else if f.hasPort {
		dl.Port = f.port
		dl.Payload = f.payload
	}
	return dl, nil
}
