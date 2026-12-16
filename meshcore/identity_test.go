package meshcore

import (
	"bytes"
	stded25519 "crypto/ed25519"
	"encoding/hex"
	"testing"
)

func unhex(s string) []byte {
	b, err := hex.DecodeString(s)
	if err != nil {
		panic(err)
	}
	return b
}

// The test client key pair of LocalIdentity::validatePrivateKey in
// https://github.com/meshcore-dev/MeshCore/blob/main/src/Identity.cpp
var (
	testPriv = [PrivateKeySize]byte(unhex("7065e18fd9fabb70c1ed90dca19907de698c88b709ea146eafd93d9b830c7b60" +
		"c4681193c79bbc39945ba8064104bb618f8fd7a84a0af6f57033d6e8ddcd6471"))
	testPub = unhex("1ec77175b0918ed206f9ae04ec136d6d5d4315bb26305427f645b492e9350c10")
)

func TestIdentityMeshCore(t *testing.T) {
	var id identity
	if err := id.init(&testPriv); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(id.pub[:], testPub) {
		t.Errorf("public key %x, want %x", id.pub, testPub)
	}
	var sig [SignatureSize]byte
	if err := id.sign(&sig, []byte("advert")); err != nil {
		t.Fatal(err)
	}
	if !stded25519.Verify(testPub, []byte("advert"), sig[:]) {
		t.Error("crypto/ed25519 rejected the signature")
	}
	if !id.verify(testPub, []byte("advert"), sig[:]) {
		t.Error("rejected own signature")
	}
	sig[0] ^= 1
	if id.verify(testPub, []byte("advert"), sig[:]) {
		t.Error("accepted a forged signature")
	}
}

func TestNewPrivateKey(t *testing.T) {
	var seed [SeedSize]byte
	for i := range seed {
		seed[i] = byte(i)
	}
	key := NewPrivateKey(&seed)
	var id identity
	if err := id.init(&key); err != nil {
		t.Fatal(err)
	}
	want := stded25519.NewKeyFromSeed(seed[:]).Public().(stded25519.PublicKey)
	if !bytes.Equal(id.pub[:], want) {
		t.Errorf("public key %x, want %x", id.pub, want)
	}
}

func TestShared(t *testing.T) {
	var a, b identity
	seed := [SeedSize]byte{1}
	key := NewPrivateKey(&seed)
	if err := a.init(&testPriv); err != nil {
		t.Fatal(err)
	}
	if err := b.init(&key); err != nil {
		t.Fatal(err)
	}
	var ab, ba [secretLen]byte
	if err := a.shared(&ab, b.pub[:]); err != nil {
		t.Fatal(err)
	}
	if err := b.shared(&ba, a.pub[:]); err != nil {
		t.Fatal(err)
	}
	if ab != ba {
		t.Errorf("secrets differ: %x and %x", ab, ba)
	}
	if a.shared(&ab, b.pub[:31]) == nil {
		t.Error("accepted a short key")
	}
}

func TestValidKey(t *testing.T) {
	if validKey([]byte{0}) || validKey([]byte{0xff}) || !validKey(testPub) {
		t.Error("wrong")
	}
}

// TestIdentityDecoder checks a key pair from the README of
// https://github.com/michaelhart/meshcore-decoder
func TestIdentityDecoder(t *testing.T) {
	var id identity
	key := [PrivateKeySize]byte(unhex("18469d6140447f77de13cd8d761e605431f52269fbff43b0925752ed9e674543" +
		"5dc6a86d2568af8b70d3365db3f88234760c8ecc645ce469829bc45b65f1d5d5"))
	if err := id.init(&key); err != nil {
		t.Fatal(err)
	}
	if want := unhex("4852b69364572b52efa1b6bb3e6d0abed4f389a1cbfbb60a9bba2cce649caf0e"); !bytes.Equal(id.pub[:], want) {
		t.Errorf("public key %x, want %x", id.pub, want)
	}
}

func TestGenerateKey(t *testing.T) {
	a, err := GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := GenerateKey(nil)
	if a == b {
		t.Error("same key twice")
	}
	var id identity
	if err := id.init(&a); err != nil || !validKey(id.pub[:]) {
		t.Errorf("%v %x", err, id.pub)
	}
	defer func(f func([]byte) (int, error)) { randRead = f }(randRead)
	randRead = func([]byte) (int, error) { return 0, ErrRandom }
	// A reader that gives the same seed gives the same key.
	k1, _ := GenerateKey(bytes.NewReader(make([]byte, SeedSize)))
	k2, _ := GenerateKey(bytes.NewReader(make([]byte, SeedSize)))
	if k1 != k2 {
		t.Error("reader seed ignored")
	}
	if _, err := GenerateKey(bytes.NewReader(nil)); err != ErrRandom {
		t.Errorf("got %v", err)
	}
	if _, err := GenerateKey(nil); err != ErrRandom {
		t.Errorf("got %v", err)
	}
	if _, err := New(&fakeRadio{}, Config{}); err != ErrRandom {
		t.Errorf("New got %v", err)
	}
}
