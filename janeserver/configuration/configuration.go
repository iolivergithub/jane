// SPDX-FileCopyrightText: (C) 2021 Nokia
// SPDX-FileCopyrightText: (C) 2024 Ian Oliver
// SPDX-License-Identifier: BSD-3-Clause-Clear

package configuration

import (
	"fmt"
	"io/ioutil"
	"net"
	"os"
	"time"

	"gopkg.in/yaml.v3"
)

// The configuration structure also gives the format of the YAML config file
//
// For example
//#Some general naming
//system:
//  name: ASVR_GO_1                             -- name of the ASVR system. Can be anything sensible
//
//#MongoDB Configuration
//database:
//  connection: mongodb://192.168.1.203:27017   -- connection string for the mongodb
//  name: test1                                 -- name of the database to use
//
//#MQTT Configuration
//messaging:
//  broker: 192.168.1.203                       -- IP address of the MQTT broker
//  port: 1883                                  -- Port to use, typically 1883
//
//#REST Interface Configuration
//rest:
//  port: 8520                                  -- Port to use for the REST API, default is 8520
//  listenOn: 0.0.0.0                           -- Which addresses to listen on, default is 0.0.0.0

//  crt: temporary.crt                          -- File containing the certificate to use for the HTTPS server
//  key: temporary.key                          -- File containing the private key for the HTTPS server
//  usehttp: true                               -- Use HTTP (true) instead of HTTPS. Default is false
//
//#EAT service (optional; attestation result tokens, see docs/eat.md)
//eat:
//  port: 8550                                  -- Port to use for the EAT service; if missing the service is not started
//  listenon: 0.0.0.0, crt, key, usehttp        -- as for rest:
//  signingkey: /etc/opt/jane/eat.key           -- PEM private key used to sign tokens (not the footer key). If missing,
//                                                 an ephemeral ML-DSA-65 key is generated at each start.
//  defaultttl: 900                             -- token lifetime in seconds when the request gives none
//  maxttl: 3600                                -- longest lifetime in seconds a request may ask for
//  maxsessionage: 3600                         -- seconds after a session closed during which tokens may be issued
//                                                 for it, and after which they expire; 0 = no limit
//
//#Footer signing (optional)
//signing:
//  keyfile: /etc/opt/jane/signing.key          -- PEM private key (PKCS#8, PKCS#1 or SEC1; ML-DSA, RSA, ECDSA or
//                                                 Ed25519) used to sign claim/result/session footers. If missing,
//                                                 an ephemeral ML-DSA-65 key is generated at each start.

type ConfigurationStruct struct {
	System struct {
		Name string
	}
	Database struct {
		Connection string
		Name       string
	}
	Messaging struct {
		Broker   string
		Port     uint16
		PortWS   uint16
		ClientID string
	}
	Rest struct {
		Port     string
		Crt      string
		Key      string
		UseHTTP  bool
		ListenOn string
	}
	Web struct {
		Port     string
		Crt      string
		Key      string
		UseHTTP  bool
		ListenOn string
	}
	X3270 struct {
		Port     string
		ListenOn string
	}
	// EAT service (attestation result tokens, services/eat); not started if Port is empty
	EAT struct {
		Port       string
		Crt        string
		Key        string
		UseHTTP    bool
		ListenOn   string
		SigningKey string // PEM private key for tokens, separate from the footer key; empty = ephemeral key
		DefaultTTL int    // seconds; token lifetime when the request gives none (default 900)
		MaxTTL     int    // seconds; longest lifetime a request may ask for (default 3600)
		// seconds after a session closed during which tokens may be issued for it, and after which
		// they expire; missing = 3600, 0 = no limit
		MaxSessionAge *int
	}
	Logging struct {
		LogFileLocation      string
		SessionUpdateLogging bool
	}
	Signing struct {
		KeyFile string // PEM private key for claim/result/session footers; empty = ephemeral key
	}
	Sessions struct {
		LongSession int // seconds; attestation sessions longer than this are flagged LONG SESSION (#98)
		// seconds between reloads of a session page while its profile run is
		// in progress (#137); missing means 2, 0 switches it off
		Refresh *int
	}
}

// Attestation sessions lasting longer than the configured sessions: longsession
// (seconds) are flagged LONG SESSION in the Web UI and x3270 (#98). Missing or 0
// means the default; anything under the minimum is raised to it.
const (
	defaultLongSession = 60
	minLongSession     = 30
)

// LongSession is the duration after which an attestation session counts as long.
func LongSession() time.Duration {
	n := defaultLongSession
	if ConfigData != nil && ConfigData.Sessions.LongSession != 0 {
		n = max(ConfigData.Sessions.LongSession, minLongSession)
	}
	return time.Duration(n) * time.Second
}

// SessionRefresh is how often, in seconds, a session page reloads itself
// while its profile run is in progress (#137): sessions: refresh in
// config.yaml, 2 if missing, 0 = never.
func SessionRefresh() int {
	if ConfigData == nil || ConfigData.Sessions.Refresh == nil {
		return 2
	}
	return max(*ConfigData.Sessions.Refresh, 0)
}

// ExitConfigError is Jane's exit status for a configuration error that a restart cannot
// fix: configuration file, footer signing key, TLS certificate or key (#161). 78 is EX_CONFIG
// from sysexits.h; jane.service has RestartPreventExitStatus=78, so systemd does not restart
// Jane after it. Other failures exit with 1 and are restarted.
const ExitConfigError = 78

// ConfigErrorExit prints a configuration error to stderr (the journal under systemd) and
// exits with ExitConfigError.
func ConfigErrorExit(format string, a ...any) {
	fmt.Fprintf(os.Stderr, "JANE: configuration error: "+format+"\n", a...)
	os.Exit(ExitConfigError)
}

// The exported variable for accessing the configuration structure
var ConfigData *ConfigurationStruct

// The function that reads the configuraiton file and sets up the configuration structure
//
// If the file is unavailable or unparsable Jane exits with ExitConfigError (#161).
// There is no need to continue if the configuration is borked.
func SetupConfiguration(f string) {
	fmt.Println("JANE: Configuration file location: ", f)

	configFile, err := ioutil.ReadFile(f)
	if err != nil {
		ConfigErrorExit("cannot read configuration file %v: %v", f, err)
	}

	err = yaml.Unmarshal(configFile, &ConfigData)
	if err != nil {
		ConfigErrorExit("cannot parse configuration file %v: %v", f, err)
	}
	if n := ConfigData.Sessions.LongSession; n != 0 && n < minLongSession {
		fmt.Printf("JANE: WARNING: sessions: longsession: %d is below the minimum; using %d seconds\n", n, minLongSession)
	}
}

// ListenAddress joins a listenon address and a port for net.Listen and the
// Web/REST servers. An empty listenon means all interfaces, as before the
// setting was honoured.
func ListenAddress(listenOn, port string) string {
	return net.JoinHostPort(listenOn, port)
}
