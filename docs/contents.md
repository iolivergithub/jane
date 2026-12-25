<!--
SPDX-FileCopyrightText: (C) 2026 Ian Oliver
SPDX-License-Identifier: BSD-3-Clause-Clear
-->

# Jane documentation

Jane is a remote attestation engine: it holds known-good values for machines (elements), asks their trust agents for evidence, and checks it with rules. tarzan is its trust agent, jp registers and attests an element, addjaneuser manages Jane's users.

## Start here

1. [Quick start](quickstart.md): one Debian machine from nothing to its first attestation, with the defaults (no keys, no logins).
2. [Getting started](gettingstarted.md): a tour of the Web UI: elements, sessions, claims, results, expected values, rules.
3. [Hardening](hardening.md): TLS, logins, database and broker accounts, secrets, tarzan, the systemd sandbox. Read before exposing Jane to a network.
4. [Cryptography](cryptography.md): every algorithm Jane, tarzan and the tools use, and where Jane stands on post-quantum cryptography.

## Reference

- [Architecture](architecture.md): the parts of Jane, the data model and how they fit together, in brief.

**Installing and running**

- [Installing with dpkg/apt](deb.md): what the packages install, upgrade and removal, running under systemd.
- [Containers](containers.md): an all-in-one image (Jane, MongoDB, Mosquitto) and a `kubectl apply` file, for a quick start.
- [Running Jane, tarzan and jp](running.md): every option, flag and environment variable; running by hand and on other systems.
- [jp, the provisioner](jp.md): create, update and attest, the flags and when to use them, the provisioning file.
- [jp_extract, the element extractor](jp_extract.md): copying an element with its expected values, claims, results, sessions and log entries into a file, and deleting it from Jane.
- [jane-forensics, element forensics](jane-forensics.md): an element's history as an HTML timeline, showing when its PCRs, UEFI variables, expected values, intents or results changed.
- [Attestation profiles](attestationprofiles.md): profiles stored on elements, running them (REST, Web UI, `jp remoteattest`), following relationships, what a run records.
- [The provisioning language](provisioning.md): every key of a provisioning file, rules and parameters, variables and their scope, attestation profiles and follow.
- [Authentication](authentication.md): logins for the Web UI, REST API and x3270, and Jane's users.
- [The EAT service](eat.md): signed, time-limited attestation result tokens (EAR) for closed sessions, and checking them.
- [Compiling](compiling.md): building from source, tests, building the packages.

**Data structures**

- [Elements](elements.md): the machines or other things being attested.
- [Intents](intents.md): what to ask a trust agent for. [Standard intents](standardintents.md): the common set shipped with Jane.
- [Standard opaque objects](standardobjects.md): the published set of opaque objects, and loading it.
- [Expected values](expectedvalues.md): the known-good values rules compare with.
- [Claims](claims.md): what a trust agent returned, with its context.
- [Results](results.md): a rule's verdict on a claim.
- [Sessions](sessions.md): claims and results of one piece of work.
- [Data model](datamodels.md): how they link.
- [Register names](registernames.md): names of TPM PCRs and confidential computing registers, and how an element chooses its scheme.

**Attestation and verification**

- [Functions](functions.md): each intent function's parameters and results.
- [Protocols](protocols.md): how Jane talks to trust agents.
- [Trust agents](trustagents.md): tarzan, ratsd, and writing your own.
- [Rules](rules.md): every rule, what it checks and what it needs.
- [Signing](signing.md): the signed footers on claims, results and sessions.
- [Cryptography](cryptography.md): the algorithms in use, the post-quantum statement and requirements.

## Appendices

- [History](history.md)
- [Publications](publications.md)
- [Changelog](../CHANGELOG.md)
