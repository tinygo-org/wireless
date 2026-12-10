package ieee802154

import (
	"testing"
	"time"
)

type mockRadio struct {
	sent    [][]byte
	txErrs  []error
	pending bool
	rxq     [][]byte
	onTx    func(m *mockRadio, frame []byte)
	channel uint8
	pan     uint16
	short   uint16
	ext     uint64
}

func (r *mockRadio) Transmit(frame []byte, cca bool) error {
	r.sent = append(r.sent, append([]byte(nil), frame...))
	if len(r.txErrs) > 0 {
		err := r.txErrs[0]
		r.txErrs = r.txErrs[1:]
		return err
	}
	if r.onTx != nil {
		r.onTx(r, frame)
	}
	return nil
}

func (r *mockRadio) AckFramePending() bool { return r.pending }

func (r *mockRadio) Receive(buf []byte, timeout time.Duration) (RxInfo, error) {
	if len(r.rxq) == 0 {
		return RxInfo{}, ErrTimeout
	}
	f := r.rxq[0]
	r.rxq = r.rxq[1:]
	return RxInfo{Length: copy(buf, f), RSSI: -40, LQI: 200}, nil
}

func (r *mockRadio) SetChannel(ch uint8) error { r.channel = ch; return nil }
func (r *mockRadio) SetPANID(id uint16)        { r.pan = id }
func (r *mockRadio) SetShortAddr(a uint16)     { r.short = a }
func (r *mockRadio) SetExtAddr(a uint64)       { r.ext = a }

func testConfig() Config {
	return Config{
		MaxFrameRetries:  3,
		MaxCSMABackoffs:  4,
		ResponseWaitTime: time.Millisecond,
		FrameWaitTime:    time.Millisecond,
	}
}

func dataHeader() Header {
	return Header{Type: FrameData, AckRequest: true, PANIDCompression: true,
		Dst: ShortAddress(1, 0), Src: ShortAddress(1, 2)}
}

func TestSendRetriesOnNoAck(t *testing.T) {
	r := &mockRadio{txErrs: []error{ErrNoAck, ErrNoAck}}
	m := New(r, testExt, testConfig())
	h := dataHeader()
	if err := m.Send(&h, []byte("x")); err != nil {
		t.Fatal(err)
	}
	if len(r.sent) != 3 || r.sent[0][2] != r.sent[2][2] {
		t.Fatalf("sent %d frames", len(r.sent))
	}
}

func TestSendGivesUp(t *testing.T) {
	r := &mockRadio{txErrs: []error{ErrNoAck, ErrNoAck, ErrNoAck, ErrNoAck, ErrNoAck}}
	m := New(r, testExt, testConfig())
	h := dataHeader()
	if err := m.Send(&h, nil); err != ErrNoAck {
		t.Fatalf("got %v", err)
	}
	if len(r.sent) != 4 {
		t.Fatalf("sent %d frames, want 4", len(r.sent))
	}
}

func TestSendNoRetryWithoutAck(t *testing.T) {
	r := &mockRadio{txErrs: []error{ErrNoAck}}
	m := New(r, testExt, testConfig())
	h := dataHeader()
	h.AckRequest = false
	if err := m.Send(&h, nil); err != ErrNoAck || len(r.sent) != 1 {
		t.Fatalf("got %v after %d frames", err, len(r.sent))
	}
}

func TestCSMAChannelAccessFailure(t *testing.T) {
	busy := make([]error, 6)
	for i := range busy {
		busy[i] = ErrChannelBusy
	}
	r := &mockRadio{txErrs: busy}
	m := New(r, testExt, testConfig())
	h := dataHeader()
	if err := m.Send(&h, nil); err != ErrChannelAccessFailure {
		t.Fatalf("got %v", err)
	}
	if len(r.sent) != 5 {
		t.Fatalf("sent %d frames, want 5", len(r.sent))
	}
}

func TestCSMABackoff(t *testing.T) {
	r := &mockRadio{txErrs: []error{ErrChannelBusy}}
	cfg := testConfig()
	cfg.MinBE, cfg.MaxBE = 3, 5
	m := New(r, testExt, cfg)
	h := dataHeader()
	if err := m.Send(&h, nil); err != nil || len(r.sent) != 2 {
		t.Fatalf("got %v after %d frames", err, len(r.sent))
	}
}

func TestSequence(t *testing.T) {
	r := &mockRadio{}
	m := New(r, testExt, testConfig())
	for i := 0; i < 3; i++ {
		h := dataHeader()
		if err := m.Send(&h, nil); err != nil {
			t.Fatal(err)
		}
	}
	if r.sent[1][2] != r.sent[0][2]+1 || r.sent[2][2] != r.sent[0][2]+2 {
		t.Fatalf("sequence %d %d %d", r.sent[0][2], r.sent[1][2], r.sent[2][2])
	}
}

func TestNewSetsAddresses(t *testing.T) {
	r := &mockRadio{}
	m := New(r, testExt, testConfig())
	if r.ext != testExt || r.pan != BroadcastPANID || r.short != BroadcastShort {
		t.Fatalf("radio %+v", r)
	}
	if m.SrcAddr() != ExtAddress(BroadcastPANID, testExt) {
		t.Fatalf("src %+v", m.SrcAddr())
	}
	m.SetShortAddr(7)
	if m.SrcAddr() != ShortAddress(BroadcastPANID, 7) {
		t.Fatalf("src %+v", m.SrcAddr())
	}
}

func TestActiveScan(t *testing.T) {
	r := &mockRadio{}
	r.onTx = func(r *mockRadio, frame []byte) {
		if frame[len(frame)-1] == byte(CmdBeaconRequest) && r.channel == 15 {
			// Answer twice to check that the scan drops the copy.
			r.rxq = append(r.rxq, zigbeeBeacon, zigbeeBeacon)
		}
	}
	m := New(r, testExt, testConfig())
	m.SetChannel(20)
	m.SetPANID(0x4321)

	var out [4]PANDescriptor
	n, err := m.ActiveScan(AllChannels, 0, out[:])
	if err != nil {
		t.Fatal(err)
	}
	if len(r.sent) != 16 {
		t.Fatalf("sent %d beacon requests", len(r.sent))
	}
	if n != 1 {
		t.Fatalf("found %d PANs", n)
	}
	d := out[0]
	if d.Channel != 15 || d.Coord != ShortAddress(0x1234, 0) || !d.Superframe.AssociationPermit ||
		len(d.BeaconPayload()) != 15 || d.RSSI != -40 {
		t.Fatalf("descriptor %+v", d)
	}
	if r.channel != 20 || r.pan != 0x4321 {
		t.Fatalf("channel %d PAN %x not restored", r.channel, r.pan)
	}
}

func TestAssociate(t *testing.T) {
	const pan, short = 0x1234, 0x5678
	coord := ShortAddress(pan, 0)
	r := &mockRadio{}
	r.onTx = func(r *mockRadio, frame []byte) {
		var f Frame
		if f.Decode(frame) != nil || f.Type != FrameCommand {
			return
		}
		switch CommandID(f.Payload[0]) {
		case CmdAssociationRequest:
			if f.Src != ExtAddress(BroadcastPANID, testExt) || Capability(f.Payload[1]) != CapAllocateAddress|CapRxOnWhenIdle {
				t.Errorf("association request %+v % x", f.Header, f.Payload)
			}
		case CmdDataRequest:
			if f.Src.Mode != AddrExt {
				t.Errorf("data request from %+v", f.Src)
			}
			r.pending = true
			h := Header{Type: FrameCommand, AckRequest: true, PANIDCompression: true,
				Dst: ExtAddress(pan, testExt), Src: ExtAddress(pan, 0x1122)}
			var b [MaxFrame]byte
			n, _ := EncodeFrame(b[:], &h, []byte{byte(CmdAssociationResponse), 0x78, 0x56, 0})
			r.rxq = append(r.rxq, b[:n])
		}
	}
	m := New(r, testExt, testConfig())
	got, status, err := m.Associate(11, coord, CapAllocateAddress|CapRxOnWhenIdle)
	if err != nil || status != AssocSuccess || got != short {
		t.Fatalf("got %x %v %v", got, status, err)
	}
	if r.short != short || r.pan != pan || r.channel != 11 || m.SrcAddr() != ShortAddress(pan, short) {
		t.Fatalf("radio %+v", r)
	}
}

func TestAssociateNoResponse(t *testing.T) {
	r := &mockRadio{}
	m := New(r, testExt, testConfig())
	if _, _, err := m.Associate(11, ShortAddress(1, 0), CapAllocateAddress); err != ErrNoAssocResponse {
		t.Fatalf("got %v", err)
	}
	if len(r.sent) != 5 {
		t.Fatalf("sent %d frames, want 1 request and 4 polls", len(r.sent))
	}
}

func TestPoll(t *testing.T) {
	r := &mockRadio{}
	m := New(r, testExt, testConfig())
	m.SetPANID(1)
	m.SetShortAddr(2)
	var f Frame
	if got, err := m.Poll(ShortAddress(1, 0), &f); got || err != nil {
		t.Fatalf("no pending got %v %v", got, err)
	}

	r.pending = true
	if _, err := m.Poll(ShortAddress(1, 0), &f); err != ErrNoData {
		t.Fatalf("pending with no frame got %v", err)
	}

	h := Header{Type: FrameData, PANIDCompression: true, Dst: ShortAddress(1, 3), Src: ShortAddress(1, 0)}
	var other, mine [MaxFrame]byte
	n1, _ := EncodeFrame(other[:], &h, []byte("other"))
	h.Dst.Short = 2
	n2, _ := EncodeFrame(mine[:], &h, []byte("mine"))
	r.rxq = [][]byte{other[:n1], mine[:n2]}
	if got, err := m.Poll(ShortAddress(1, 0), &f); !got || err != nil || string(f.Payload) != "mine" {
		t.Fatalf("got %v %v %q", got, err, f.Payload)
	}
}

func TestReceiveSkipsBadFrames(t *testing.T) {
	r := &mockRadio{rxq: [][]byte{{0x01}, zigbeeBeacon}}
	m := New(r, testExt, testConfig())
	var f Frame
	if err := m.Receive(&f, time.Second); err != nil || f.Type != FrameBeacon {
		t.Fatalf("got %v %+v", err, f.Header)
	}
	if err := m.Receive(&f, time.Millisecond); err != ErrTimeout {
		t.Fatalf("empty got %v", err)
	}
}
