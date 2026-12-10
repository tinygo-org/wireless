package mle

import (
	"bytes"
	"encoding/hex"
	"testing"

	"tinygo.org/x/wireless/ieee802154"
)

// The key derivation vector from the Thread specification, which Wireshark
// and OpenThread also use.
func TestKeys(t *testing.T) {
	nk := [16]byte{0x00, 0x11, 0x22, 0x33, 0x44, 0x55, 0x66, 0x77, 0x88, 0x99, 0xaa, 0xbb, 0xcc, 0xdd, 0xee, 0xff}
	mleKey, macKey := Keys(&nk, 0)
	if hex.EncodeToString(mleKey[:]) != "5445f4158fd75912175809f8b57a66a4" {
		t.Errorf("MLE key %x", mleKey)
	}
	if hex.EncodeToString(macKey[:]) != "de89c53af382b421e0fde5a9bae3bef0" {
		t.Errorf("MAC key %x", macKey)
	}
	if KeyIndex(0) != 1 || KeyIndex(0x7f) != 0x80 || KeyIndex(0x80) != 1 {
		t.Error("key index")
	}
}

func TestTLV(t *testing.T) {
	var b []byte
	b = AppendTLV(b, TLVMode, ModeRxOnWhenIdle)
	b = AppendU16(b, TLVSourceAddress, 0x4400)
	b = AppendU32(b, TLVTimeout, 240)
	ld := LeaderData{PartitionID: 0x01020304, Weighting: 64, DataVersion: 5, StableDataVersion: 6, LeaderRouterID: 17}
	b = ld.Append(b)
	if hex.EncodeToString(b) != "010108000244000204000000f00b080102030440050611" {
		t.Fatalf("TLVs %x", b)
	}
	if v, ok := FindU16(b, TLVSourceAddress); !ok || v != 0x4400 {
		t.Error("source address")
	}
	if v, ok := FindU32(b, TLVTimeout); !ok || v != 240 {
		t.Error("timeout")
	}
	v, ok := Find(b, TLVLeaderData)
	if got, ok2 := DecodeLeaderData(v); !ok || !ok2 || got != ld {
		t.Errorf("leader data %+v", got)
	}
	if _, ok := Find(b, TLVChallenge); ok {
		t.Error("found a missing TLV")
	}
	if _, ok := FindU16(b, TLVMode); ok {
		t.Error("short TLV as 16 bits")
	}
	if _, ok := FindU32(b[:len(b)-1], TLVLeaderData); ok {
		t.Error("truncated TLV found")
	}
	if _, ok := DecodeLeaderData(v[:7]); ok {
		t.Error("short leader data")
	}
}

func TestSealOpen(t *testing.T) {
	nk := [16]byte{1, 2, 3}
	mleKey, _ := Keys(&nk, 3)
	blk := ieee802154.NewSoftBlock(&mleKey)
	src := [16]byte{0xfe, 0x80, 8: 0x13, 15: 1}
	dst := [16]byte{0xff, 0x02, 15: 2}
	const ext = 0x1122334455667788

	h := Header{FrameCounter: 9, KeySeq: 3}
	msg := h.AppendHeader(make([]byte, 0, 64))
	if hex.EncodeToString(msg) != "0015090000000000000304" {
		t.Fatalf("header %x", msg)
	}
	msg = append(msg, byte(CmdParentRequest))
	msg = AppendTLV(msg, TLVMode, ModeRxOnWhenIdle)
	plain := append([]byte(nil), msg...)
	out, err := Seal(blk, msg, &src, &dst, ext)
	if err != nil || len(out) != len(plain)+MICLen {
		t.Fatal(err)
	}
	if bytes.Equal(out[HeaderLen:len(plain)], plain[HeaderLen:]) {
		t.Fatal("not encrypted")
	}
	got, err := DecodeHeader(out)
	if err != nil || got != h {
		t.Fatalf("header %+v %v", got, err)
	}
	sealed := append([]byte(nil), out...)
	cmd, tlvs, err := Open(blk, out, &src, &dst, ext)
	if err != nil || cmd != CmdParentRequest || !bytes.Equal(tlvs, plain[HeaderLen+1:]) {
		t.Fatalf("open %d %x %v", cmd, tlvs, err)
	}

	for _, change := range []func(m []byte, s, d *[16]byte) uint64{
		func(m []byte, s, d *[16]byte) uint64 { s[15] ^= 1; return ext },
		func(m []byte, s, d *[16]byte) uint64 { d[15] ^= 1; return ext },
		func(m []byte, s, d *[16]byte) uint64 { m[3] ^= 1; return ext },
		func(m []byte, s, d *[16]byte) uint64 { return ext + 1 },
	} {
		m := append([]byte(nil), sealed...)
		s, d := src, dst
		e := change(m, &s, &d)
		if _, _, err := Open(blk, m, &s, &d, e); err != ErrSecurity {
			t.Fatalf("changed message got %v", err)
		}
	}

	if _, err := Seal(blk, plain[:len(plain):len(plain)], &src, &dst, ext); err != ErrShort {
		t.Fatalf("no room for MIC got %v", err)
	}
	if _, err := DecodeHeader([]byte{SuiteNone, 0, 0}); err != ErrInvalid {
		t.Fatalf("unsecured header got %v", err)
	}
	if _, _, err := Open(blk, []byte{SuiteSecured, 0x15}, &src, &dst, ext); err != ErrInvalid {
		t.Fatalf("short message got %v", err)
	}
}
