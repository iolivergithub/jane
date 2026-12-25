// SPDX-FileCopyrightText: (C) 2026 Ian Oliver
// SPDX-License-Identifier: BSD-3-Clause-Clear

package signing

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/mldsa"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// --- canonicalisation ---

func TestCanonicaliseSortsAndIsStable(t *testing.T) {
	v := map[string]any{"b": 1, "a": []any{true, nil, "x"}, "c": map[string]any{"z": 1.5, "y": "q"}}
	want := `{"a":[true,null,"x"],"b":1,"c":{"y":"q","z":1.5}}`
	for i := 0; i < 50; i++ { // map iteration order is random; output must not be
		got, err := Canonicalise(v)
		if err != nil || string(got) != want {
			t.Fatalf("got %s (%v), want %s", got, err, want)
		}
	}
}

func TestCanonicaliseIntegersExact(t *testing.T) {
	// int64 nanosecond timestamps are > 2^53 and must not be rounded
	got, _ := Canonicalise(map[string]any{"t": int64(1760344800123456789)})
	if string(got) != `{"t":1760344800123456789}` {
		t.Fatalf("got %s", got)
	}
}

func TestCanonicaliseRFC8785Numbers(t *testing.T) {
	// values from RFC 8785 appendix B
	cases := map[float64]string{
		1e21: "1e+21", 1e-7: "1e-7", 0.000001: "0.000001", 333333333.3333333: "333333333.3333333",
		1e23: "1e+23", 4.50: "4.5", 2e-3: "0.002", 0.000033: "0.000033", -1.5: "-1.5",
		5e-324: "5e-324", 1.7976931348623157e308: "1.7976931348623157e+308",
	}
	for f, want := range cases {
		if got := formatES6(f); got != want {
			t.Errorf("formatES6(%v) = %s, want %s", f, got, want)
		}
	}
}

func TestCanonicaliseStrings(t *testing.T) {
	got, _ := Canonicalise("\u20ac$\u000f\nA'B\"\\\\\"/<>&")
	if string(got) != `"€$\u000f\nA'B\"\\\\\"/<>&"` {
		t.Fatalf("got %s", got)
	}
}

func TestCanonicaliseKeyOrderUTF16(t *testing.T) {
	// RFC 8785 section 3.2.3 example: sorted by UTF-16 code units, not UTF-8 bytes
	v := map[string]any{"\u20ac": 1, "\r": 2, "\U0001F600": 3, "1": 4, "\u0080": 5, "\u00f6": 6, "\ufb33": 7}
	got, _ := Canonicalise(v)
	want := "{\"\\r\":2,\"1\":4,\"\u0080\":5,\"\u00f6\":6,\"\u20ac\":1,\"\U0001F600\":3,\"\ufb33\":7}"
	if string(got) != want {
		t.Fatalf("got %s want %s", got, want)
	}
}

// --- signing ---

// verify recomputes the signed bytes from a footer and checks the signature.
func verify(t *testing.T, pub crypto.PublicKey, v any, f Footer) {
	t.Helper()
	canonical, _ := Canonicalise(v)
	d := sha256.Sum256(canonical)
	if string(d[:]) != string(f.Hash) {
		t.Fatalf("hash mismatch")
	}
	kid, _ := KeyID(pub)
	if kid != f.Kid || !strings.HasPrefix(kid, "sha256:") {
		t.Fatalf("kid %v, want %v", f.Kid, kid)
	}
	tbs, _ := Canonicalise(map[string]any{"alg": f.Alg, "hash": f.Hash, "kid": f.Kid})
	switch k := pub.(type) {
	case *rsa.PublicKey:
		h := sha256.Sum256(tbs)
		if err := rsa.VerifyPSS(k, crypto.SHA256, h[:], f.Signature, &rsa.PSSOptions{SaltLength: rsa.PSSSaltLengthEqualsHash}); err != nil {
			t.Fatalf("RSA verify: %v", err)
		}
	case *ecdsa.PublicKey:
		h := sha256.Sum256(tbs)
		r := new(big.Int).SetBytes(f.Signature[:32])
		s := new(big.Int).SetBytes(f.Signature[32:])
		if len(f.Signature) != 64 || !ecdsa.Verify(k, h[:], r, s) {
			t.Fatalf("ECDSA verify failed")
		}
	case ed25519.PublicKey:
		if !ed25519.Verify(k, tbs, f.Signature) {
			t.Fatalf("Ed25519 verify failed")
		}
	case *mldsa.PublicKey:
		if len(f.Signature) != k.Parameters().SignatureSize() {
			t.Fatalf("ML-DSA signature is %d bytes, want %d", len(f.Signature), k.Parameters().SignatureSize())
		}
		if err := mldsa.Verify(k, tbs, f.Signature, nil); err != nil {
			t.Fatalf("ML-DSA verify: %v", err)
		}
	default:
		t.Fatalf("verify: no case for %T", pub)
	}
}

func withKey(t *testing.T, key crypto.Signer, alg string) {
	t.Helper()
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "k.pem")
	if err := os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), 0600); err != nil {
		t.Fatal(err)
	}

	s, err := load(path)
	if err != nil {
		t.Fatal(err)
	}
	signAndVerify(t, s, key.Public(), alg)
}

// signAndVerify installs s as the signing key, signs a payload with HashAndSign and checks the
// footer against pub.
func signAndVerify(t *testing.T, s *signerState, pub crypto.PublicKey, alg string) {
	t.Helper()
	once.Do(func() {})      // consume the once so HashAndSign does not re-initialise
	state, initErr = s, nil // and install the test key

	payload := map[string]any{"body": map[string]any{"pcr": "abc", "n": 3}, "t": int64(1760344800123456789)}
	f, err := HashAndSign(payload)
	if err != nil {
		t.Fatal(err)
	}
	if f.Alg != alg {
		t.Fatalf("alg %v want %v", f.Alg, alg)
	}
	verify(t, pub, payload, f)

	// tampering with the payload must change the hash
	payload["t"] = int64(1760344800123456788)
	f2, _ := HashAndSign(payload)
	if string(f2.Hash) == string(f.Hash) {
		t.Fatalf("hash unchanged after tampering")
	}
}

func TestSignRSA(t *testing.T) {
	k, _ := rsa.GenerateKey(rand.Reader, 2048)
	withKey(t, k, "PS256")
}

func TestSignECDSA(t *testing.T) {
	k, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	withKey(t, k, "ES256")
}

func TestSignEd25519(t *testing.T) {
	_, k, _ := ed25519.GenerateKey(rand.Reader)
	withKey(t, k, "EdDSA")
}

func TestSignMLDSA(t *testing.T) {
	for _, p := range []mldsa.Parameters{mldsa.MLDSA44(), mldsa.MLDSA65(), mldsa.MLDSA87()} {
		k, err := mldsa.GenerateKey(p)
		if err != nil {
			t.Fatal(err)
		}
		withKey(t, k, p.String())
	}
}

// Real keys made by OpenSSL 3.5.4, in testdata/ (#169; test-only, public, they sign nothing):
// mldsa65-both.pem is an ML-DSA-65 key in OpenSSL's default form (seed and expanded key),
// mldsa65-seed.pem the same key converted to the seed-only form with the command in
// docs/signing.md, mldsa65-pub.pem its public key as OpenSSL writes it. opensslMLDSA65Kid is
// the key ID computed by OpenSSL: openssl pkey -in mldsa65-pub.pem -pubin -outform DER | sha256sum
const opensslMLDSA65Kid = "sha256:702635487fb748209756ddbd614c0ab348abfb7b2afa21e5b8e0e6e3d242c25a"

// OpenSSL's default form is refused, and Go's error, which Jane passes on, says how to convert.
func TestOpenSSLMLDSAKeyDefaultFormRefused(t *testing.T) {
	_, err := load(filepath.Join("testdata", "mldsa65-both.pem"))
	if err == nil || !strings.Contains(err.Error(), "seed-only") {
		t.Fatalf("expected the seed-only hint, got %v", err)
	}
}

// The converted key loads, has the key ID OpenSSL computes for its public key, and its footers
// verify with the public key as OpenSSL wrote it.
func TestOpenSSLMLDSAKeySeedOnly(t *testing.T) {
	s, err := load(filepath.Join("testdata", "mldsa65-seed.pem"))
	if err != nil {
		t.Fatalf("seed-only key from OpenSSL: %v", err)
	}
	if s.status.KeyType != "ML-DSA-65" || s.alg.name != "ML-DSA-65" || !s.status.PQ || s.status.Kid != opensslMLDSA65Kid {
		t.Fatalf("status %+v, alg %v; want ML-DSA-65, quantum-resistant, kid %v", s.status, s.alg.name, opensslMLDSA65Kid)
	}

	data, err := os.ReadFile(filepath.Join("testdata", "mldsa65-pub.pem"))
	if err != nil {
		t.Fatal(err)
	}
	block, _ := pem.Decode(data)
	if block == nil || block.Type != "PUBLIC KEY" {
		t.Fatal("no public key in testdata/mldsa65-pub.pem")
	}
	pub, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		t.Fatalf("OpenSSL public key: %v", err)
	}
	if kid, err := KeyID(pub); err != nil || kid != opensslMLDSA65Kid {
		t.Fatalf("kid of OpenSSL's public key %v (%v), want %v", kid, err, opensslMLDSA65Kid)
	}
	signAndVerify(t, s, pub, "ML-DSA-65")
}

func TestKidIsDeterministic(t *testing.T) {
	k, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	a, _ := KeyID(k.Public())
	b, _ := KeyID(&k.PublicKey)
	if a != b || len(a) != len("sha256:")+64 {
		t.Fatalf("kid %v / %v", a, b)
	}
}

func TestEphemeral(t *testing.T) {
	s, err := load("")
	if err != nil || s.status.Source != "ephemeral" || s.alg.name != "ML-DSA-65" || !s.status.PQ || s.status.KeyType != "ML-DSA-65" {
		t.Fatalf("%v %+v", err, s)
	}
}

func TestBadKeyFile(t *testing.T) {
	if _, err := load("/nonexistent/key.pem"); err == nil {
		t.Fatal("expected error")
	}
}
