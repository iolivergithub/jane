// SPDX-FileCopyrightText: (C) 2026 Ian Oliver
// SPDX-License-Identifier: BSD-3-Clause-Clear

module a10

go 1.27.0

// Library modules in this repository (lib/), used through replace so they
// are never downloaded
require (
	github.com/eclipse/paho.mqtt.golang v1.5.2
	github.com/google/go-eventlog v0.0.3
	github.com/google/go-tpm v0.9.8
	github.com/google/uuid v1.6.0
	github.com/iolivergithub/jane/lib/janeapi v0.0.0 // types and formats shared with jp over the REST API
	github.com/iolivergithub/jane/lib/localnames v0.0.0 // multicast DNS for <name>.local (#127)
	github.com/iolivergithub/jane/lib/uefi v0.0.0 // UEFI variables and measured state, shared with jp
	github.com/labstack/echo/v4 v4.16.6
	github.com/miekg/pkcs11 v1.1.2
	github.com/mitchellh/mapstructure v1.5.0
	github.com/racingmars/go3270 v0.9.13
	go.mongodb.org/mongo-driver v1.17.10
	golang.org/x/crypto v0.59.0
	golang.org/x/exp v0.0.0-20261007192929-f45ad48fbe92
	gopkg.in/yaml.v3 v3.0.1
)

require (
	github.com/golang/snappy v1.0.0 // indirect
	github.com/gorilla/websocket v1.5.3 // indirect
	github.com/klauspost/compress v1.20.1 // indirect
	github.com/labstack/gommon v0.5.0 // indirect
	github.com/mattn/go-colorable v0.1.16 // indirect
	github.com/mattn/go-isatty v0.0.24 // indirect
	github.com/montanaflynn/stats v0.13.0 // indirect
	github.com/pion/logging v0.2.4 // indirect
	github.com/pion/mdns/v2 v2.2.2 // indirect
	github.com/valyala/bytebufferpool v1.0.0 // indirect
	github.com/valyala/fasttemplate v1.2.2 // indirect
	github.com/xdg-go/pbkdf2 v1.0.0 // indirect
	github.com/xdg-go/scram v1.2.0 // indirect
	github.com/xdg-go/stringprep v1.0.4 // indirect
	github.com/youmark/pkcs8 v0.0.0-20240726163527-a2c0da244d78 // indirect
	golang.org/x/net v0.63.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/sys v0.50.0 // indirect
	golang.org/x/text v0.44.0 // indirect
	golang.org/x/time v0.16.0 // indirect
	google.golang.org/protobuf v1.34.2 // indirect
)

replace (
	github.com/iolivergithub/jane/lib/janeapi => ../lib/janeapi
	github.com/iolivergithub/jane/lib/localnames => ../lib/localnames
	github.com/iolivergithub/jane/lib/uefi => ../lib/uefi
)
