// SPDX-FileCopyrightText: (C) 2026 Ian Oliver
// SPDX-License-Identifier: BSD-3-Clause-Clear

module jane-forensics

go 1.26.0

require github.com/google/go-eventlog v0.0.3

require (
	github.com/google/go-tpm v0.9.0 // indirect
	golang.org/x/sys v0.51.0 // indirect
	google.golang.org/protobuf v1.34.2 // indirect
)

// Library modules in this repository (lib/), used through replace so they
// are never downloaded
require (
	github.com/iolivergithub/jane/lib/janeapi v0.0.0 // API key format, shared with Jane and jp
	github.com/iolivergithub/jane/lib/uefi v0.0.0 // UEFI variables and measured state, as the rules read them
)

replace (
	github.com/iolivergithub/jane/lib/janeapi => ../lib/janeapi
	github.com/iolivergithub/jane/lib/uefi => ../lib/uefi
)
