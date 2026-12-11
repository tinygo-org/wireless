package lorawan

import (
	"bytes"
	"errors"
	"testing"
	"time"

	"tinygo.org/x/drivers/lora"
	"tinygo.org/x/wireless/lora/lorawan/region"
)

type radioOp struct {
	tx      bool
	at      time.Time
	freq    uint32
	sf, bw  uint8
	iq      uint8
	crc     bool
	power   int8
	timeout uint32
	pkt     []byte
}

// testRadio records what the device does and replays scripted packets. Its
// clock moves forward on sleep, Tx and an Rx timeout.
type testRadio struct {
	cur    radioOp
	now    time.Time
	record bool
	ops    []radioOp
	rx     [][]byte
	txErr  error
}

func newTestRadio() *testRadio {
	return &testRadio{now: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), record: true}
}

func (r *testRadio) Reset()                      {}
func (r *testRadio) SetFrequency(f uint32)       { r.cur.freq = f }
func (r *testRadio) SetIqMode(m uint8)           { r.cur.iq = m }
func (r *testRadio) SetCodingRate(cr uint8)      {}
func (r *testRadio) SetBandwidth(bw uint8)       { r.cur.bw = bw }
func (r *testRadio) SetCrc(on bool)              { r.cur.crc = on }
func (r *testRadio) SetSpreadingFactor(sf uint8) { r.cur.sf = sf }
func (r *testRadio) SetPreambleLength(n uint16)  {}
func (r *testRadio) SetTxPower(p int8)           { r.cur.power = p }
func (r *testRadio) SetSyncWord(w uint16)        {}
func (r *testRadio) SetPublicNetwork(on bool)    {}
func (r *testRadio) SetHeaderType(h uint8)       {}
func (r *testRadio) LoraConfig(c lora.Config)    {}
func (r *testRadio) sleep(d time.Duration)       { r.now = r.now.Add(d) }
func (r *testRadio) clock() time.Time            { return r.now }
func (r *testRadio) push(b []byte)               { r.rx = append(r.rx, b) }
func (r *testRadio) txOps() (ops []radioOp)      { return r.filter(true) }
func (r *testRadio) rxOps() (ops []radioOp)      { return r.filter(false) }
func (r *testRadio) last() radioOp               { return r.ops[len(r.ops)-1] }
func (r *testRadio) filter(tx bool) (ops []radioOp) {
	for _, op := range r.ops {
		if op.tx == tx {
			ops = append(ops, op)
		}
	}
	return ops
}

func (r *testRadio) Tx(pkt []uint8, timeoutMs uint32) error {
	if r.txErr != nil {
		return r.txErr
	}
	if r.record {
		op := r.cur
		op.tx, op.at, op.pkt = true, r.now, append([]byte{}, pkt...)
		r.ops = append(r.ops, op)
	}
	r.now = r.now.Add(100 * time.Millisecond)
	return nil
}

func (r *testRadio) Rx(timeoutMs uint32) ([]uint8, error) {
	if r.record {
		op := r.cur
		op.at, op.timeout = r.now, timeoutMs
		r.ops = append(r.ops, op)
	}
	var b []byte
	if len(r.rx) > 0 {
		b, r.rx = r.rx[0], r.rx[1:]
	}
	if b == nil {
		r.now = r.now.Add(time.Duration(timeoutMs) * time.Millisecond)
	}
	return b, nil
}

var (
	testDevEUI  = [8]byte(mustHex("1112131415161718"))
	testJoinEUI = [8]byte(mustHex("0102030405060708"))
)

func newTestDevice(t testing.TB, plan region.Plan) (*Device, *testRadio) {
	r := newTestRadio()
	d := &Device{Radio: r, Plan: plan, DevEUI: testDevEUI, JoinEUI: testJoinEUI, AppKey: testAppKey, DevNonce: 0x0102}
	d.now, d.sleep = r.clock, r.sleep
	return d, r
}

// Join accepts from the Python reference for DevNonce 0x0102.
const (
	testJoinAccept       = "20a00f434b1fa56c0d5d66955c9449ba08"
	testJoinAcceptCFList = "2058f0021e87df79493490aac27bbba2fb565037b3a59eba77ed1eb941ad577813"
)

func TestJoin(t *testing.T) {
	d, r := newTestDevice(t, &region.EU868Plan{})
	r.push(mustHex(testJoinAccept))
	if err := d.Join(); err != nil {
		t.Fatal(err)
	}
	tx := r.txOps()
	if len(tx) != 1 || !bytes.Equal(tx[0].pkt, mustHex("0008070605040302011817161514131211020172e74b6a")) {
		t.Fatalf("join request = %x", tx[0].pkt)
	}
	if tx[0].iq != lora.IQStandard || !tx[0].crc || tx[0].sf != lora.SpreadingFactor7 || tx[0].power != 16 {
		t.Errorf("tx = %+v", tx[0])
	}
	rx := r.rxOps()
	if len(rx) != 1 {
		t.Fatalf("rx windows = %d, want 1", len(rx))
	}
	end := tx[0].at.Add(100 * time.Millisecond)
	if rx[0].at != end.Add(5*time.Second-rxMargin) || rx[0].freq != tx[0].freq || rx[0].iq != lora.IQInverted || rx[0].crc {
		t.Errorf("rx1 = %+v, tx ended %v", rx[0], end)
	}
	if rx[0].timeout != 950 {
		t.Errorf("rx1 timeout = %d, want 950", rx[0].timeout)
	}

	s := d.Session
	if !d.Activated() || s.DevAddr != 0x26011234 || s.NetID != 0x13 || s.RX1Delay != 1 || s.RX2DataRate != 3 || s.RX1DROffset != 0 {
		t.Errorf("Session = %+v", s)
	}
	if !bytes.Equal(s.NwkSKey[:], mustHex("8dbb7944923bea3ad05e162dc3625318")) || !bytes.Equal(s.AppSKey[:], mustHex("6d280e50574ea02e8366935677c90dc7")) {
		t.Errorf("keys = %x %x", s.NwkSKey, s.AppSKey)
	}
	if s.RX2Freq != 869525000 || s.DataRate != 3 || d.DevNonce != 0x0103 {
		t.Errorf("Session = %+v, DevNonce %#x", s, d.DevNonce)
	}
}

func TestJoinRX2CFList(t *testing.T) {
	plan := &region.EU868Plan{}
	d, r := newTestDevice(t, plan)
	r.push(nil)
	bad := mustHex(testJoinAccept)
	bad[16] ^= 1
	r.rx[0] = bad
	r.push(mustHex(testJoinAcceptCFList))
	if err := d.Join(); err != nil {
		t.Fatal(err)
	}
	rx := r.rxOps()
	if len(rx) != 2 {
		t.Fatalf("rx windows = %d, want 2", len(rx))
	}
	end := r.txOps()[0].at.Add(100 * time.Millisecond)
	if rx[1].at != end.Add(6*time.Second-rxMargin) || rx[1].freq != 869525000 || rx[1].sf != lora.SpreadingFactor12 || rx[1].timeout != 3000 {
		t.Errorf("rx2 = %+v", rx[1])
	}
	if m := plan.Mask(); m[0] != 0x7f {
		t.Errorf("mask = %x, want 7f", m[0])
	}
}

func TestJoinNoAccept(t *testing.T) {
	d, r := newTestDevice(t, &region.US915Plan{SubBand: 2})
	if err := d.Join(); err != ErrNoJoinAcceptReceived {
		t.Errorf("Join() = %v", err)
	}
	if err := d.Join(); err != ErrNoJoinAcceptReceived {
		t.Errorf("Join() = %v", err)
	}
	tx := r.txOps()
	if len(tx) != 2 || tx[0].bw != lora.Bandwidth_125_0 || tx[1].freq != 904600000 || tx[1].bw != lora.Bandwidth_500_0 {
		t.Errorf("tx = %+v", tx)
	}
	if rx := r.rxOps(); len(rx) != 4 || rx[2].freq != 923900000 || rx[3].freq != 923300000 || rx[3].sf != lora.SpreadingFactor12 {
		t.Errorf("rx = %+v", rx)
	}
	if d.DevNonce != 0x0104 || d.Activated() {
		t.Errorf("DevNonce = %#x, activated %v", d.DevNonce, d.Activated())
	}
}

func TestJoinErrors(t *testing.T) {
	d := &Device{}
	if err := d.Join(); err != ErrNoRadioAttached {
		t.Errorf("no radio = %v", err)
	}
	d.Radio = newTestRadio()
	if err := d.Join(); err != ErrNoPlan {
		t.Errorf("no plan = %v", err)
	}
	d, r := newTestDevice(t, &region.EU868Plan{})
	r.txErr = errors.New("tx")
	if err := d.Join(); err != r.txErr {
		t.Errorf("tx error = %v", err)
	}
	d, r = newTestDevice(t, &region.EU868Plan{})
	d.DevNonce = 0xffff
	if err := d.Join(); err != ErrDevNonceOverflow || len(r.ops) != 0 {
		t.Errorf("DevNonce 0xffff = %v, %d radio ops", err, len(r.ops))
	}
}

func TestMaxTxPower(t *testing.T) {
	d, r := newTestDevice(t, &region.US915Plan{})
	d.MaxTxPower = 20
	d.Join()
	if p := r.txOps()[0].power; p != 20 {
		t.Errorf("power = %d, want 20", p)
	}
}

type keyBlock struct {
	SoftBlock
	keys int
}

func (k *keyBlock) SetKey(key []byte) error {
	k.keys++
	return k.SoftBlock.SetKey(key)
}

func TestSetBlocks(t *testing.T) {
	d, r := newTestDevice(t, &region.EU868Plan{})
	var a, n, s keyBlock
	d.SetBlocks(&a, &n, &s)
	r.push(mustHex(testJoinAccept))
	if err := d.Join(); err != nil {
		t.Fatal(err)
	}
	if a.keys != 1 || n.keys != 1 || s.keys != 1 {
		t.Errorf("SetKey calls = %d %d %d", a.keys, n.keys, s.keys)
	}

	// Blocks set after activation get the session keys.
	mic := d.nwkSKey.joinMIC([]byte{1})
	var n2, s2 keyBlock
	if err := d.SetBlocks(nil, &n2, &s2); err != nil {
		t.Fatal(err)
	}
	if n2.keys != 1 || s2.keys != 1 || d.nwkSKey.joinMIC([]byte{1}) != mic {
		t.Errorf("SetKey calls after activation = %d %d", n2.keys, s2.keys)
	}
}

func TestActivateABP(t *testing.T) {
	d, _ := newTestDevice(t, &region.US915Plan{})
	if err := d.ActivateABP(0x26011234, testNwkSKey, testAppSKey); err != nil {
		t.Fatal(err)
	}
	s := d.Session
	if !d.Activated() || s.DevAddr != 0x26011234 || s.NwkSKey != testNwkSKey || s.AppSKey != testAppSKey {
		t.Errorf("Session = %+v", s)
	}
	if s.RX2Freq != 923300000 || s.RX2DataRate != 8 || s.DataRate != 1 || s.FCntUp != 0 {
		t.Errorf("Session = %+v", s)
	}
	if err := (&Device{}).ActivateABP(1, testNwkSKey, testAppSKey); err != ErrNoRadioAttached {
		t.Errorf("no radio = %v", err)
	}
}

func TestResume(t *testing.T) {
	d, r := newTestDevice(t, &region.EU868Plan{})
	r.push(mustHex(testJoinAccept))
	if err := d.Join(); err != nil {
		t.Fatal(err)
	}
	saved := d.Session
	saved.FCntUp = 42

	d2, _ := newTestDevice(t, &region.EU868Plan{})
	if err := d2.Resume(saved); err != nil {
		t.Fatal(err)
	}
	if !d2.Activated() || d2.Session != saved {
		t.Errorf("Session = %+v", d2.Session)
	}
	if d2.nwkSKey.joinMIC([]byte{1}) != d.nwkSKey.joinMIC([]byte{1}) {
		t.Error("NwkSKey not set")
	}
}

const testDevAddr = 0x26011234

func newABPDevice(t testing.TB, plan region.Plan) (*Device, *testRadio) {
	d, r := newTestDevice(t, plan)
	if err := d.ActivateABP(testDevAddr, testNwkSKey, testAppSKey); err != nil {
		t.Fatal(err)
	}
	return d, r
}

// testDownlink encodes a downlink as the network server would.
func testDownlink(t testing.TB, f dataFrame) []byte {
	nwk, app := testKeys(t)
	if f.mtype == 0 {
		f.mtype = mtypeUnconfirmedDown
	}
	if f.devAddr == 0 {
		f.devAddr = testDevAddr
	}
	var buf [MaxPHYPayload]byte
	n, err := encodeData(buf[:], &f, nwk, app)
	if err != nil {
		t.Fatal(err)
	}
	return append([]byte{}, buf[:n]...)
}

func TestSend(t *testing.T) {
	d, r := newABPDevice(t, &region.EU868Plan{})
	dl, err := send(d, 2, []byte("hi"))
	if err != nil || dl.Received {
		t.Fatalf("Send() = %+v, %v", dl, err)
	}
	tx := r.txOps()
	if len(tx) != 1 {
		t.Fatalf("tx = %d", len(tx))
	}
	nwk, app := testKeys(t)
	var f dataFrame
	if err := decodeData(tx[0].pkt, &f, nwk, app, 0); err != nil {
		t.Fatal(err)
	}
	if f.mtype != mtypeUnconfirmedUp || f.devAddr != testDevAddr || f.port != 2 || string(f.payload) != "hi" || f.fCnt != 0 {
		t.Errorf("uplink = %+v", f)
	}
	if tx[0].sf != lora.SpreadingFactor9 || tx[0].bw != lora.Bandwidth_125_0 {
		t.Errorf("tx = %+v", tx[0])
	}
	rx := r.rxOps()
	end := tx[0].at.Add(100 * time.Millisecond)
	if len(rx) != 2 || rx[0].at != end.Add(time.Second-rxMargin) || rx[0].freq != tx[0].freq || rx[0].sf != lora.SpreadingFactor9 {
		t.Errorf("rx1 = %+v", rx)
	}
	if rx[1].at != end.Add(2*time.Second-rxMargin) || rx[1].freq != 869525000 || rx[1].sf != lora.SpreadingFactor12 {
		t.Errorf("rx2 = %+v", rx[1])
	}
	if d.Session.FCntUp != 1 {
		t.Errorf("FCntUp = %d", d.Session.FCntUp)
	}
}

func TestSendDownlink(t *testing.T) {
	d, r := newABPDevice(t, &region.EU868Plan{})
	d.Session.RX1Delay = 2
	d.Session.RX1DROffset = 2
	r.push(testDownlink(t, dataFrame{fctrl: fctrlFPending, fCnt: 5, hasPort: true, port: 9, payload: []byte("down")}))
	dl, err := send(d, 1, []byte{1})
	if err != nil {
		t.Fatal(err)
	}
	if !dl.Received || dl.Port != 9 || string(dl.Payload) != "down" || !dl.FPending || dl.Ack {
		t.Errorf("downlink = %+v", dl)
	}
	rx := r.rxOps()
	end := r.txOps()[0].at.Add(100 * time.Millisecond)
	if len(rx) != 1 || rx[0].at != end.Add(2*time.Second-rxMargin) || rx[0].sf != lora.SpreadingFactor11 {
		t.Errorf("rx = %+v", rx)
	}
	if d.Session.FCntDown != 6 {
		t.Errorf("FCntDown = %d", d.Session.FCntDown)
	}

	// A replay is ignored, and a frame for another device does not stop RX2.
	r.push(testDownlink(t, dataFrame{fCnt: 5, hasPort: true, port: 9}))
	r.push(testDownlink(t, dataFrame{devAddr: 1, fCnt: 6}))
	if dl, err := send(d, 1, nil); err != nil || dl.Received {
		t.Errorf("Send() = %+v, %v", dl, err)
	}
	r.push(nil)
	r.push(testDownlink(t, dataFrame{fCnt: 0x10002}))
	if dl, err := send(d, 1, nil); err != nil || !dl.Received || dl.Port != 0 || dl.Payload != nil {
		t.Errorf("RX2 Send() = %+v, %v", dl, err)
	}
	if d.Session.FCntDown != 0x10003 {
		t.Errorf("FCntDown = %#x", d.Session.FCntDown)
	}
}

func TestDownlinkFCntOverflow(t *testing.T) {
	d, r := newABPDevice(t, &region.EU868Plan{})
	d.Session.FCntDown = 0xffff0000
	r.push(testDownlink(t, dataFrame{fCnt: 0xffffffff}))
	if dl, err := d.Send(1, nil); err != nil || dl.Received {
		t.Errorf("Send() = %+v, %v", dl, err)
	}
	if d.Session.FCntDown != 0xffff0000 {
		t.Errorf("FCntDown = %#x, want 0xffff0000", d.Session.FCntDown)
	}
}

func TestSendNbTrans(t *testing.T) {
	d, r := newABPDevice(t, &region.EU868Plan{})
	d.Session.NbTrans = 3
	if _, err := send(d, 1, nil); err != nil {
		t.Fatal(err)
	}
	tx := r.txOps()
	if len(tx) != 3 || !bytes.Equal(tx[0].pkt, tx[2].pkt) || d.Session.FCntUp != 1 {
		t.Errorf("tx = %d, FCntUp %d", len(tx), d.Session.FCntUp)
	}
	r.ops = nil
	r.push(nil)
	r.push(nil)
	r.push(testDownlink(t, dataFrame{}))
	if dl, _ := send(d, 1, nil); !dl.Received || len(r.txOps()) != 2 {
		t.Errorf("downlink = %+v, tx = %d", dl, len(r.txOps()))
	}
}

func TestSendErrors(t *testing.T) {
	d, r := newTestDevice(t, &region.EU868Plan{})
	if _, err := send(d, 1, nil); err != ErrNotActivated {
		t.Errorf("not activated = %v", err)
	}
	d.ActivateABP(testDevAddr, testNwkSKey, testAppSKey)
	if _, err := send(d, 224, nil); err != ErrInvalidPort {
		t.Errorf("port 224 = %v", err)
	}
	if _, err := send(d, 0, []byte{1}); err != ErrInvalidPort {
		t.Errorf("port 0 with data = %v", err)
	}
	d.Session.DataRate = 0
	if _, err := send(d, 1, make([]byte, 52)); err != ErrFrmPayloadTooLarge {
		t.Errorf("large = %v", err)
	}
	if _, err := send(d, 1, make([]byte, 51)); err != nil {
		t.Errorf("max size = %v", err)
	}
	d.Session.DataRate = 6
	if _, err := send(d, 1, nil); err != ErrNoChannel {
		t.Errorf("no channel = %v", err)
	}
	d.Session.DataRate = 7
	if _, err := send(d, 1, nil); err != ErrInvalidDataRate {
		t.Errorf("bad data rate = %v", err)
	}
	d.Session.DataRate = 0
	r.txErr = errors.New("tx")
	if _, err := send(d, 1, nil); err != r.txErr {
		t.Errorf("tx error = %v", err)
	}
	r.txErr = nil
	d.Session.FCntUp = 0xffffffff
	if _, err := send(d, 1, nil); err != ErrFCntOverflow {
		t.Errorf("overflow = %v", err)
	}
}

func TestSendAllocs(t *testing.T) {
	d, r := newABPDevice(t, &region.EU868Plan{})
	r.record = false
	for i := range 20 {
		r.push(testDownlink(t, dataFrame{fCnt: uint32(i), hasPort: true, port: 3, payload: []byte("data")}))
	}
	data := []byte("hello")
	n := testing.AllocsPerRun(10, func() {
		if dl, err := send(d, 1, data); err != nil || !dl.Received {
			t.Fatalf("Send() = %+v, %v", dl, err)
		}
	})
	if n != 0 {
		t.Errorf("allocs with downlink = %v, want 0", n)
	}
	n = testing.AllocsPerRun(10, func() { send(d, 1, data) })
	if n != 0 {
		t.Errorf("allocs = %v, want 0", n)
	}
}

func lastUplink(t *testing.T, r *testRadio) dataFrame {
	t.Helper()
	tx := r.txOps()
	nwk, app := testKeys(t)
	var f dataFrame
	if err := decodeData(tx[len(tx)-1].pkt, &f, nwk, app, 0); err != nil {
		t.Fatal(err)
	}
	return f
}

func TestSendConfirmed(t *testing.T) {
	d, r := newABPDevice(t, &region.EU868Plan{})
	d.Session.NbTrans = 3
	r.push(nil)
	r.push(nil)
	r.push(testDownlink(t, dataFrame{fctrl: fctrlACK, fCnt: 1}))
	dl, err := sendConfirmed(d, 1, []byte("c"))
	if err != nil || !dl.Ack {
		t.Fatalf("SendConfirmed() = %+v, %v", dl, err)
	}
	tx := r.txOps()
	if len(tx) != 2 || !bytes.Equal(tx[0].pkt, tx[1].pkt) {
		t.Fatalf("tx = %d, want 2 equal frames", len(tx))
	}
	if gap := tx[1].at.Sub(tx[0].at); gap < 3*time.Second {
		t.Errorf("retransmission after %v", gap)
	}
	if f := lastUplink(t, r); f.mtype != mtypeConfirmedUp || f.fCnt != 0 {
		t.Errorf("uplink = %+v", f)
	}
	if d.Session.FCntUp != 1 {
		t.Errorf("FCntUp = %d", d.Session.FCntUp)
	}

	r.ops = nil
	dl, err = sendConfirmed(d, 1, nil)
	if err != ErrNoAck || len(r.txOps()) != 3 {
		t.Errorf("no ack = %+v, %v, tx %d", dl, err, len(r.txOps()))
	}
}

func TestDownlinkAck(t *testing.T) {
	d, r := newABPDevice(t, &region.EU868Plan{})
	r.push(testDownlink(t, dataFrame{mtype: mtypeConfirmedDown, hasPort: true, port: 4, payload: []byte{1}}))
	if dl, err := send(d, 1, nil); err != nil || !dl.Received {
		t.Fatalf("Send() = %+v, %v", dl, err)
	}
	if f := lastUplink(t, r); f.fctrl&fctrlACK != 0 {
		t.Error("first uplink has ACK")
	}
	send(d, 1, nil)
	if f := lastUplink(t, r); f.fctrl&fctrlACK == 0 {
		t.Error("uplink after a confirmed downlink has no ACK")
	}
	send(d, 1, nil)
	if f := lastUplink(t, r); f.fctrl&fctrlACK != 0 {
		t.Error("ACK sent twice")
	}
}

// A confirmed uplink stops at a downlink without ACK, so its data and the ACK
// it asks for are not lost to a retry.
func TestSendConfirmedDownlinkNoAck(t *testing.T) {
	d, r := newABPDevice(t, &region.EU868Plan{})
	d.Session.NbTrans = 3
	r.push(testDownlink(t, dataFrame{mtype: mtypeConfirmedDown, hasPort: true, port: 4, payload: []byte{7}}))
	dl, err := d.SendConfirmed(1, nil)
	if err != ErrNoAck || !dl.Received || dl.Port != 4 || !bytes.Equal(dl.Payload, []byte{7}) {
		t.Fatalf("SendConfirmed() = %+v, %v", dl, err)
	}
	if n := len(r.txOps()); n != 1 {
		t.Errorf("tx = %d, want 1", n)
	}
	d.sleep(time.Hour)
	d.Send(1, nil)
	if f := lastUplink(t, r); f.fctrl&fctrlACK == 0 {
		t.Error("uplink after a confirmed downlink has no ACK")
	}
}

func TestNewSessionClearsAck(t *testing.T) {
	d, r := newABPDevice(t, &region.EU868Plan{})
	r.push(testDownlink(t, dataFrame{mtype: mtypeConfirmedDown}))
	d.Send(1, nil)
	if err := d.ActivateABP(testDevAddr, testNwkSKey, testAppSKey); err != nil {
		t.Fatal(err)
	}
	d.sleep(time.Hour)
	d.Send(1, nil)
	if f := lastUplink(t, r); f.fctrl&fctrlACK != 0 {
		t.Error("new session sent the ACK of the old one")
	}
}

// send waits out the duty cycle, as an application would, and sends.
func send(d *Device, port uint8, data []byte) (Downlink, error) {
	d.sleep(d.DutyCycleWait())
	return d.Send(port, data)
}

func sendConfirmed(d *Device, port uint8, data []byte) (Downlink, error) {
	d.sleep(d.DutyCycleWait())
	return d.SendConfirmed(port, data)
}

func TestDutyCycle(t *testing.T) {
	d, r := newABPDevice(t, &region.EU868Plan{})
	d.Session.DataRate = 0
	if _, err := d.Send(1, nil); err != nil {
		t.Fatal(err)
	}
	// 13 bytes at SF12 take 1155 ms, and the band allows 1%.
	wait := d.DutyCycleWait()
	free := r.now.Add(wait)
	end := r.txOps()[0].at.Add(100 * time.Millisecond)
	if want := end.Add(99 * 1155072 * time.Microsecond).Sub(r.now); wait != want {
		t.Errorf("DutyCycleWait() = %v, want %v", wait, want)
	}
	if _, err := d.Send(1, nil); err != ErrDutyCycle {
		t.Errorf("Send() = %v, want ErrDutyCycle", err)
	}
	// A sleep that ends a little early still sends.
	r.sleep(wait - 500*time.Microsecond)
	if _, err := d.Send(1, nil); err != nil {
		t.Errorf("Send() after wait = %v", err)
	}
	if tx := r.txOps(); tx[len(tx)-1].at.Before(free) {
		t.Errorf("sent %v before the duty cycle allows it", free.Sub(tx[len(tx)-1].at))
	}

	// The DutyCycleReq limit of 1/2^10 is longer.
	d.Session.MaxDutyCycle = 10
	r.sleep(d.DutyCycleWait())
	d.Send(1, nil)
	if w := d.DutyCycleWait(); w < 1000*time.Second {
		t.Errorf("DutyCycleWait() = %v", w)
	}

	us, _ := newABPDevice(t, &region.US915Plan{})
	us.Send(1, nil)
	if w := us.DutyCycleWait(); w != 0 {
		t.Errorf("US915 DutyCycleWait() = %v", w)
	}

	// 868.65 MHz is outside all bands, so the 0.1% band at 864.1 MHz does
	// not block it.
	plan := &region.EU868Plan{}
	d, _ = newABPDevice(t, plan)
	plan.NewChannel(3, 8641000, 0, 5)
	plan.NewChannel(4, 8686500, 0, 5)
	plan.SetMask(&region.ChannelMask{1 << 3})
	if _, err := d.Send(1, nil); err != nil {
		t.Fatal(err)
	}
	plan.SetMask(&region.ChannelMask{1 << 4})
	if _, err := d.Send(1, nil); err != nil {
		t.Errorf("Send() outside all bands = %v", err)
	}
}
