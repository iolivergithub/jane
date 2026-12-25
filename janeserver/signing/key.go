// SPDX-FileCopyrightText: (C) 2026 Ian Oliver
// SPDX-License-Identifier: BSD-3-Clause-Clear

package signing

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/mldsa"
	"crypto/rsa"
	"fmt"
	"math/big"
)

// Key is a signing key other than the footer key, e.g. the EAT service's token signing key
// (services/eat). It is loaded and used in exactly the same way as the footer key (same key
// types, alg names and kid), but is kept apart from it: LoadKey never touches the footer key.
type Key struct {
	s *signerState
}

// LoadKey loads a signing key from a PEM file, as Initialise does for the footer key; if keyfile
// is empty an ephemeral ML-DSA-65 key is generated, with a warning. what names the key in the
// start-up messages (e.g. "EAT token") and configKey the configuration entry (e.g. "eat: signingkey:").
func LoadKey(keyfile, what, configKey string) (*Key, error) {
	s, err := loadFor(keyfile, purpose{what, configKey, what + "s"})
	if err != nil {
		return nil, err
	}
	return &Key{s}, nil
}

// Sign signs message with the key, using Alg: the signature is in the JOSE form (ECDSA as raw r||s).
func (k *Key) Sign(message []byte) ([]byte, error) {
	return k.s.sign(message)
}

// Alg is the JOSE algorithm name, e.g. ML-DSA-65, PS256, ES384, EdDSA.
func (k *Key) Alg() string { return k.s.alg.name }

// Kid is "sha256:" + the hex SHA-256 of the PKIX encoding of the public key (see KeyID).
func (k *Key) Kid() string { return k.s.status.Kid }

// Public is the public key.
func (k *Key) Public() crypto.PublicKey { return k.s.signer.Public() }

// Status describes the key, as CurrentStatus does for the footer key.
func (k *Key) Status() Status { return k.s.status }

// Verify checks a signature made by Sign (or by the footer key) over message with pub, for the
// JOSE algorithm alg. The algorithm must be the one that belongs to pub's key type.
func Verify(pub crypto.PublicKey, alg string, message, sig []byte) error {
	want, _, err := algorithmFor(pub)
	if err != nil {
		return err
	}
	if want.name != alg {
		return fmt.Errorf("algorithm %v does not match the key (%v)", alg, want.name)
	}

	digest := message
	if want.prehash != 0 {
		h := want.prehash.New()
		h.Write(message)
		digest = h.Sum(nil)
	}

	switch k := pub.(type) {
	case *mldsa.PublicKey:
		return mldsa.Verify(k, message, sig, nil)
	case *rsa.PublicKey:
		return rsa.VerifyPSS(k, want.prehash, digest, sig, &rsa.PSSOptions{SaltLength: rsa.PSSSaltLengthEqualsHash})
	case *ecdsa.PublicKey:
		if len(sig) != 2*want.ecSize {
			return fmt.Errorf("ECDSA signature is %d bytes, want %d", len(sig), 2*want.ecSize)
		}
		r := new(big.Int).SetBytes(sig[:want.ecSize])
		s := new(big.Int).SetBytes(sig[want.ecSize:])
		if !ecdsa.Verify(k, digest, r, s) {
			return fmt.Errorf("ECDSA signature does not verify")
		}
		return nil
	case ed25519.PublicKey:
		if !ed25519.Verify(k, message, sig) {
			return fmt.Errorf("Ed25519 signature does not verify")
		}
		return nil
	}
	return fmt.Errorf("unsupported key type %T", pub)
}
