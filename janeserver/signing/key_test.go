// SPDX-FileCopyrightText: (C) 2026 Ian Oliver
// SPDX-License-Identifier: BSD-3-Clause-Clear

package signing

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"testing"
)

// A key from LoadKey signs and Verify checks it; the footer key is not touched.
func TestLoadKeySignVerify(t *testing.T) {
	k, err := LoadKey("", "test", "test: keyfile:")
	if err != nil {
		t.Fatal(err)
	}
	if k.Alg() != "ML-DSA-65" || k.Kid() == "" || k.Status().Source != "ephemeral" {
		t.Fatalf("key: alg %v kid %v status %+v", k.Alg(), k.Kid(), k.Status())
	}
	msg := []byte("header.payload")
	sig, err := k.Sign(msg)
	if err != nil {
		t.Fatal(err)
	}
	if err := Verify(k.Public(), k.Alg(), msg, sig); err != nil {
		t.Fatalf("verify: %v", err)
	}
	if err := Verify(k.Public(), k.Alg(), []byte("header.payloaD"), sig); err == nil {
		t.Fatalf("a changed message verified")
	}
	if err := Verify(k.Public(), "ES256", msg, sig); err == nil {
		t.Fatalf("a wrong alg was accepted")
	}
}

// Verify checks raw r||s ECDSA signatures as sign makes them.
func TestVerifyECDSA(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	alg, _, err := algorithmFor(key.Public())
	if err != nil {
		t.Fatal(err)
	}
	s := &signerState{signer: key, alg: alg}
	msg := []byte("abc")
	sig, err := s.sign(msg)
	if err != nil {
		t.Fatal(err)
	}
	if err := Verify(key.Public(), "ES384", msg, sig); err != nil {
		t.Fatalf("verify: %v", err)
	}
	if err := Verify(key.Public(), "ES384", msg, sig[:len(sig)-1]); err == nil {
		t.Fatalf("a short signature verified")
	}
}
