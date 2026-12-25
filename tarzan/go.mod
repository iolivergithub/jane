// SPDX-FileCopyrightText: (C) 2026 Ian Oliver
// SPDX-License-Identifier: BSD-3-Clause-Clear

module ta10

go 1.26.0

require (
	github.com/0x5a17ed/itkit v0.7.0
	github.com/0x5a17ed/uefi v0.7.0
	github.com/google/go-tpm v0.9.8
	github.com/google/uuid v1.6.0
	github.com/labstack/echo/v4 v4.16.6
)

require (
	github.com/labstack/gommon v0.5.0 // indirect
	github.com/mattn/go-colorable v0.1.16 // indirect
	github.com/mattn/go-isatty v0.0.24 // indirect
	github.com/spf13/afero v1.15.0 // indirect
	github.com/valyala/bytebufferpool v1.0.0 // indirect
	github.com/valyala/fasttemplate v1.2.2 // indirect
	go.uber.org/multierr v1.11.0 // indirect
	golang.org/x/crypto v0.58.0 // indirect
	golang.org/x/exp v0.0.0-20261007192929-f45ad48fbe92 // indirect
	golang.org/x/net v0.62.0 // indirect
	golang.org/x/sys v0.51.0
	golang.org/x/text v0.43.0 // indirect
	golang.org/x/time v0.16.0 // indirect
)

// Library modules in this repository (lib/), used through replace so they
// are never downloaded
require (
	github.com/iolivergithub/jane/lib/machineid v0.0.0 // machine ID, the same as jp records
	github.com/iolivergithub/jane/lib/tpmopen v0.0.0 // opening a TPM, shared with jp
)

replace (
	github.com/iolivergithub/jane/lib/machineid => ../lib/machineid
	github.com/iolivergithub/jane/lib/tpmopen => ../lib/tpmopen
)
