// SPDX-FileCopyrightText: (C) 2026 Ian Oliver
// SPDX-License-Identifier: BSD-3-Clause-Clear

package eat

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/mldsa"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/base64"
	"fmt"
	"math/big"
)

// b64 is base64url without padding, as JOSE uses everywhere.
var b64 = base64.RawURLEncoding

// publicJWK is the JSON Web Key (RFC 7517) of a public key: RSA, EC (RFC 7518), Ed25519 (OKP,
// RFC 8037) or ML-DSA (AKP, draft-ietf-cose-dilithium). It is used for the token key in the
// JWKS and for an element's AK in a token's cnf claim.
func publicJWK(pub crypto.PublicKey) (map[string]any, error) {
	switch k := pub.(type) {
	case *rsa.PublicKey:
		return map[string]any{
			"kty": "RSA",
			"n":   b64.EncodeToString(k.N.Bytes()),
			"e":   b64.EncodeToString(big.NewInt(int64(k.E)).Bytes()),
		}, nil
	case *ecdsa.PublicKey:
		size := (k.Curve.Params().BitSize + 7) / 8
		x, y := make([]byte, size), make([]byte, size)
		k.X.FillBytes(x)
		k.Y.FillBytes(y)
		return map[string]any{
			"kty": "EC",
			"crv": k.Curve.Params().Name, // P-256, P-384, P-521
			"x":   b64.EncodeToString(x),
			"y":   b64.EncodeToString(y),
		}, nil
	case ed25519.PublicKey:
		return map[string]any{
			"kty": "OKP",
			"crv": "Ed25519",
			"x":   b64.EncodeToString(k),
		}, nil
	case *mldsa.PublicKey:
		raw, err := rawPublicKey(k)
		if err != nil {
			return nil, err
		}
		return map[string]any{
			"kty": "AKP",
			"alg": k.Parameters().String(), // ML-DSA-44, ML-DSA-65 or ML-DSA-87
			"pub": b64.EncodeToString(raw),
		}, nil
	}
	return nil, fmt.Errorf("no JWK form for key type %T", pub)
}

// rawPublicKey is the public key as carried in its SubjectPublicKeyInfo (for ML-DSA, the
// encoded public key of FIPS 204).
func rawPublicKey(pub crypto.PublicKey) ([]byte, error) {
	der, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		return nil, err
	}
	var spki struct {
		Algorithm pkix.AlgorithmIdentifier
		PublicKey asn1.BitString
	}
	if rest, err := asn1.Unmarshal(der, &spki); err != nil || len(rest) != 0 {
		return nil, fmt.Errorf("cannot read the public key's SubjectPublicKeyInfo")
	}
	return spki.PublicKey.Bytes, nil
}
