<!--
SPDX-FileCopyrightText: (C) 2026 Ian Oliver
SPDX-License-Identifier: BSD-3-Clause-Clear
-->

# Cryptography

This page lists every cryptographic algorithm Jane, tarzan, jp and the other tools use, what each is used for, and where Jane stands on post-quantum cryptography (PQC). It describes 1.7.1.

- [Post-quantum statement](#post-quantum-statement)
- [Key sizes and NIST IR 8547](#key-sizes-and-nist-ir-8547)
- [Temporary example keys](#temporary-example-keys)
- [Requirements](#requirements)
- [janeserver](#janeserver)
- [tarzan](#tarzan)
- [jp](#jp)
- [jp_extract and jane-forensics](#jp_extract-and-jane-forensics)
- [addjaneuser](#addjaneuser)
- [Connections](#connections)
- [Summary by algorithm](#summary-by-algorithm)
- [What is not yet quantum-resistant, and why](#what-is-not-yet-quantum-resistant-and-why)

## Post-quantum statement

Since 1.7.0 (#163), Jane can protect what it produces itself with post-quantum algorithms:

- **Signatures Jane makes are quantum-resistant when its key is ML-DSA.** The footers on claims, results and sessions are signed with ML-DSA-44, -65 or -87 (FIPS 204) when `signing: keyfile:` names an ML-DSA key, and the key Jane makes for itself when none is configured is ML-DSA-65. The same holds for the EAT service's attestation result tokens and their own key (`eat: signingkey:`). RSA, ECDSA and Ed25519 keys are still accepted, with a warning at start-up and on the Web UI home page. See [Signing](signing.md).
- **Jane's HTTPS is protected against "harvest now, decrypt later".** The Web UI, REST API and EAT service accept TLS 1.3 only, so every connection can use Go's hybrid post-quantum key exchange X25519MLKEM768 (ML-KEM-768, FIPS 203, combined with X25519). Clients that support it (jp, jane-forensics, current browsers) use it.
- **Hashes and password hashing need no change.** SHA-256 and larger, SHAKE and Argon2id keep an adequate margin against known quantum attacks.

Jane cannot make the evidence it verifies quantum-resistant:

- **TPM quotes, GetTime results and the TPM's keys are classical.** The TPM signs with its attestation key (RSA-2048 as jp provisions it) and the EK is RSA or ECC. Jane only checks what the TPM produces; it does not choose how the TPM signs. TPM 2.0 Library specification 1.85 (2026) adds ML-DSA and ML-KEM to TPMs, and Jane will accept that evidence once such TPMs, and support for them in go-tpm, exist.
- **EK certificates are signed by the TPM manufacturers** with RSA or ECDSA. Jane checks them as they are; it already recognises ML-DSA-signed certificates.
- **Connections to MongoDB and Mosquitto** use a post-quantum key exchange only if those servers support it (see [Connections](#connections)).
- **TLS certificates** (Jane's own, and those of issuer URLs) are RSA or EC; for Jane's own, ECDSA P-384 is recommended (see [Hardening](hardening.md#3-your-own-tls-key-and-certificate)). That is enough for now: a certificate only has to resist forgery at the time of the connection, and the key exchange protects recorded traffic.

So a verdict from Jane is today only as quantum-resistant as its evidence: Jane's own signature on a result can be ML-DSA, but the quote it checked is RSA. Footers made before 1.7.0, or with a classical key, stay classical; Jane does not re-sign them.

## Key sizes and NIST IR 8547

NIST IR 8547, *Transition to Post-Quantum Cryptography Standards*, final version of 27 October 2026, **deprecates every quantum-vulnerable public-key algorithm after 2030 and disallows them after 2035, at every key size**: RSA and ECDSA signatures, EdDSA, and RSA, Diffie-Hellman and ECDH key establishment. Unlike the November 2024 draft, which deprecated only 112-bit parameter sets such as RSA-2048, this includes RSA-3072, P-256, P-384 and Ed25519. "Deprecated" means the algorithm may still be used but the data owner has to examine the risk and decide; "disallowed" means it may no longer be used under NIST standards and guidelines (#173).

What this means for Jane:

- **Larger classical keys are not a migration.** Moving from RSA-2048 (about 112-bit classical strength) to RSA-3072 or P-256 (128) or P-384 (192) protects better against classical attacks but changes nothing on NIST's timeline. Only ML-DSA (signatures) and ML-KEM (key establishment) are on that path.
- **Where Jane chooses, it chooses accordingly:**

  | Key | Recommended | Fallback |
  |---|---|---|
  | Footer signing key (`signing: keyfile:`) | ML-DSA-65 (or -44/-87); the ephemeral key is ML-DSA-65 | ECDSA P-384, if OpenSSL is older than 3.5 (not quantum-resistant) |
  | EAT token signing key (`eat: signingkey:`) | ML-DSA-65 (or -44/-87); the ephemeral key is ML-DSA-65 | ECDSA P-384, if OpenSSL is older than 3.5 (not quantum-resistant) |
  | TLS key exchange (Web UI, REST, EAT) | X25519MLKEM768, offered on every connection | — |
  | TLS certificate (Web UI, REST, EAT) | ECDSA P-384 | RSA-3072 or larger |

- **Where Jane does not choose, it does not change anything.** The TPM's keys (EK and AK, mostly RSA-2048 or ECC P-256), its quote and GetTime signatures, credential activation to the EK and the manufacturers' EK certificates are what the TPMs and their makers provide. Moving them to larger keys or to ML-DSA/ML-KEM is up to the TPMs (TPM 2.0 Library 1.85), not Jane. Jane verifies RSA AKs of any size; ECC AKs and ECC EK checks remain unsupported.
- **Classical keys still work.** Jane accepts RSA, ECDSA and Ed25519 footer keys with a warning, and does not refuse any key size Go accepts; whether to keep using them until 2030/2035 is the operator's decision.

## Temporary example keys

Jane ships with **temporary example keys**, for trying HTTPS out only (#170): `REPLACE_ME.key`/`.crt` (installed in `/etc/opt/jane/` by the deb, and in the Windows zip and the Docker image) and `temporary.key`/`.crt` (source tree). They are RSA-2048, their private keys are published on GitHub, and the certificate expired on 20 June 2025. They are not part of Jane's cryptography in any real deployment: replace them before switching HTTPS on (see [Hardening](hardening.md#read-this-first)). The footer signing key is temporary in another way: without `signing: keyfile:`, Jane makes a new ML-DSA-65 key at every start.

## Requirements

| What | Needs |
|---|---|
| Building janeserver | Go 1.27 or later (`crypto/mldsa`); tarzan, jp, jp_extract and jane-forensics build with Go 1.26 or later. See [Compiling](compiling.md) |
| Making an ML-DSA signing key | OpenSSL 3.5 or later (Debian 13 has it): `openssl genpkey -algorithm ML-DSA-65 -provparam ml-dsa.output_formats=seed-only -out signing.key`. Jane reads ML-DSA keys only in the seed-only PKCS#8 form. See [Signing](signing.md#the-key) |
| HTTPS clients | TLS 1.3. Every supported browser, curl and OpenSSL 1.1.1 or later, and jp/jane-forensics have it. A post-quantum key exchange needs a client that offers X25519MLKEM768: Go 1.24 or later (jp, jane-forensics), current Chrome, Edge and Firefox, OpenSSL 3.5 or later (curl built with it) |
| Storage | an ML-DSA-65 footer signature is 3309 bytes (PS256: 256), so every claim and session is about 3 KB larger in MongoDB, and every result about 6.6 KB (its own footer plus the copy of the claim's footer it carries) |

## janeserver

| Use | Algorithm | Where in the code |
|---|---|---|
| Footer signatures on claims, results, sessions | ML-DSA-44/65/87 (pure ML-DSA, empty context; `alg` `ML-DSA-44`/`-65`/`-87`), or PS256 (RSA-PSS, SHA-256), ES256/384/512 (ECDSA P-256/384/521, raw r‖s), EdDSA (Ed25519); the key decides | `signing/signing.go` |
| Ephemeral footer key (no `signing: keyfile:`) | ML-DSA-65, new at each start | `signing/signing.go` |
| Footer hash and key ID (`kid`) | SHA-256 over canonical JSON; SHA-256 of the public key's SubjectPublicKeyInfo | `signing/` |
| EAT tokens (EAR as JWT) | JWS signed with the token key, the same algorithms and `kid` as footers; checked by `/ear/verify`; public key as a JWK Set (ML-DSA as `AKP`); token hash in the log: SHA-256 | `services/eat/`, `signing/key.go` |
| Ephemeral EAT token key (no `eat: signingkey:`) | ML-DSA-65, new at each start | `signing/key.go` |
| Quote and GetTime signature check (`tpm2_validSignature`) | RSASSA-PKCS1-v1.5 with the hash in the signature (SHA-256 from tarzan); ECC AKs are not supported | `utilities/tpm.go`, `rules/tpm2rules/signature.go` |
| PCR digest check (`tpm2_pcrDigest`) | the quote's hash algorithm, normally SHA-256 | `rules/tpm2rules/` |
| PCR banks and UEFI event log replay | SHA-1, SHA-256, SHA-384, SHA-512, as the TPM and firmware use them | `rules/tpm2rules/`, `lib/uefi` |
| EK certificate checks (`tpm2_ekCertMatchesEK` reads the certificate and compares keys; `tpm2_ekCertIssuer` also checks signatures) | X.509 signatures RSA (PKCS#1 v1.5 with SHA-1/256/384/512), ECDSA (SHA-1/256/384/512), ML-DSA-44/65/87; SHA-256 fingerprints | `rules/tpm2rules/ekcertx509.go` |
| Credential activation (`tpm2/activatecredential`) | 32-byte random secret, made into a credential for the EK by go-tpm: RSA-OAEP (RSA EK) or ECDH (ECC EK), KDFa with HMAC-SHA-256, the EK's symmetric cipher (AES-128-CFB with the TCG default template), HMAC-SHA-256; Jane keeps only the SHA-256 of the secret | `utilities/tpmcredential.go` |
| Attester nonces | `crypto/rand`; optionally expanded with SHAKE128 or SHAKE256 | protocols, `rules/chares/attesternonces.go` |
| UEFI variables over 32 bytes | SHA-256 (`sha256:<hex>`) | `lib/uefi` |
| Web UI passwords | Argon2id (m = 19456 KiB, t = 2, p = 1, 32-byte output, 16-byte salt), constant-time comparison | `auth/password.go` |
| REST API keys | SHA-256 of the key (keys are 256 random bits, so no salt or slow hash is needed) | `auth/restkeys.go` |
| Web UI login sessions | random token from `crypto/rand` in an HttpOnly, SameSite=Lax cookie (Secure over HTTPS) | `auth/` |
| HTTPS server (Web UI, REST, EAT) | TLS 1.3 only; Go's default cipher suites and key exchanges, X25519MLKEM768 first; certificate RSA or EC | `services/webui/initwebapi.go`, `services/restapi/initrestapi.go`, `services/eat/initeat.go` |
| HTTPS client (`tpm2_ekCertIssuer` issuer URLs, loading the standard intents from GitHub) | Go defaults: TLS 1.2 or 1.3, X25519MLKEM768 offered | rules, Web UI |
| Item IDs | UUID version 4 (identifiers, not secrets) | `utilities/identifiers.go` |
| Log entries | SHA-256 per entry | `logging/` |
| CDN resources in the Web UI | Subresource Integrity, SHA-384 and SHA-512 (checked by the browser) | `services/webui/templates/` |

Jane does no symmetric encryption of its own.

## tarzan

tarzan asks the TPM to do its cryptography and returns the results; it signs nothing itself.

| Use | Algorithm |
|---|---|
| Quotes and GetTime | signed by the TPM with the AK: RSASSA-PKCS1-v1.5, SHA-256 |
| PCR reads | the banks the TPM has: SHA-1, SHA-256, SHA-384, SHA-512 |
| Credential activation | done by the TPM with the EK (RSA-OAEP or ECDH, KDFa, AES-CFB, HMAC) |
| EK certificate summary (`tpm2/getcert`) | parses the X.509 certificate (RSA or ECDSA key), SHA-256 fingerprint |
| Transport | plain HTTP on port 8530, no TLS, no authentication (#58) |

Without TLS, nothing protects a claim on its way from tarzan to Jane except what the TPM signed: quotes and GetTime results carry the TPM's signature, which `tpm2_validSignature` checks; PCR reads, logs, capabilities and system information are unsigned. Firewall tarzan's port (see [Hardening](hardening.md#10-tarzan)).

## jp

| Use | Algorithm |
|---|---|
| `tpmprovision`: EK | TCG default RSA-2048 EK template (with AES-128-CFB), made by the TPM |
| `tpmprovision`: AK | RSA-2048 restricted signing key, RSASSA with SHA-256, made by the TPM |
| AK and EK public keys sent to Jane | PKIX (SubjectPublicKeyInfo) DER |
| EK certificate | read from NV, parsed as X.509 for its issuer URL |
| Talking to Jane | HTTPS (Go client: TLS 1.2 or 1.3, X25519MLKEM768 offered; Jane accepts only TLS 1.3), API key as a bearer token |

ML-DSA attestation keys need a TPM that implements TPM 2.0 Library 1.85; jp does not create them yet.

## jp_extract and jane-forensics

| Tool | Use | Algorithm |
|---|---|---|
| jp_extract | per-section integrity hashes in the file's metadata | SHA-256 |
| jp_extract | extract ID | UUID version 4 from `crypto/rand` |
| jp_extract | MongoDB connection | as Jane's (see [Connections](#connections)) |
| jane-forensics | comparing values | SHA-256 (not a security use) |
| jane-forensics | talking to Jane | HTTPS (Go client, X25519MLKEM768 offered), API key as a bearer token |

Neither tool signs its output. A jp_extract file can be signed afterwards with any tool; `openssl dgst -sign` with an ML-DSA key (OpenSSL 3.5 or later) makes the signature quantum-resistant too.

## addjaneuser

| Use | Algorithm |
|---|---|
| Passwords | Argon2id (argon2-cffi), the same parameters Jane checks |
| API keys | 32 random bytes (`secrets.token_urlsafe(32)`), stored as SHA-256 |
| MongoDB connection | as Jane's, through pymongo |

## Connections

| Connection | Encryption | Post-quantum key exchange |
|---|---|---|
| Browser → Web UI, jp/jane-forensics/curl → REST API | TLS 1.3 (with `usehttp: false`) | yes, X25519MLKEM768, if the client offers it |
| Relying parties → EAT service | TLS 1.3 (with `eat: usehttp: false`) | yes, X25519MLKEM768, if the client offers it |
| Jane → tarzan | none (plain HTTP) | no; only TPM-signed claims are protected, by a classical signature |
| Jane → issuer URLs (`tpm2_ekCertIssuer`) | TLS if `https://` | if the server supports it |
| Jane, jp_extract, addjaneuser → MongoDB | none on the same machine; TLS with `tls=true` in the connection string | if MongoDB's TLS library offers it (OpenSSL 3.5 or later) |
| Jane → Mosquitto | none: MQTT over TLS is not supported yet (#87); keep the broker on Jane's machine | no |
| Browser → Mosquitto (Live page) | `wss://` when Mosquitto's WebSocket listener has TLS | if Mosquitto's OpenSSL is 3.5 or later and the browser offers it |

To see what a connection negotiated: in Chrome or Firefox, the page's security details name the key exchange (`X25519MLKEM768`); with OpenSSL 3.5 or later, `openssl s_client -connect jane.example:8540` prints it as the negotiated group.

## Summary by algorithm

| Algorithm | Used for | Quantum-resistant |
|---|---|---|
| ML-DSA-44/65/87 | Jane's footers and EAT tokens (recommended, ephemeral default); EK certificates, if signed so | yes |
| ML-KEM-768 (in X25519MLKEM768) | TLS key exchange to the Web UI, REST API and EAT service | yes (hybrid) |
| RSA-2048 (RSASSA, PSS, OAEP) | TPM AK and EK, quote and GetTime signatures, credential activation, classical footer keys, certificates; the temporary example TLS key | no; deprecated after 2030 by NIST IR 8547 |
| ECDSA, ECDH (P-256/384/521), X25519, Ed25519 | ECC EKs, EK certificates, classical footer keys (P-384 is the recommended fallback), TLS certificates (P-384 recommended), TLS key exchange on its own | no; deprecated after 2030 by NIST IR 8547, at every size |
| SHA-256, SHA-384, SHA-512, SHAKE128/256 | footer hashes, key IDs, PCRs, event logs, API keys, fingerprints, nonces | yes, at the output sizes used |
| SHA-1 | SHA-1 PCR banks, old EK certificate signatures (accepted as the TPM or manufacturer made them) | broken classically; avoid where there is a choice |
| Argon2id | Web UI passwords | yes |
| AES-128-CFB, HMAC-SHA-256 | inside the TPM's credential protection | yes for the symmetric part; the RSA/ECC part that carries the key is not |

## What is not yet quantum-resistant, and why

| Item | Why | What changes it |
|---|---|---|
| Quote and GetTime signatures | the TPM signs with an RSA AK | TPMs implementing TPM 2.0 Library 1.85 (ML-DSA AKs), go-tpm support, then ML-DSA verification in `tpm2_validSignature` and ML-DSA AKs from jp |
| Credential activation | RSA or ECC EK | ML-KEM EKs (TPM 2.0 Library 1.85) |
| EK certificates | signed by the manufacturer | manufacturers issuing ML-DSA-signed certificates (Jane already checks them) |
| Footers made before 1.7.0 or with a classical key | signed when made, never re-signed | an ML-DSA `signing: keyfile:`; old footers would need a countersignature |
| MongoDB and Mosquitto connections | their TLS libraries, and no MQTT TLS in Jane (#87) | OpenSSL 3.5 or later on those servers; #87 |
| Jane's TLS certificates | browsers do not accept ML-DSA certificates yet | not needed for confidentiality; revisit when browsers support them |
