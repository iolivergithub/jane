<!--
SPDX-FileCopyrightText: (C) 2026 Ian Oliver
SPDX-License-Identifier: BSD-3-Clause-Clear
-->

# Changelog

All notable changes to Jane are listed here, newest first. Days with several
commits are grouped into a single entry. Versions before 1.0 are assigned
retrospectively.

## [1.7.7] – 2026-12-25
A security patch release: dependency updates only. No code or behaviour changes in Jane itself.
- **Security: dependencies.** Dependabot's open updates, merged together so every module builds, and the same fixes where Dependabot had no pull request:
  - golang.org/x/net 0.65.0 in `lib/localnames`, jp (was 0.63.0), tarzan (was 0.62.0) and janeserver (#178, #184): excessive CPU use on long host names and on many HTTP/2 trailers (CVE-2026-97044, CVE-2026-97047; fixed in 0.64.0).
  - github.com/klauspost/compress 1.20.2 in janeserver and jp_extract (was 1.20.1; #175, #176): a crafted zstd frame crashes the decoder (CVE-2026-116591).
  - golang.org/x/crypto 0.62.0 in janeserver (was 0.59.0; #184), tarzan and jp_extract (was 0.58.0): GO-2026-5932.
  - golang.org/x/sys 0.51.0 in every module that uses it (was 0.50.0, or 0.49.0 in jane-forensics, `lib/uefi` and `lib/tpmopen`; #179–#181), golang.org/x/text 0.45.0 and golang.org/x/sync 0.25.0 where used.
- **Build with Go 1.27.5 or later** (1.26.12 or later for everything except janeserver): they fix six vulnerabilities in the Go standard library, which is part of every binary.
- `.github/dependabot.yml` covers `extractor/` (jp_extract).

## [1.7.6] – 2026-12-25
A licensing release: copyright notices and licences. No code or behaviour changes.
- **SPDX headers.** Every file states its copyright holders and licence (`BSD-3-Clause-Clear`) at the top, or in `REUSE.toml` if it cannot carry a header. Files from the Nokia Attestation Engine name Nokia, and contributors are named in the files containing their work; see `AUTHORS.md`. `reuse lint` checks it.
- **Nokia's copyright notice is back in `LICENSE`** and on the About page, as the Clear BSD License requires.
- **Licences shipped with the binaries.** The debs (`/usr/share/doc/<package>/copyright`), the Windows zips and the container image contain Jane's licence and `THIRD-PARTY-LICENSES.txt`, the licences of the Go standard library and modules in the binaries.
- `.git-blame-ignore-revs` keeps the header commit out of `git blame`.

## [1.7.5] – 2026-12-22
A minor feature release: the elements graph in the Web UI, and free relationship types. Stored items unchanged.
- **Elements graph.** The Web UI's elements page has a **Cards | Graph** switch; the graph (`/elements/graph`) shows the elements with relationships and an arrow for each relationship, with each element's type and latest results, traces what an element depends on and what depends on it, and adds and removes relationships. Changes are logged with the user's name. See `docs/elements.md`.
- **Any relationship type.** A relationship's type is no longer limited to `hosted-on` and `runs-on`: any name of letters, digits, `_` and `-` (at most 64 characters), in the Web UI, REST and a profile's `follow:`.
- x3270 shows relationship types up to 24 characters (was 10).

## [1.7.4] – 2026-12-09
A configuration and documentation release for the EAT service; no code changes.
- **The packaged configuration runs the EAT service.** `etc/debbuild/config.yaml` (deb, Windows zip, container image) and `janeserver/config.yaml` have an active `eat:` section: port 8550, plain HTTP like the other interfaces, every parameter spelled out (`defaultttl`, `maxttl`, `maxsessionage`), `signingkey` commented out (ephemeral key). Delete the section, or start Jane with `--startEAT=false`, to switch it off. An upgraded deb keeps a changed `config.yaml`.
- The deb's post-install check also checks `eat: crt`, `eat: key` and `eat: signingkey`.
- The container image exposes port 8550; `jane-k8s.yaml` publishes it.
- Documentation brought up to date for the EAT service: README, quick start (an optional token step), getting started, authentication (four interfaces), hardening (where it listens, TLS, `auth: eat:`, the EAT token key), deb (contents, upgrading), containers, signing (the EAT token key), cryptography (token signatures, TLS, keys). The EAT log is in the Web UI's **Structures** menu (the 1.7.3 entry said Log).

## [1.7.3] – 2026-12-09
A feature release: the optional EAT service. Nothing changes unless `config.yaml` gets an `eat:` section; stored items unchanged.
- **EAT service: attestation result tokens.** A new, optional front end (`services/eat`), next to the REST API, Web UI and x3270, on its own port (8550 in the examples; started only if `config.yaml` has an `eat:` section with a `port`, `--startEAT=false` keeps it off). `POST /ear/session/<sid>` issues a signed, time-limited token for a closed session: an EAT Attestation Result (EAR, draft-ietf-rats-ear-04) as a JWT, one submod per element with its results by reference and, if the element has an RSA AK, the AK as `cnf`. No trust decisions: `ear.status` is always `none`. `POST /ear/verify` checks a token's form, signature and expiry and that its session and elements are still in Jane; `GET /.well-known/jwks.json` publishes the public key (`GET /ear/jwks` redirects to it). Tokens are signed with a key of their own (`eat: signingkey:`, the same key types as footers, ML-DSA recommended), not the footer key. Authentication with the REST API keys, switched on with `auth: eat: true`. Tokens are only issued, and only remain valid, until `eat: maxsessionage:` (default 3600 s, 0 = no limit) after the session's evidence was collected; `/ear/verify` checks that too. Log entries on channel `EAT` (`token/ISSUED`, `token/REFUSED` for 409s, `token/VERIFY`, `token/FAILED`, `token/SIGNFAILED`). Web UI page `/log/eat` (Structures → EAT service log): the last 5 minutes, hour and day of token activity (issued, refused, checked, errors, authentication refusals), requestors, sessions, recent events and the EAT configuration, from the log. See `docs/eat.md`.

## [1.7.2] – 2026-12-07
A patch release: the build only. No code or behaviour changes.
- **Linux binaries are statically linked again (#174).** The amd64, arm64 and ppc64el builds of janeserver, tarzan, jp, jp_extract and jane-forensics were built with `-buildmode=pie`, which with `CGO_ENABLED=0` makes Go link a "dynamically linked" executable whose interpreter is glibc's loader (e.g. `/lib/ld-linux-aarch64.so.1`). On systems without it (musl/Alpine, BusyBox boards, minimal containers, NixOS) they failed to start with "No such file or directory". `-buildmode=pie` is removed from the five Makefiles, so every Linux binary is static with no interpreter (s390x, riscv64 and 32-bit ARM already were). Windows executables are unchanged (PIE with ASLR, Go's default). `docs/compiling.md` explains it; this replaces the PIE part of 1.5.6 decision 53.

## [1.7.1] – 2026-12-06
A patch release: fixes found in the 1.7.0 code review and the open Dependabot updates. No new features; stored items unchanged.
- **Footer signing errors are logged (#160).** If a footer cannot be signed, the claim, result or session is still stored (with an empty footer, as before), and the error now goes to Jane's log against the item: `C` `sign/FAILED`, `R` `sign/FAILED`, `S` `close/SIGNFAILED`. Before, the error was discarded. See `docs/signing.md`.
- **Start-up errors give their cause; configuration errors are not restarted (#161).** `config.yaml` (or its `auth:` section) missing or unparsable, a footer signing key that cannot be loaded, and a Web UI or REST TLS certificate or key that cannot be loaded now print one line (`JANE: configuration error: …`) and exit with status **78** (`EX_CONFIG`) instead of a panic or exit 1. `jane.service` has `RestartPreventExitStatus=78`, so systemd no longer restarts Jane every 5 s for these: `systemctl status jane` shows *failed* and `journalctl -u jane` the reason; fix it and `systemctl restart jane`. Other start-up failures (e.g. a port in use) still exit 1 and are restarted, now with the error in the message instead of "shutting down the server". Web UI and REST start-up failures also write a `SYS` `startup/FAILED` log entry. See `docs/running.md` (Exit status) and `docs/deb.md`.
- **MongoDB query errors no longer crash Jane (#166).** 24 functions in `operations` ignored the error from `Find` and used the nil cursor when MongoDB was slow, down or refused the query; the panic stopped Jane when it happened in a background Web UI profile run or an x3270 session. The error is now returned.
- **REST and Web UI recover from panics (#167):** a panic in a request handler gives the client a 500 and its stack in the journal, instead of a dropped connection.
- **Web UI attest form (#168):** an element/endpoint value without a comma no longer panics; failing to find the element, intent or a rule, to open or read the session, to attest or to read the new claim is logged (`UI` `attest`), the session closed and the browser sent back; an unknown rule is skipped.
- **Temporary example keys, said clearly (#170).** Jane ships with temporary example TLS keys — `REPLACE_ME.key`/`.crt` (deb, Windows zip, Docker image) and `temporary.key`/`.crt` (source tree): RSA-2048, private keys published on GitHub, certificate expired 20 June 2025. They are for trying HTTPS only and must be replaced. Now stated in `hardening.md`, `deb.md`, `containers.md`, `quickstart.md`, `cryptography.md`, both `config.yaml` files, the Windows `WINDOWS.txt`, and in a "TEMPORARY EXAMPLE … DO NOT USE" header on the files themselves (before the PEM block; the keys are unchanged and load as before).
- **P-384 in the examples (#171, #172):** the TLS certificate example in `hardening.md` uses ECDSA P-384 (was P-256); the fallback footer signing key with OpenSSL older than 3.5 is ECDSA P-384 (was P-256) in `hardening.md`, `signing.md` and the `config.yaml` comments. ML-DSA stays the recommended signing key.
- **NIST IR 8547 in `cryptography.md` (#173):** the final report (27 October 2026) deprecates all RSA, ECDSA, EdDSA and (EC)DH after 2030 and disallows them after 2035 at every key size, RSA-3072 and P-384 included; the page says what Jane chooses (ML-DSA footers, hybrid ML-KEM TLS, P-384 certificates and fallback) and what is up to the TPMs (EK, AK, quotes, EK certificates).
- Tests: the ML-DSA signature OIDs in the EK-certificate fallback parser (#162).
- Corrections to the 1.7.0 notes (#164): each result grows by about 6.6 KB with ML-DSA-65, not 3 KB (it carries its own footer and the claim's); only `tpm2_ekCertIssuer` checks EK certificate signatures. `[1.7.0]` below and `docs/cryptography.md` corrected.
- Dependencies (#165), merged in groups so every module builds: github.com/labstack/echo/v4 4.16.6 in janeserver and tarzan (was 4.16.4; #156, #159); github.com/eclipse/paho.mqtt.golang 1.5.2 in janeserver (was 1.5.1; #155); golang.org/x/net 0.63.0 in `lib/localnames`, janeserver and jp (was 0.62.0; #157 — janeserver and jp use `lib/localnames`, so they move with it); github.com/google/go-eventlog **v0.0.3** in `lib/uefi`, janeserver, jane-forensics and jp (was v0.0.2; #153, #154, #158). v0.0.3 is the tagged release of the change reverted in 1.7.0 (#151): `lib/uefi` passes `extract.Opts{}` to `ParseSecurebootState`, which keeps v0.0.2's checks; v0.0.3 also parses malformed signature lists more strictly and replays H-CRTM events.
- Tests: signing with real OpenSSL 3.5 ML-DSA keys (#169) instead of a Go key with one byte changed: OpenSSL's default ML-DSA-65 form (seed and expanded key) is refused with the "seed-only" hint, the same key converted with the command in `docs/signing.md` loads, its key ID equals the one computed from OpenSSL's public key, and its footers verify with that public key. Test-only keys in `janeserver/signing/testdata/`, marked as such.

## [1.7.0] – 2026-12-05
Breaking for some installations: HTTPS clients must speak TLS 1.3, and building janeserver needs Go 1.27. Stored claims, results and sessions are unchanged and keep their footers.
- **Post-quantum footer signatures (#163).** Jane signs the footers of claims, results and sessions with ML-DSA (FIPS 204) when `signing: keyfile:` names an ML-DSA key: ML-DSA-44, ML-DSA-65 or ML-DSA-87, pure ML-DSA with the empty context, `alg` `ML-DSA-44`/`ML-DSA-65`/`ML-DSA-87` (JOSE, draft-ietf-cose-dilithium). The key Jane makes for itself when no key file is configured is now ML-DSA-65 (was RSA-2048). Only the footer changes: one footer, no second classical signature, and footers already stored are not re-signed. RSA, ECDSA and Ed25519 keys still work, with a warning at start-up; the Web UI home page's **Signing** tab shows a *quantum-resistant* or *not quantum-resistant* badge. Make an ML-DSA key with OpenSSL 3.5 or later: `openssl genpkey -algorithm ML-DSA-65 -provparam ml-dsa.output_formats=seed-only -out signing.key`. Jane reads ML-DSA keys only in the seed-only PKCS#8 form; a key in OpenSSL's default form is refused at start-up with a message naming the conversion. An ML-DSA-65 signature is 3309 bytes (PS256: 256), so each claim and session is about 3 KB larger and each result about 6.6 KB (it carries its own footer and a copy of the claim's; corrected in 1.7.1, #164); signatures now wrap on the claim, result and session pages. See `docs/signing.md`.
- **TLS 1.3 only (#163).** The Web UI and REST API accept TLS 1.3 only, so every HTTPS connection can use Go's hybrid post-quantum key exchange X25519MLKEM768 (ML-KEM-768 with X25519); jp, jane-forensics and current browsers use it. Clients that only speak TLS 1.2 can no longer connect. Certificates stay RSA or EC. A TLS certificate or key that cannot be loaded now stops Jane with `loading TLS certificate and key: …`.
- **EK certificates signed with ML-DSA (#163)** are recognised: `tpm2_ekCertIssuer` accepts ML-DSA-44/65/87 certificate signatures (`tpm2_ekCertMatchesEK` checks no signature; corrected in 1.7.1, #164).
- **New page `docs/cryptography.md`:** every algorithm janeserver, tarzan, jp, jp_extract, jane-forensics and addjaneuser use, each connection and its key exchange, the post-quantum statement and its requirements, and what is not yet quantum-resistant and why (TPM quotes, credential activation, EK certificates, MongoDB and Mosquitto connections). Post-quantum notes in Hardening, Authentication, Running, Rules, Trust agents, Functions, jp and the Quick start; Contents links the new page.
- **Building:** janeserver needs Go 1.27 or later (`crypto/mldsa`); tarzan, jp, jp_extract and jane-forensics still build with Go 1.26 or later. `go mod tidy` in every module: `extractor/go.sum` and `forensics/go.sum` were missing entries, and janeserver's `go.mod` requirements are regrouped (no change in versions).
- Dependencies: github.com/labstack/echo/v4 4.16.4 in janeserver and tarzan (was 4.16.1), golang.org/x/crypto 0.59.0 in janeserver (was 0.58.0), github.com/miekg/pkcs11 1.1.2 in janeserver (was 1.1.1), golang.org/x/sys 0.50.0 in janeserver, tarzan, jp and `lib/machineid` (was 0.49.0), golang.org/x/sync 0.25.0 and golang.org/x/text 0.44.0 in janeserver (#142, #145–#150).
- github.com/google/go-eventlog stays at v0.0.2: Dependabot's bump to an untagged commit (#151) was reverted because it changes `extract.ParseSecurebootState`, which `lib/uefi` calls with the v0.0.2 signature that jp and jane-forensics still use.

## [1.6.2] – 2026-11-17
- **New tool jane-forensics (`forensics/`).** `jane-forensics ELEMENTID [--from TIME] [--until TIME]` reads an element's history through the REST API (GET only; `--server`/`JANE_SERVER`, `JANE_API_KEY`/`--apikeyfile` as for jp) — the element, its expected values, the intents it used, its claims, results, sessions and log entries — and writes one self-contained HTML page (no external resources) with a timeline. Each claim's element, intent and endpoint copies and body are compared value by value with the previous claim (of any intent, of the same intent, of the same intent and endpoint), and each result's outcome and expected value copy with the previous result, so the page shows when PCRs, UEFI variables, expected values, intents or outcomes changed; arrays of named objects such as UEFI variables are matched by name. Claim bodies are also decoded as Jane's rules read them and compared that way: a TPM quote's or gettime's attested PCR digest, firmware version, reset and restart counts (a reboot); a UEFI event log's measured Secure Boot state, PK, KEK, db, dbx, boot authorities and every event by PCR (with `lib/uefi`); UEFI variables as the `UEFI_` rules write them; an IMA log's boot aggregate and files (new, changed, gone). Values that change on every call (a quote's nonce, clock and signature) are marked volatile and hidden by default. Expanding an event shows first a summary in words of what changed since the previous claim or result of the same kind ("PCR 7 (Secure Boot policy) in the SHA256 bank: … → …", "TPM reset count 3 → 4", "1 file measured for the first time: /tmp/dropper", "Outcome 0 Success → 9001 Fail", the rule's message), with PCR names from Jane's register naming scheme and rule descriptions from Jane. Search covers everything, including every document and decoded view in full. The current element, intents and expected values are compared with their last copies. Claims and results just before the range are read as baselines. An end of the range that is not given is now; with neither, the whole history. The page has search, type, intent, endpoint, rule, outcome, time and changes-only filters, an ignore-paths regular expression, a series view, a value history per path, CSV export and links to single events. Shipped in the jane deb as `/opt/jane/jane-forensics` and as `jane-forensics.exe` in the Windows Jane zip. See `docs/jane-forensics.md`.
- `.github/dependabot.yml` covers `forensics/`.
- Documentation: Elements, jp, Rules, Expected values and Running describe machines without a machine ID, error claims during `create`/`update`, and the firewall port for tarzan.
- Fix (#144): `jp create`/`jp update` said `claim body has no machineid` whenever the `std::intent::sys::info` claim was an error claim, i.e. Jane could not get an answer from tarzan (not running, not reachable from Jane, a firewall such as firewalld on Red Hat blocking port 8530, or tarzan started without `-sys`). It looked like a missing `/etc/machine-id` but was not: the machine ID is read the same way on every Linux distribution. jp now stops with the error Jane recorded and what to check, for every expected-value type that needs a value (`uefieventlog` and `tpm2ekcert` still record nothing on an error claim, as before). A machine without a machine ID is no longer an error: `jp create`/`jp update` print a warning (on Linux, how to create one: `systemd-machine-id-setup`, or `dbus-uuidgen --ensure` without systemd) and carry on, the element gets no `host.machineid`, and the `sysmachineid` expected value is skipped with a warning; tarzan, as before, simply reports an empty `machineid`. The `sys_machineID_` rule descriptions no longer name the non-existent `/etc/machineid`; jp's README no longer claims Linux reads `/etc/hostid`.

## [1.6.1] – 2026-11-09
- **New tool jp_extract (`extractor/`).** `jp_extract ELEMENTID FILE` copies an element with its expected values, claims, results, sessions, log entries and the intents it used from Jane's MongoDB into one JSON file: a `metadata` section (extract UUID, start and end times, host, operator, database, per-section counts, sizes and SHA-256, sessions shared with other elements) and an `extract` section (the documents in canonical Extended JSON). `--delete` then removes the element, its expected values, claims, results, log entries and the sessions holding only its items, after reading the file back; intents and shared sessions stay. Other elements' relationships to the element are recorded in the file under `relationshipsTo`, and `--delete` removes them from those elements. If Jane looks to be running, `--delete` asks `Jane is still running, continue? [yes/no]` and goes on only for `yes` in full. Shipped in the jane deb as `/opt/jane/jp_extract` (amd64, arm64, s390x) and as `jp_extract.exe` in the Windows Jane zip. See `docs/jp_extract.md`.
- **Shared code in `lib/`.** Code that janeserver, jp and tarzan each had a copy of, kept "in step" by hand, is now one Go library module each under `lib/`: `janeapi` (the element and attestation profile types jp writes and Jane stores, profile name and API key formats), `uefi` (the `UEFI_` rule variables and how their values are written, the measured UEFI state of the `uefi_log` rules), `machineid` and `tpmopen`. `localnames` moved from `localnames/` to `lib/localnames/` (module `github.com/iolivergithub/jane/lib/localnames`). No change in what Jane checks or stores; the differences are below.
- Fix: tarzan now reads the machine ID as jp does (`/var/lib/dbus/machine-id`, `/etc/hostid` and, on macOS and the BSDs, the kernel's host UUID, after `/etc/machine-id`). Where only those exist, `sys_machineID_CrossRef` failed although nothing had changed.
- Fix: tarzan builds for the BSDs and macOS again. Its UEFI variable library (github.com/0x5a17ed/uefi) builds only for Linux and Windows, so `uefi/efivars` and `uefi/bootconfig` now answer HTTP 501 "not supported" elsewhere, with a warning at start-up; everything else works.
- tarzan opens TPMs as jp does: TPM simulators on a Unix socket (`unix:///path`, or a path that is a socket) work for `tpm2/device`. A `tcp://` simulator is refused unless tarzan runs with `-unsafe`, since the caller chooses the address.
- Security: golang.org/x/net 0.62.0 in every module (was 0.55.0 in jp and localnames, 0.61.0 in janeserver and tarzan), fixing among others a panic on an invalid SVCB/HTTPS DNS record in the code localnames uses for `.local` names (GO-2026-5942). `.github/dependabot.yml` now covers every Go module (it named no package ecosystem).
- Tests: the tests that ran against a real TPM when `JANE_TEST_TPM`, `TARZAN_TEST_TPM` or `JP_TEST_TPM` was set are removed; `go test ./...` needs no TPM and no environment variables.
- jp sends a TPM key's `public` and `name` as `""` where it used to leave them out; Jane treats both the same.
- Fix: `go.mod`/`go.sum` of janeserver, jp and `localnames` were incomplete since `localnames` was added (#127): without a `go.work`, `go build`, `go test`, `make binary` and `make vet` failed with "missing go.sum entry" (`make build` hid it by running `go mod tidy`). `.gitignore` ignored `lib/` (from its Python section); `/lib` is now excepted.

## [1.6] – 2026-11-01
No breaking changes: elements, sessions and expected values from 1.5.6 work as before, and sessions without the new fields hash and sign exactly as before.
- **Attestation profiles (#128–#131).** `jp create` and `jp update` store the provisioning file's `evs:` and `follow:` on the element as a named attestation profile (`defaultattestationprofile`, `attestationprofiledescription`) and make it the default; nothing else writes profiles, and nothing deletes them. Jane runs a profile on request — `POST /element/:itemid/runprov[/:name]` (`?followlimit`, `?parallel`, `?parent`), the Web UI, or the new `jp remoteattest` — through its ordinary attest and verify, with `$variables` scoped to the run, and follows the element's relationships to the profiles of related elements (planned first, each element and profile once, at most 10 levels by default). Each element runs in its own session, recording the profile run (the YAML that ran, options, variables, follow decisions). New endpoint `PUT /element/:itemid/attestationprofile/:name`; `PUT /element` keeps stored profiles. See `docs/attestationprofiles.md` and `docs/provisioning.md`.
- Parallel follow runs (#133): opt-in (`?parallel=true`, `--parallel`, a Web UI tick box), at most 4 at once; the same sessions as a sequential run.
- Parent sessions: `POST /session?parent=<sid>` and `GET /sessions/parent/:itemid`; the session page shows the parent and the sessions under it, x3270 the parent. Jane creates indexes on sessions' `itemid` and `parent` at start-up.
- `jp remoteattest [pfile] [profile]` (`--server`/`JANE_SERVER`, `--parent`, `--followlimit`, `--nofollow`, `--parallel`): waits for Jane's report, says to check the Web UI meanwhile, exits 3 if anything failed. jp prints `jp: opening session <sid>` whenever it opens a session.
- Web UI (#132, #136, #137): a Profiles tab on the element page; a profile page (YAML read-only until Edit; an edit is used for one run and never saved; follow, depth and parallel options; Attest). The run goes on in Jane and the browser goes to its session page, which shows the run (collapsed), its variables, follow decisions and YAML, with **Edit again**. While a run is going its session pages reload every `sessions: refresh` seconds (default 2, 0 off), with a plain HTML refresh.
- Rules on the measured UEFI state (#134): `uefi_logSecureBoot`, `uefi_logPK`, `uefi_logKEK`, `uefi_logdb`, `uefi_logdbx`, `uefi_logAuthorities`, `uefi_logDMAProtection`, `uefi_logFirmwareVersion` on `uefi/eventlog` claims, against jp's new expected-value type `uefieventlog`; `uefi_logMatchesEfivars` on `uefi/efivars` claims (parameter `uefilogcid`) compares what the OS reports with what was measured. The skeletons with UEFI use them. jp now depends on go-eventlog (pure Go).
- UEFI event log view (#135): events are decoded further (variables and certificates, authorities, firmware blobs, device paths, GPT, StartupLocality, handoff tables, EV_IPL), in a collapsed section per event.
- `.local` names are resolved by multicast DNS in janeserver and jp, in pure Go, when the normal lookup fails (#127). The library is the module `github.com/iolivergithub/jane/localnames` in `localnames/`, used through a `replace`, so `go mod verify` passes.
- Protocols: calls to trust agents time out after 2 minutes; a request that cannot be built is an error; A10HTTPRESTv2 no longer prints debug output.
- Skeletons: `windows-tpm2-uefi.yaml` (Windows, UEFI, TPM 2.0); all the skeletons (example provisioning files) now ship in every distribution — the tarzan and jane debs, both Windows zips and the container image; every skeleton names a default profile and shows a commented `follow:`. The skeleton test accepts more than four skeletons.
- Documentation: new pages The provisioning language and Attestation profiles; `docs/makepdf.sh` builds the documentation as one PDF; jp, Sessions, Elements, Rules, Expected values, Functions, Protocols, Architecture, Getting started, Running, Hardening, Authentication, Quick start, the deb page and the jp README updated.

## [1.5.6] – 2026-10-26
- **Breaking: jp's 1.5.3 migration shims are removed (#81).** jp no longer reads or moves the old element ID file `/etc/janeelementid`, and the worklist step `processevs_withrules` is gone (it gives "Unknown provision work command"): use `processevs`; rules run with `jp attest`.
- **Breaking for builders: one Makefile per component (#116).** `Makefile.arm64` and `etc/debbuild/Makefile.*.amd64` are removed; `make binary OS=... ARCH=... GOARM=... VERSION=... OUT=...` builds any target, with PIE and stripping where the target supports them. `debbuild.sh` builds jane debs for amd64, arm64 and s390x and tarzan debs (with jp) for amd64, arm64, s390x, ppc64el, riscv64, armel (ARMv5, no FPU) and armhf (ARMv6 and ARMv7). `docs/compiling.md` has the table of architectures, CPUs, PIE and stripping; `docs/deb.md` says which package suits which machine.
- **Windows amd64 (#122):** janeserver, tarzan and jp build for Windows and are shipped as two zips (no installer). tarzan uses the TPM through TPM Base Services, takes the UEFI event log from TBS and the machine ID from the registry; what Windows lets through is best effort. IMA is not available there.
- EK certificates (#63): tarzan's new `tpm2/getcert` reads the EK certificate from the TPM's NV storage (element `tpm2.ekcerthandle`, default `0x01C00002`) and returns it with a summary; standard intent `std::intent::tpm2::getcert` and a claim page. New rules `tpm2_ekCertMatchesEK` (the certificate holds the element's EK; RSA only) and `tpm2_ekCertIssuer` (issued by the certificates at the expected value's `issuerurl`: `https`, `http` or `file`, one certificate or a PEM bundle; fetch failures are errors, 9010). jp records `issuerurl` with the new expected-value type `tpm2ekcert`, from the certificate's CA Issuers URL or `issuerurl:` in the provisioning file. Certificates Go's X.509 parser refuses are read leniently. **The examples gave `ekcerthandle: 0x1C000002`, which is not an NV index: correct it to `0x01C00002` and run `jp update`.**
- Elements have an optional `elementtype` (free text; de facto `physical-machine`, `virtual-machine`) and typed relationships to other elements (`runs-on`, `hosted-on`) (#118). REST: `GET`/`POST /element/:itemid/relationships`, `DELETE /element/:itemid/relationships/:type/:target`; updating an element keeps its relationships. The Web UI shows the type and both directions of each relationship; x3270 shows the type and the element's own relationships. jp sets `elementtype:`.
- Register names (#101): PCRs (and the registers of TDX, CCA, SEV-SNP, SGX, Nitro) are shown with names from a naming scheme (`tcg-pcclient-uefi` by default, `linux-uefi`, `windows-bitlocker`, `coreboot-vboot`, ...) chosen per element with `tpm2.pcrnaming`. New Web UI page and REST endpoints `/pcrnames`, `/pcrname/:key`; claim pages name the PCRs of a quote's selection.
- Standard opaque objects (#102): **Load standard objects** on the Opaque objects page downloads the published set (`etc/standardobjects/standardobjects.json`; for now the VirtualBox 7 UEFI CRTM values, SHA-1 and SHA-256), adding or replacing objects of the same name and keeping the rest. A copy is shipped in the deb and the Windows zip.
- jp skeletons by evidence (#125): `full.yaml`, `full-vm.yaml`, `tpm2-nouefi.yaml` and `sysonly.yaml` (renamed from `examplecreateprovisioningfile`, `examplecreatetestvm`, `pi` and `pi_notpm`), each with every applicable standard intent, rule and cross-check. The tarzan deb installs `full.yaml` as `/etc/opt/jane/provisioning.yaml.example` and all four in `/usr/share/doc/tarzantrustagent/skeletons/`; `etc/debbuild/provisioning.yaml.example` is removed.
- Example container files (#93) in `etc/dockerfiles/`: one unhardened image with Jane, MongoDB and Mosquitto, and `jane-k8s.yaml` for `kubectl apply`. Quick start only, linux/amd64 only; see `docs/containers.md`.
- jp: the TPM owner hierarchy password from `JANE_TPM_OWNER_PASSWORD` (#86); the usage text names `--apikeyfile`.
- tarzan: `tpm2/capabilities` works on TPMs without ECC, e.g. the Infineon SLB 9665 (#124): the ECC curves are not asked for when the algorithm list has no ECC, and a refused optional query is reported in `unavailable` instead of failing the claim.
- A10HTTPRESTv2 lists `uefi/efivars` and `uefi/bootconfig` among its functions.
- Dependencies: echo v4.16.1 in tarzan (PR #121) and janeserver.
- Documentation: new pages Register names, Standard opaque objects and Containers; architecture table in Compiling; Rules, Functions, Elements, Expected values, jp and the deb page updated. The note promising a rule comparing a quote's decoded and signed copies (#85, won't fix) is removed.

## [1.5.5] – 2026-10-25
- **REST API now uses API keys, not passwords (#89). This is a breaking change: Jane, jp and any scripts calling the REST API must be updated together.** With `auth: rest: true` a client sends `Authorization: Bearer jane_...`; HTTP Basic gets 401 with a message saying so. Keys are made with `addjaneuser --apikey` (printed once; only a SHA-256 hash is stored) and removed with `--revokeapikey`. jp reads its key from `JANE_API_KEY` or `--apikeyfile` (e.g. `/etc/opt/jane/jp.key`, root 600); `JANE_USERNAME`, `JANE_PASSWORD`, `--user` and `--pass` are removed and refused with a message. See `docs/authentication.md` and `docs/jp.md`.
- Failed attempts are counted per client address across the REST API, the Web UI and x3270: after 5 failures in 5 minutes the address is blocked for 5 minutes (REST answers 429 with `Retry-After`). Password checks (Argon2id) are capped at two at a time, so a burst of logins cannot exhaust memory. Successful key use is logged once an hour per user and address; refusals are logged on the `AUTH` channel. The Web UI home page shows how many API keys exist.
- Sessions: claims and results are added atomically and only while the session is open; adding to a closed session fails with a clear error, and the attest and verify calls say the claim or result was stored but not added (#90). Closing signs exactly the lists that are stored, and refuses (try again) if the session changed while it was being closed (#108).
- Sessions open longer than `sessions: longsession` seconds (default 60, minimum 30) are flagged LONG SESSION in the Web UI and x3270, and can be closed there (Web UI Close button; x3270 F9) - e.g. a session left open by a crashed client (#98). A forced close is the normal signed close, plus a `close/FORCED` log entry naming who did it.
- tarzan: `tpm2/capabilities` also reports the commands the TPM implements (`commands`, e.g. `TPM_CC_Quote (0x158)`), shown in a collapsed section of the claim page (#103).
- Web UI: every page has its own title; "Attest" on an element page opens the attest page with that element selected (#110, #111); a light/dark theme switch in the navbar, remembered per browser (#112); copy buttons next to item IDs (#113).
- **deb: systemd units moved to `/lib/systemd/system` and are no longer conffiles (#96).** On upgrade from 1.5.4 or earlier, a locally edited `/etc/systemd/system/jane.service` or `tarzan.service` is moved to `/etc/opt/jane/*.service.pre-1.5.5` with a warning; put local changes in a drop-in (`systemctl edit jane`). Masks are kept. **Upgrading never restarts Jane**: the installer says whether the old version is still running; tarzan is restarted. The install checks that the jane user can read the certificates and keys and write the log named in `config.yaml`, and reports problems; ownership is applied to subdirectories of `/etc/opt/jane` too.
- Removed: the Veraison PSA rule and test protocol (#95); `etc/tpmsetup`, `etc/scripts`, `etc/experimental` and `etc/deprecated` (#97); `tarzan/Makefile.arm6` and `x3270/initx3270.old` (#114).
- Fixes: the x3270 start-up message, doc comments and typos (#106, #107, #109).
- Documentation: new Architecture page with component and data model diagrams. Obsolete docs removed (PR #117, thanks to chinmayee5599) and typos fixed across messages, the build script and docs (PR #119, thanks to SatriaBagusNurhadianto).

## [1.5.4] – 2026-10-20
- New rule `tpm2_validSignature` (on `tpm2/quote` and `tpm2/gettime` claims): verifies the TPM's signature over the raw attestation with the element's AK (or `tpm2/akpublic`), and that the attestation type matches the function (#83). Needs tarzan 1.5.3 or later; RSA AKs.
- New rule `tpm2_clockProgress` (on quote or gettime claims, required parameter `previouscid`): compares the TPM clock, reset and restart counts with an earlier claim; fails if a count went down (TPM cleared or replaced) or the clock went backwards, otherwise reports the reboots in between.
- New rule `tpm2_capabilitiesFirmware` (on `tpm2/capabilities` claims, parameter `quotecid`): the reported firmware version equals the signed one in a quote or gettime claim (#77).
- The provisioning example and skeletons run these rules (the pcr0 quote gets `cid: q_pcr0`).
- MongoDB and MQTT accounts from environment variables `JANE_MONGODB_USERNAME`, `JANE_MONGODB_PASSWORD`, `JANE_MONGODB_AUTHSOURCE`, `JANE_MQTT_USERNAME`, `JANE_MQTT_PASSWORD` (#79, #80); unset means no account, as before. The deb ships `/etc/opt/jane/jane.env` (root:jane 640, commented out). Works with HashiCorp Vault Agent.
- addjaneuser reads the same MongoDB variables; `--dbuser` and `--dbpass` (together) override them.
- jp sends REST credentials from `JANE_USERNAME`/`JANE_PASSWORD` or `--user`/`--pass` (together), so it works with `auth: rest: true` (#46). Failed REST logins are logged on the `AUTH` channel.
- **jp never changes the TPM unless asked:** `tpmclear` and `tpmprovision` in the worklist run only for `create`/`update` with the new `--reprovisiontpm`; otherwise they are skipped and reported. `attest` never touches the TPM. jp no longer asks questions, so `update` and `attest` can run unattended. **`-u`/`--unsafe` is removed: scripts using it must be changed** (`jp create --reprovisiontpm` for a first registration; plain `jp update`). New `docs/jp.md` explains the modes and flags.
- jp: `create` and `update` stop before contacting Jane if they cannot write the element ID file (no root); an unreadable ID file is reported as "permission denied", not missing; `attest` needs no root.
- TPM endorsement hierarchy password from `JANE_TPM_ENDORSEMENT_PASSWORD` for tarzan (credential activation; `/etc/opt/jane/tarzan.env`, root 600) and jp (#76). `tpm2/gettime` cannot use it (a TPM library limitation) and fails while one is set.
- **Web UI login and x3270 idle timeout now 30 minutes** (was 8 hours). An edited `config.yaml` kept on upgrade keeps its value.
- Logging: the database write times out after 5 s instead of waiting forever; failures are reported on stderr; new log files are created 640 (#65).
- **Keylime and MarbleRun removed** (#91), with the element fields `mrcoordinator`/`mrmarbleinstance`, `enclave.json` and the EGo/SGX dependency: janeserver now builds, vets and tests on any platform. Existing `config.yaml` files with a `keylime:` section still load. This also drops `go-jose`, the subject of a Dependabot alert.
- deb: `apt remove` stops and disables the service (it used to keep restarting a missing binary); upgrades restart tarzan and a running Jane; file modes are set inside the packages; `/etc/opt/jane` is 751; an existing ordinary user called `jane` stops the install; calm install messages with documentation links, and a hint when MongoDB or Mosquitto is missing; jane recommends `mosquitto`.
- deb: `jane.service` is sandboxed (no capabilities, read-only file system except `/var/log/jane`, ...) and starts after MongoDB and Mosquitto; both units restart after 5 s.
- deb: tarzan starts with `-sys -tpm2 -uefi -ima`, so the provisioning example works out of the box. The provisioning example's ratsd endpoint is commented out (spelling fixed) and `tpmclear` is explained.
- Web UI: every script and stylesheet loaded from a CDN carries a Subresource Integrity hash (Font Awesome was missing one), and a test fails if a template adds an external resource without one (#92).
- Documentation reorganised: Quick start → Getting started → Hardening, then reference pages (new: rules, claims, results, sessions, signing, protocols, trust agents). `automaticStartup.md` and `security.md` are folded in; screenshots are to be retaken. Help & About links to the Quick start and Hardening.

## [1.5.3] – 2026-10-18
- UEFI event log claims are decoded and shown as a list of events (type, PCR, digest, light decoding of UEFI variables, image paths and text), one bank at a time with a PCR filter (#73). Parsing uses Google's go-eventlog.
- New rule `tpm2_uefiLogReplay` (on a `tpm2/pcrs` claim, parameter `uefilogcid`): replays the UEFI event log against the PCR values, per bank (#71).
- New rule `tpm2_pcrDigest` (on a `tpm2/quote` claim, parameter `pcrscid`): checks the PCR values in a `tpm2/pcrs` claim give the quote's attested value (#70). Together: event log → PCRs → quote.
- New intent functions and tarzan endpoints `tpm2/gettime` (signed TPM clock, reset and restart counters, #68) and `tpm2/capabilities` (TPM identity and configuration, unsigned, #69), with standard intents `std::intent::tpm2::gettime` and `std::intent::tpm2::capabilities` and claim pages. Quotes also carry the raw attestation and signature (`attest`, `rawsignature`).
- jp: variables in the provisioning file (`cid` on an intent, `rid` and `resvar` on a rule, `$name` in rule parameters) so `jp attest` can pass claim itemids to rules; a table of the variables is printed at the end; mistakes stop jp with exit code 2 before anything runs (#72).
- jp: `create` and `update` no longer run rules - run `jp attest` afterwards. `processevs_withrules` is a deprecated alias of `processevs`.
- jp: the element ID file moved to `/etc/opt/jane/janeelementid` and is read-only; `update` and `attest` copy an existing `/etc/janeelementid` there automatically.
- Standard intents: the download verifies TLS certificates and times out; failures are logged and the intents page says "Loading the standard intents failed, see log." The deb installs a copy in `/etc/opt/jane/standardintents.json` (#67). **After upgrading, load the standard intents again** so the new intents are known.
- deb: consistent ownership and permissions - binaries and configuration owned by root, configuration and keys readable by group `jane`, the log owned by `jane` (#78).
- Quote claim page: the Safe badge now shows Unsafe when it should.
- Web UI handlers no longer print debug output; errors they reported only on stdout are now logged.
- Removed for now: Docker support (Dockerfile, compose files and docs; to return in a future release). `aijane` moved to `etc/experimental`. Removed committed binaries and unused files.

## [1.5.2] – 2026-10-14
- New `tpm2/activatecredential` intent function (`std::intent::tpm2::activatecredential`) and tarzan endpoint: Jane makes a credential for the element's AK and EK and the TPM must recover it, showing the AK is in the same TPM as the EK (#49). Keys come from the element and can be overridden.
- New rules `tpm2_credentialActivated` and `tpm2_akAttributes`.
- Provisioning skeletons and the deb example include the new intent.
- A10HTTPRESTv2 error claims show the trust agent's error text instead of a byte list.

## [1.5.1] – 2026-10-14
- x3270 logon (`auth: x3270`), with an ASCII-art logon screen, a status line on every screen, L (logoff) and X (exit) on the menu, and F3/F12 no longer disconnecting from the menu.
- `listenon` is now honoured for REST, Web UI and the new `x3270: listenon`; REST no longer reads the Web UI's value.
- Attest page lists sorted case-insensitively, with filter boxes, rules grouped by type and a selected-rule count.
- Element page history matrix tighter, with collapsible rule groups showing the worst result per session.
- Elements page result summaries are thin bars instead of squares.
- deb packages: Jane runs as a `jane` system user; `addjaneuser` installed as `/opt/jane/addjaneuser`; complete example `config.yaml`; up-to-date `provisioning.yaml.example`.
- Builds no longer run `go get -u`; the `jp` binary is no longer in the repository.
- New authentication guide; security, running, deb and compiling docs updated.

## [1.5] – 2026-10-13
- Footer signing with key id, algorithm, canonical hash and a configurable key.
- UEFI variables in `uefi/efivars` claims now render correctly.
- New `UEFI_` rules checking UEFI variables against an expected value (fail when a variable is missing).
- Provisioner: expected values for UEFI efivars; `jp create` refuses to re-register a known machine.
- Updated deb package configuration.

## [1.4] – 2026-10-12
- RATSD protocol supports subattesters and chares intents; RATSD test intent replaced with standard ones.
- New chares rules: `chares_validNonce` and `chares_validAttesterNonces`.
- Attest page gains an intent and rule parameter reference.

## [1.3] – 2026-10-12
- Login and authorisation for the Web UI, with optional REST basic auth.
- User passwords stored as Argon2id hashes; `etc/addjaneuser` added.
- Reworked home page (count tiles, warning when no intents are loaded, Authentication tab), logged-in user shown in the navbar.
- Version, build and run session shown; About, History and Help merged into "Help and About"; updated disclaimer and licence link.
- Live monitor connects to the correct broker host, explains failures, formats log entries and shows 3-hour statistics.
- Element page timeline charts removed; rules, protocols, opaque object and log pages tidied.
- Build flags fixed across janeserver, tarzan and provisioner so `BUILD` and `VERSION` are set correctly.

## [1.2] – 2026-10-09
- Web UI redesign: elements as a card grid with recent results; element page with session history and tabbed lists (capped at 100); reworked sessions, claims, results, intents and expected value pages.
- New x3270 text interface: screens for elements, intents, expected values, sessions, claims, results, attest, log and configuration.
- Fixes to deb package naming.

## [1.1.1] – 2026-10-06
- Working deb generation script.

## [1.1] – 2026-10-05
- Reworked deb builder with version numbering.

## [1.0.5] – 2026-10-01
- Live page, with Mosquitto configuration parameters for websockets.
- Added `aijane`.
- Debbuild refactored; README installation and usage steps revised.

## [1.0.4] – 2026-09-30
- Attest mode added to the provisioner (`jp`).

## [1.0.3] – 2026-09-29
- Provisioner ported from Python to Go.

## [1.0.2] – 2026-02-05
- Dependency on Marblerun removed; Jane now compiles and runs on any platform.
- Documentation added.

## [1.0.1] – 2025-12-10
- Dockerfile fixed.

## [1.0] – 2025-10-16
- First binary release.
- REST API returns expected values correctly; provisioner safety checks.
- Provisioner build split from the rest of the debbuild scripts.

## [0.9.16] – 2025-09-22 to 2025-09-25
- Archiving structure recording the history of elements and expected values.
- Fixed provisioner zipapp generation and machine-id comparison in the sys rules.

## [0.9.15] – 2025-09-04 to 2025-09-20
- Provisioner added (Python zipapp), with debbuild support.
- REST API: get elements by tag.
- Graceful shutdown.

## [0.9.14] – 2025-08-28 to 2025-08-29
- RATSD protocol: working nonce for the chares call.

## [0.9.13.1] – 2025-07-29 to 2025-08-01
- TPM2 Quote fixed, PCR selection error checking, base64 fix in the TPM2 rules, nil-error crash in `GetExpectedValues` fixed.
- Session page shows duration.

## [0.9.13] – 2025-07-22
- Attestation of `/etc/machine-id`.

## [0.9.12.1] – 2025-07-17
- gzip middleware removed from the Web UI to ease nginx URL rewriting.

## [0.9.12] – 2025-04-16 to 2025-06-03
- rima added, with its own database, an extra endpoint and deb installation; later refactored.

## [0.9.11] – 2025-03-28 to 2025-04-13
- TPM2 Quote support with PCR selections, displayed in the Web UI.
- Attestation rules for TPM2 quotes.
- Tarzan PCR collector handles missing banks (e.g. SHA384/512).

## [0.9.10] – 2025-01-31 to 2025-03-27
- New PCR handling.

## [0.9.9] – 2025-01-15
- RATSD support, with standard intents for testing.

## [0.9.8] – 2025-01-04 to 2025-01-07
- LCARS-style interface, stardate calculation and XML output from the REST API.
- Shell scripts updated for new schemas.

## [0.9.7] – 2024-12-16 to 2024-12-18
- TPM test tooling (EK, AK, evictcontrol) and experimental Tantor agent with TPM provisioning.

## [0.9.6] – 2024-12-11
- Multiple endpoints per element.

## [0.9.5] – 2024-12-01 to 2024-12-07
- Deb packaging (debbuild), RPMs via alien, Makefiles; go vet clean-up.

## [0.9.4] – 2024-11-29
- UEFI efivars collection; standard intent loading refactored.

## [0.9.3] – 2024-11-19 to 2024-11-22
- PCR digests and expected values use base64 throughout.
- More help pages, updated claim page, attest-and-verify scripting.
- Opaque object descriptions for PCRs and firmware quotes.

## [0.9.2] – 2024-11-10
- New expected values page; opaque objects.

## [0.9.1] – 2024-11-07 to 2024-11-09
- New element form; loading of standard intents, with more intents added.

## [0.9.0] – 2024-06-30
- Initial upload; trust agent renamed from ta10 to tarzan (2024-07-06).
