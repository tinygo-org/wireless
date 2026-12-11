package lorawan

import (
	"bytes"
	"testing"
)

func testKeys(t testing.TB) (nwk, app *cipherKey) {
	return testKey(t, testNwkSKey), testKey(t, testAppSKey)
}

func TestEncodeData(t *testing.T) {
	nwk, app := testKeys(t)
	var buf [MaxPHYPayload]byte
	f := dataFrame{mtype: mtypeUnconfirmedUp, devAddr: 0x49be7df1, fCnt: 2, hasPort: true, port: 1, payload: []byte("test")}
	n, err := encodeData(buf[:], &f, nwk, app)
	if err != nil {
		t.Fatal(err)
	}
	if want := mustHex(frameCryptoTests[0].frame); !bytes.Equal(buf[:n], want) {
		t.Errorf("encodeData() = %x, want %x", buf[:n], want)
	}
	if string(f.payload) != "test" {
		t.Error("encodeData() changed the payload")
	}

	b := make([]byte, 40)
	for i := range b {
		b[i] = byte(i)
	}
	f = dataFrame{mtype: mtypeConfirmedUp, devAddr: 0x26011234, fctrl: fctrlADR, fCnt: 0x10203, hasPort: true, port: 10, payload: b}
	n, err = encodeData(buf[:], &f, nwk, app)
	if err != nil {
		t.Fatal(err)
	}
	if want := mustHex(frameCryptoTests[1].frame); !bytes.Equal(buf[:n], want) {
		t.Errorf("encodeData() = %x, want %x", buf[:n], want)
	}

	if n := testing.AllocsPerRun(10, func() { encodeData(buf[:], &f, nwk, app) }); n != 0 {
		t.Errorf("allocs = %v, want 0", n)
	}
}

func TestEncodeDataErrors(t *testing.T) {
	nwk, app := testKeys(t)
	var buf [MaxPHYPayload]byte
	f := dataFrame{payload: []byte{1}}
	if _, err := encodeData(buf[:], &f, nwk, app); err != ErrInvalidFrame {
		t.Errorf("payload without port error = %v, want ErrInvalidFrame", err)
	}
	f = dataFrame{hasPort: true, port: 1, payload: make([]byte, MaxPHYPayload)}
	if _, err := encodeData(buf[:], &f, nwk, app); err != ErrFrmPayloadTooLarge {
		t.Errorf("large payload error = %v, want ErrFrmPayloadTooLarge", err)
	}
	var big [MaxPHYPayload + 1]byte
	f = dataFrame{hasPort: true, port: 1, payload: make([]byte, MaxPHYPayload-12)}
	if _, err := encodeData(big[:], &f, nwk, app); err != ErrFrmPayloadTooLarge {
		t.Errorf("over MaxPHYPayload error = %v, want ErrFrmPayloadTooLarge", err)
	}
}

func TestDecodeData(t *testing.T) {
	nwk, app := testKeys(t)
	b := mustHex("603412012600070000651329235776")
	var f dataFrame
	if err := decodeData(b, &f, nwk, app, 0); err != nil {
		t.Fatal(err)
	}
	if f.mtype != mtypeUnconfirmedDown || f.devAddr != 0x26011234 || f.fCnt != 7 || !f.hasPort || f.port != 0 {
		t.Errorf("decodeData() = %+v", f)
	}
	if !bytes.Equal(f.payload, mustHex("0603")) {
		t.Errorf("payload = %x, want 0603", f.payload)
	}

	b = mustHex("40f17dbe4900020001954378762b11ff0d")
	if err := decodeData(b, &f, nwk, app, 0); err != nil {
		t.Fatal(err)
	}
	if string(f.payload) != "test" || f.port != 1 {
		t.Errorf("payload = %q port %d", f.payload, f.port)
	}

	// The upper 16 bits of the frame counter come from next.
	var buf [MaxPHYPayload]byte
	up := dataFrame{mtype: mtypeUnconfirmedDown, devAddr: 1, fCnt: 0x30004}
	n, _ := encodeData(buf[:], &up, nwk, app)
	if err := decodeData(buf[:n], &f, nwk, app, 0x2ffff); err != nil || f.fCnt != 0x30004 || f.hasPort {
		t.Errorf("decodeData() = %+v, %v", f, err)
	}
	n, _ = encodeData(buf[:], &up, nwk, app)
	if err := decodeData(buf[:n], &f, nwk, app, 0); err != ErrInvalidMic {
		t.Errorf("wrong upper fCnt error = %v, want ErrInvalidMic", err)
	}

	b = mustHex("603412012600070000651329235776")
	enc := bytes.Clone(b)
	if n := testing.AllocsPerRun(10, func() {
		copy(b, enc)
		if err := decodeData(b, &f, nwk, app, 0); err != nil {
			t.Fatal(err)
		}
	}); n != 0 {
		t.Errorf("allocs = %v, want 0", n)
	}
}

func TestDecodeDataErrors(t *testing.T) {
	nwk, app := testKeys(t)
	var f dataFrame
	for _, tt := range []struct {
		name  string
		frame string
		err   error
	}{
		{"short", "40f17dbe490002", ErrInvalidPacketLength},
		{"bad mic", "40f17dbe4900020001954378762b11ff0e", ErrInvalidMic},
		{"join request", "0008070605040302011817161514131211020172e74b6a", ErrInvalidFrame},
		{"major", "41f17dbe4900020001954378762b11ff0d", ErrInvalidFrame},
	} {
		if err := decodeData(mustHex(tt.frame), &f, nwk, app, 0); err != tt.err {
			t.Errorf("%s: error = %v, want %v", tt.name, err, tt.err)
		}
	}
	big := make([]byte, MaxPHYPayload+1)
	big[0] = mtypeUnconfirmedDown << 5
	if err := decodeData(big, &f, nwk, app, 0); err != ErrInvalidPacketLength {
		t.Errorf("over MaxPHYPayload error = %v, want ErrInvalidPacketLength", err)
	}
}

func TestFOpts(t *testing.T) {
	nwk, app := testKeys(t)
	want := mustHex("6034120126230500020501035f77f81d6ceb25b791032e2e3a5a50dc74c6")
	var buf [MaxPHYPayload]byte
	f := dataFrame{mtype: mtypeUnconfirmedDown, devAddr: 0x26011234, fctrl: fctrlACK, fCnt: 0x10005,
		fopts: mustHex("020501"), hasPort: true, port: 3, payload: []byte("hello downlink")}
	n, err := encodeData(buf[:], &f, nwk, app)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(buf[:n], want) {
		t.Errorf("encodeData() = %x, want %x", buf[:n], want)
	}

	var d dataFrame
	if err := decodeData(want, &d, nwk, app, 0x10000); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(d.fopts, mustHex("020501")) || d.fctrl&fctrlACK == 0 || string(d.payload) != "hello downlink" {
		t.Errorf("decodeData() = %+v", d)
	}

	// FOpts only, with no port.
	f = dataFrame{mtype: mtypeUnconfirmedUp, devAddr: 1, fopts: mustHex("0203")}
	n, _ = encodeData(buf[:], &f, nwk, app)
	if err := decodeData(buf[:n], &d, nwk, app, 0); err != nil || d.hasPort || !bytes.Equal(d.fopts, f.fopts) {
		t.Errorf("decodeData() = %+v, %v", d, err)
	}
}

func TestFOptsErrors(t *testing.T) {
	nwk, app := testKeys(t)
	var buf [MaxPHYPayload]byte
	f := dataFrame{fopts: make([]byte, 16)}
	if _, err := encodeData(buf[:], &f, nwk, app); err != ErrInvalidFrame {
		t.Errorf("16 byte fopts error = %v, want ErrInvalidFrame", err)
	}
	f = dataFrame{fopts: []byte{2}, hasPort: true, port: 0}
	if _, err := encodeData(buf[:], &f, nwk, app); err != ErrInvalidFrame {
		t.Errorf("fopts with port 0 error = %v, want ErrInvalidFrame", err)
	}

	// FOptsLen past the end of the frame.
	var d dataFrame
	if err := decodeData(mustHex("40f17dbe490f020001954378762b11ff0d"), &d, nwk, app, 0); err != ErrInvalidPacketLength {
		t.Errorf("long FOptsLen error = %v, want ErrInvalidPacketLength", err)
	}

	// FOpts with port 0 and a good MIC.
	b := mustHex("60010000000100000200060000000000")
	m := nwk.dataMIC(dirDown, 1, 0, b[:len(b)-4])
	copy(b[len(b)-4:], m[:])
	if err := decodeData(b, &d, nwk, app, 0); err != ErrInvalidFrame {
		t.Errorf("fopts with port 0 error = %v, want ErrInvalidFrame", err)
	}
}

func TestFullFCnt(t *testing.T) {
	for _, tt := range []struct {
		next uint32
		low  uint16
		want uint32
		ok   bool
	}{
		{0, 0, 0, true},
		{0, 5, 5, true},
		{5, 5, 5, true},
		{6, 5, 0x10005, true},
		{0xfffe, 1, 0x10001, true},
		{0x1fff0, 0xfff5, 0x1fff5, true},
		{0xffff0000, 3, 0xffff0003, true},
		{0xfffffff0, 3, 0, false},
	} {
		got, ok := fullFCnt(tt.next, tt.low)
		if got != tt.want || ok != tt.ok {
			t.Errorf("fullFCnt(%#x, %#x) = %#x, %v, want %#x, %v", tt.next, tt.low, got, ok, tt.want, tt.ok)
		}
	}
}

func TestDecodeDataReplay(t *testing.T) {
	nwk, app := testKeys(t)
	var buf [MaxPHYPayload]byte
	var f dataFrame
	down := dataFrame{mtype: mtypeUnconfirmedDown, devAddr: 1, fCnt: 0x1fffe, hasPort: true, port: 2, payload: []byte{1}}
	n, _ := encodeData(buf[:], &down, nwk, app)
	frame := append([]byte{}, buf[:n]...)

	if err := decodeData(append([]byte{}, frame...), &f, nwk, app, 0x1fffe); err != nil || f.fCnt != 0x1fffe {
		t.Errorf("decodeData() = %#x, %v", f.fCnt, err)
	}
	if err := decodeData(append([]byte{}, frame...), &f, nwk, app, 0x1ffff); err != ErrInvalidMic {
		t.Errorf("replay error = %v, want ErrInvalidMic", err)
	}

	// Rolls over the low 16 bits.
	down.fCnt = 0x20001
	n, _ = encodeData(buf[:], &down, nwk, app)
	if err := decodeData(buf[:n], &f, nwk, app, 0x1ffff); err != nil || f.fCnt != 0x20001 {
		t.Errorf("rollover decodeData() = %#x, %v", f.fCnt, err)
	}

	if err := decodeData(frame, &f, nwk, app, 0xffffffff); err != ErrFCntOverflow {
		t.Errorf("overflow error = %v, want ErrFCntOverflow", err)
	}
}

func TestEncodeJoinRequest(t *testing.T) {
	k := testKey(t, testAppKey)
	joinEUI := [8]byte(mustHex("0102030405060708"))
	devEUI := [8]byte(mustHex("1112131415161718"))
	var buf [MaxPHYPayload]byte
	n, err := encodeJoinRequest(buf[:], &joinEUI, &devEUI, 0x0102, k)
	if err != nil {
		t.Fatal(err)
	}
	if want := mustHex("0008070605040302011817161514131211020172e74b6a"); !bytes.Equal(buf[:n], want) {
		t.Errorf("encodeJoinRequest() = %x, want %x", buf[:n], want)
	}
	if _, err := encodeJoinRequest(buf[:22], &joinEUI, &devEUI, 1, k); err != ErrFrmPayloadTooLarge {
		t.Errorf("short buffer error = %v", err)
	}
	if n := testing.AllocsPerRun(10, func() { encodeJoinRequest(buf[:], &joinEUI, &devEUI, 1, k) }); n != 0 {
		t.Errorf("allocs = %v, want 0", n)
	}
}

func TestDecodeJoinAccept(t *testing.T) {
	k := testKey(t, testAppKey)
	var ja joinAccept
	if err := decodeJoinAccept(mustHex("20a00f434b1fa56c0d5d66955c9449ba08"), k, &ja); err != nil {
		t.Fatal(err)
	}
	if ja.netID != 0x13 || ja.devAddr != 0x26011234 || ja.dlSettings != 3 || ja.rxDelay != 1 || ja.hasCFList {
		t.Errorf("decodeJoinAccept() = %+v", ja)
	}
	if !bytes.Equal(ja.joinNonceNetID[:], mustHex("0c0b0a130000")) {
		t.Errorf("joinNonceNetID = %x", ja.joinNonceNetID)
	}

	if err := decodeJoinAccept(mustHex("2058f0021e87df79493490aac27bbba2fb565037b3a59eba77ed1eb941ad577813"), k, &ja); err != nil {
		t.Fatal(err)
	}
	if !ja.hasCFList || !bytes.Equal(ja.cfList[:], mustHex("184f84e85684b85e8488668400000000")) {
		t.Errorf("cfList = %x", ja.cfList)
	}

	b := mustHex("20a00f434b1fa56c0d5d66955c9449ba08")
	if n := testing.AllocsPerRun(10, func() {
		copy(b, joinAcceptFrame)
		decodeJoinAccept(b, k, &ja)
	}); n != 0 {
		t.Errorf("allocs = %v, want 0", n)
	}
}

var joinAcceptFrame = mustHex("20a00f434b1fa56c0d5d66955c9449ba08")

func TestDecodeJoinAcceptErrors(t *testing.T) {
	k := testKey(t, testAppKey)
	var ja joinAccept
	for _, tt := range []struct {
		name  string
		frame string
		err   error
	}{
		{"short", "20a00f434b1fa56c0d5d66955c9449ba", ErrInvalidPacketLength},
		{"mtype", "40a00f434b1fa56c0d5d66955c9449ba08", ErrInvalidFrame},
		{"bad mic", "20a00f434b1fa56c0d5d66955c9449ba09", ErrInvalidMic},
	} {
		if err := decodeJoinAccept(mustHex(tt.frame), k, &ja); err != tt.err {
			t.Errorf("%s: error = %v, want %v", tt.name, err, tt.err)
		}
	}
}
