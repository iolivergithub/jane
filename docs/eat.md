<!--
SPDX-FileCopyrightText: (C) 2026 Ian Oliver
SPDX-License-Identifier: BSD-3-Clause-Clear
-->

# The EAT service: attestation result tokens

*Since 1.7.3.*

The EAT service issues **signed, time-limited tokens** saying what Jane found in a closed attestation session. A relying party that receives such a token can check it on its own, with Jane's published public key, instead of asking Jane again. In IETF RATS terms (RFC 9334) this is the **passport model**.

The tokens are **EAT Attestation Results (EAR)**, `draft-ietf-rats-ear-04`, as a JWT (JWS compact serialisation). The design is in the project document *designs/eat-service.md*.

**No trust decisions.** Jane makes no decisions about whether a system is trustworthy, and neither does the EAT service, for now. Every token carries the AR4SI trustworthiness tier **`none`** ("no claim is made") for every element, and the results as they are. What the results mean for trust is the relying party's decision. If trust decisions are ever added, they will live in this service, not in Jane's core.

## Where it sits

The EAT service is a fourth front end, next to the REST API, the Web UI and x3270, on its own port (8550 in the examples). It runs inside janeserver like the others, shares no handlers with them, only **reads** from Jane's core, and writes log entries. Because it has its own port, it can be opened to relying parties while the REST API (which can change things) stays on the management network.

It starts only if `config.yaml` has an `eat:` section with a `port:`; `--startEAT=false` keeps it off even then. The packaged `config.yaml` (deb, Windows zip, container image) has the section, so a new installation runs the service on **port 8550 over plain HTTP, without an API key and with an ephemeral token key**, like the other front ends before [Hardening](hardening.md). To switch it off, delete the section (or its `port:`), or start Jane with `--startEAT=false`. An installation upgraded from before 1.7.3 keeps its own `config.yaml` and has no EAT service until the section is added.

```yaml
eat:
  port: 8550
  crt: /etc/opt/jane/jane.crt       # TLS, as for rest: and web:
  key: /etc/opt/jane/jane.key
  usehttp: false
  listenon: 0.0.0.0
  signingkey: /etc/opt/jane/eat.key # the token signing key
  defaultttl: 900                   # seconds, when the request gives no ttl
  maxttl: 3600                      # seconds, the longest a request may ask for
  maxsessionage: 3600               # seconds after a session closed that it may be vouched for
```

| Key | Default | Meaning |
|---|---|---|
| `port` | (none: not started) | port to listen on |
| `listenon`, `usehttp`, `crt`, `key` | | as for `rest:`; HTTPS is TLS 1.3 only |
| `signingkey` | ephemeral ML-DSA-65 key | PEM private key that signs the tokens, **separate from the footer key** (`signing: keyfile:`). The same key types as footers: ML-DSA-44/65/87 (recommended), RSA (PS256), ECDSA P-256/384/521, Ed25519. Without it a new key is made at each start, and tokens issued before a restart can no longer be checked. See [Signing](signing.md) for making a key |
| `defaultttl` | 900 | token lifetime in seconds when the request gives none |
| `maxttl` | 3600 | the longest lifetime in seconds a request may ask for; a longer `ttl` is refused (400). A `defaultttl` above `maxttl` is lowered to it |
| `maxsessionage` | 3600 | how long, in seconds after a session closed, Jane will vouch for its evidence; `0` means no limit. See [How old a session may be](#how-old-a-session-may-be) |

**Authentication** uses the REST API's keys: with `auth: eat: true` every request except `GET /.well-known/jwks.json` (and `/ear/jwks`, which redirects to it) needs `Authorization: Bearer jane_...`, a key made with `addjaneuser --apikey` (see [Authentication](authentication.md)). Failed attempts count towards the same limit as REST and the Web UI. With `auth: eat: false` (or no `auth:` section) no key is needed.

## Endpoints

| Method | Path | |
|---|---|---|
| `POST` | `/ear/session/<sid>` | issue a token for the closed session `<sid>` |
| `POST` | `/ear/verify` | check a token |
| `GET` | `/.well-known/jwks.json` | the token key's public part, as a JWK Set; never needs a key |
| `GET` | `/ear/jwks` | redirects (302) to `/.well-known/jwks.json`; never needs a key |
| `GET` | `/` | the service's name, EAR profile, key ID and algorithm |

### Issuing a token

```
curl -s -X POST -H "Authorization: Bearer $JANE_KEY" \
     -d '{"nonce": "q9V3d1zR8kUeX2pLr0aYfA", "ttl": 600}' \
     https://jane.example:8550/ear/session/5c0e9f4a-6b1d-4a7e-9d3f-2b8a1c7e4f90
```

The body is optional JSON:

| Field | Default | Meaning |
|---|---|---|
| `nonce` | none | echoed in the token as `eat_nonce`; 8 to 88 bytes |
| `ttl` | `defaultttl` | token lifetime in seconds, at most `maxttl` |
| `children` | `true` | also include the sessions opened under this one (a profile run's followed elements), at any depth |

The response is the token itself, `Content-Type: application/eat+jwt`. Errors: **404** the session doesn't exist; **409** it is still open (tokens are only for closed sessions), or its evidence is older than `maxsessionage`; **400** a bad body, nonce or ttl; **503** the token could not be signed.

### How old a session may be

A token is a statement about evidence collected when the session ran, but its `iat` and `exp` are about the token. Without a limit, a token issued today for a session that closed a year ago would look as fresh as any other. So:

- The **evidence time** is when the oldest session included in the token closed (the session itself, or a child session that closed earlier). It is in the token as `jane.session.evidence`.
- A token is only issued while the evidence is younger than `maxsessionage`; otherwise **409**, with the evidence time and its age.
- A token **expires no later than** `maxsessionage` after the evidence time: `exp` is the smaller of *now + ttl* and *evidence + maxsessionage*. With the defaults, a token asked for 50 minutes after the session closed lives 10 minutes, not 15.
- `/ear/verify` checks the evidence age again against the *current* `maxsessionage`, so lowering it also catches tokens issued before.

With `maxsessionage: 0` there is no limit: any closed session can be vouched for, and `exp` is always *now + ttl*. A relying party must then look at `jane.session.evidence` itself.

**What a nonce proves.** A nonce given here shows that the *token* is fresh, not that the *evidence* is: the claims were collected when the session ran. Whether the relying party's nonce should go into the attestation itself (e.g. as the TPM quote nonce) is still open.

### The token

The JOSE header is `{"alg": "ML-DSA-65", "kid": "sha256:…", "typ": "eat+jwt"}` (`alg` and `kid` as for footers). The claims:

```json
{
  "eat_profile": "tag:ietf.org,2026:rats/ear#04",
  "iat": 1765132800,
  "exp": 1765133700,
  "jti": "1b9d6bcd-…",
  "eat_nonce": "q9V3d1zR8kUeX2pLr0aYfA",
  "ear.verifier-id": { "developer": "https://github.com/iolivergithub/jane", "build": "janeserver 1.7.3 build …" },
  "jane.session": {
    "sid": "5c0e9f4a-…",
    "opened": "2026-12-07T18:39:12.123Z",
    "closed": "2026-12-07T18:39:58.456Z",
    "evidence": "2026-12-07T18:39:41.002Z",
    "profile": "default",
    "children": ["8a7b…"],
    "server": "ASVR_GO_1"
  },
  "submods": {
    "a1f3c2d4-…": {
      "ear.status": "none",
      "jane.element": { "eid": "a1f3c2d4-…", "name": "z17-lpar3", "type": "virtual-machine" },
      "jane.results": [
        { "sid": "5c0e9f4a-…", "rid": "8f2e…", "cid": "77ab…", "intent": "std::intent::tpm2::quote",
          "rule": "tpm2_firmware", "ev": "3d9c…", "result": "Success", "code": 0 }
      ],
      "cnf": { "jwk": { "kty": "RSA", "n": "…", "e": "AQAB" } }
    }
  }
}
```

- **`jti`** identifies the token; it is in Jane's log entry for the token.
- **`jane.session`**: the session, its parent (if any), the evidence time (`evidence`, see above), its attestation profile (for a profile run), the sessions under it whose results are included (`children`) and any left out because they were still open (`openchildren`), and the `system: name:` of the Jane that issued it.
- **`submods`**: one entry per element attested in those sessions, keyed by its item ID. **`ear.status`** is always `none`. **`jane.results`** lists the element's results by reference (session, result, claim and expected value IDs), with the intent, the rule, and the result as a name (`Success`, `Fail`, `VerifyCallFailure`, `VerifyClaimErrorAttempt`, `NoResult`, `MissingExpectedValue`, `RuleCallFailure`, `UnsetResultValue`) and its code. The evidence itself is not in the token; the IDs lead back to it in Jane.
- **`cnf`** (RFC 7800) is the element's **TPM attestation key** (AK) as a JWK, from the element as it was when attested (the claim's copy), so the token names the key actually used even if the TPM is reprovisioned later. It is there only if the element has an AK Jane can read (today, as for the tpm2 rules, RSA). A relying party can ask the machine to prove it holds that key, e.g. with a TPM quote over its own nonce; that exchange is between them, outside Jane. `cnf` says *Jane attested a machine holding this AK*; that the AK lives in a genuine TPM depends on how it was provisioned.
- `jane.*` are Jane's own (private) claims, allowed by JWT and by EAR's extension point.

### Checking a token

Anyone with the public key from `/.well-known/jwks.json` can check a token's signature and `exp` without Jane. `POST /ear/verify` does that and more; send the token as the body, or as JSON `{"token": "…"}`:

```json
{
  "valid": true,
  "checks": [
    { "name": "format",    "result": "pass" },
    { "name": "signature", "result": "pass", "message": "signed with ML-DSA-65 key sha256:…" },
    { "name": "expiry",    "result": "pass", "message": "expires at 2026-12-07T18:54:58Z" },
    { "name": "evidence",  "result": "pass", "message": "collected 4m12s ago" },
    { "name": "session",   "result": "pass", "message": "2 session(s) in Jane" },
    { "name": "elements",  "result": "pass", "message": "2 element(s) in Jane" }
  ],
  "claims": { "…": "the token's claims" }
}
```

The first four checks are **stateless**: the token can be read, it is signed with this Jane's token key, it has not expired, and its evidence is not older than the current `maxsessionage`. The last two are **stateful**: its session (and the sessions under it) and its elements are still in Jane, e.g. not removed with `jp_extract --delete`. Each check says `pass`, `fail` or `skipped`, so a correctly signed token whose session has since gone is visible as such. `valid` is true only if every check passes. Only tokens signed with this Jane's current token key are recognised.

## Log entries

Channel `EAT`, against the session:

| Operation | When |
|---|---|
| `token/ISSUED` | a token was issued: its `jti`, the user and address, counts of elements, results and sessions, expiry, and the token's SHA-256 |
| `token/REFUSED` | a token request was refused with 409: the user and address, and the reason, `session still open` or `evidence too old (…)` |
| `token/VERIFY` | a token was checked: its `jti`, the user and address, `valid`, and the checks that did not pass |
| `token/FAILED` | a session's claims or results could not be read |
| `token/SIGNFAILED` | the token could not be signed |

Jane does not store tokens; the log is the record of what was issued. Requests refused with 404 or 400 are not logged.

## The EAT log page in the Web UI

The Web UI's **Structures → EAT service log (tokens)**, at `/log/eat`, summarises what the EAT service has done, from the last day of log entries: channel `EAT`, and the `AUTH` entries for EAT requests refused by authentication. It reads Jane's log only, never the EAT service itself, and needs the normal Web UI login. It shows:

- **Activity** over the last 5 minutes, hour and day: tokens issued; tokens refused (session still open, evidence too old); tokens checked and how many were not valid; errors (could not read or sign); requests refused by authentication (a lower bound, as failed API keys are logged at most once an hour per address); and when the last token was issued.
- **Requestors** of the last day: user and address, with their tokens issued, refused and checked, and when last seen (the ten most active). The user is "(none)" while `auth: eat:` is off.
- **Sessions** tokens were asked for in the last day (the ten most asked for), linked to their session pages.
- **Recent events**: the last 25, refusals, invalid tokens and errors highlighted.
- **Configuration**, as in `config.yaml`: port, token signing key (file or ephemeral), lifetimes, session age limit, and whether an API key is required.

It is a snapshot: reload it to update (the Live page shows the log as it happens). The Web UI home page's EAT row links to it.

## Limitations and open questions

- **No trust decisions.** `ear.status` is always `none`. A `decision:` section for attestation profiles, with interchangeable decision engines, has been discussed and is deferred.
- **Evidence freshness.** `maxsessionage` bounds how old the evidence may be, and the `nonce` only shows that the token is fresh. Whether a relying party's nonce should be given when the session is opened and used in the attestation itself is open.
- **One token key at a time.** The JWKS publishes only the current key, and `/ear/verify` only accepts it. After the key is changed, or after a restart with an ephemeral key, tokens issued earlier can no longer be checked. Publishing previous public keys is a possible addition.
- **`cnf` for RSA AKs only**, as for the tpm2 rules.
- **API keys are shared with the REST API.** A separate set of keys for relying parties may come later.
- **`/.well-known/jwks.json` is a common convention, not a registered well-known name** (RFC 8615). Standard discovery (`/.well-known/openid-configuration` with a `jwks_uri`) could be added if a relying party needs it.
