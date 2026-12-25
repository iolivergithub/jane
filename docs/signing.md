<!--
SPDX-FileCopyrightText: (C) 2026 Ian Oliver
SPDX-License-Identifier: BSD-3-Clause-Clear
-->

# Signing

Jane signs every claim, result and session it stores, so that tampering with them later can be detected. The signature goes in the item's **footer**:

| Field | Meaning |
|---|---|
| `hash` | SHA-256 of the item's canonical JSON (the claim's bodytype, header and body; the result's fields; the session's fields) |
| `alg` | the signature algorithm, as a JOSE name: `ML-DSA-44`/`ML-DSA-65`/`ML-DSA-87` (ML-DSA), `PS256` (RSA), `ES256`/`ES384`/`ES512` (ECDSA), `EdDSA` (Ed25519) |
| `kid` | the key ID: `sha256:` and the hex SHA-256 of the public key (PKIX DER) |
| `signature` | the signature over the canonical JSON of `{"alg", "hash", "kid"}`, so neither the algorithm nor the key ID can be swapped |

Canonical JSON follows RFC 8785 (JCS), except that integers are written exactly as they are: Jane's timestamps are nanoseconds and would lose precision as IEEE doubles. ECDSA signatures are raw `r||s`, as in JOSE. ML-DSA is pure ML-DSA (FIPS 204) over the signed bytes themselves, with the empty context, as in JOSE (draft-ietf-cose-dilithium); a signature is 2420, 3309 or 4627 bytes for ML-DSA-44, -65 and -87.

## The key

Set `signing: keyfile:` in `config.yaml` to a PEM private key (PKCS#8, PKCS#1 or SEC1; ML-DSA-44/65/87, RSA, ECDSA P-256/384/521 or Ed25519), readable by group `jane` (see [Hardening](hardening.md#6-the-footer-signing-key)). Without it Jane generates an ephemeral ML-DSA-65 key at each start and warns: footers signed with it cannot be verified once Jane stops.

**ML-DSA is the only quantum-resistant choice and is recommended** (#163). The other key types still work, with a warning at start-up and on the home page. Make an ML-DSA key with OpenSSL 3.5 or later:

```bash
openssl genpkey -algorithm ML-DSA-65 -provparam ml-dsa.output_formats=seed-only -out signing.key
```

With OpenSSL older than 3.5, which cannot make ML-DSA keys, use **ECDSA P-384** as the fallback (#172): `openssl genpkey -algorithm EC -pkeyopt ec_paramgen_curve:P-384 -out signing.key` (`alg` `ES384`; not quantum-resistant — replace it with ML-DSA when you can).

Jane (Go) reads only the seed-only PKCS#8 form of ML-DSA keys. OpenSSL's default form holds both the seed and the expanded key and is refused at start-up with a message saying so; convert such a key with `openssl pkey -in old.key -provparam ml-dsa.output_formats=seed-only -out signing.key`. Changing the key changes the `kid`; footers already stored keep their old `alg` and `kid` and are not re-signed.

If a footer cannot be signed, the item is still stored, with an empty footer, and the error goes to Jane's log against the item (#160): `C` `sign/FAILED` for a claim, `R` `sign/FAILED` for a result, `S` `close/SIGNFAILED` for a session.

The Web UI home page's **Signing** tab shows the key in use: source, type, algorithm, whether it is quantum-resistant, and key ID. For the other algorithms Jane uses, and what is and is not quantum-resistant, see [Cryptography](cryptography.md).

## The EAT token key

The [EAT service](eat.md) (since 1.7.3) signs attestation result tokens, which are JWTs, not footers. It uses **its own key**, `eat: signingkey:`, never the footer key, so the two can be rotated and protected separately. The key types, the `alg` names and the `kid` are the same as for footers, and so is the fallback: without a key file Jane makes an ephemeral ML-DSA-65 key at each start, with a warning. Unlike footers, tokens *are* verified, by `/ear/verify`, and the public key is published at `/.well-known/jwks.json`. See [Hardening](hardening.md#6-the-footer-signing-key) for making the key.

## Verifying

Jane signs but does not verify footers; there is no verifier yet (EAT tokens are the exception, above). Keeping the public key and its key ID where a verifier can find them is up to you. A verifier must hash the item as stored (the canonical JSON of the stored fields), not a re-encoding by a different version of Jane, since fields have been added and removed between versions.

Jane contains code to sign with a PKCS#11 device (tested with a YubiHSM), but it is not used yet; other key sources are issue #42.
