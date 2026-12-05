package configuration

import (
	"fmt"
	"io/ioutil"
	"net"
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

// The exported variable for accessing the configuration structure
var ConfigData *ConfigurationStruct

// The function that reads the configuraiton file and sets up the configuration structure
//
// If the file is unavailable or in unparsable then this function will panic and exit.
// There is no need to continue if the configuration is borked.
func SetupConfiguration(f string) {
	fmt.Println("JANE: Configuration file location: ", f)

	configFile, err := ioutil.ReadFile(f)
	if err != nil {
		panic(fmt.Sprintf("Configuration file missing. Exiting with error %v", err.Error()))
	}

	err = yaml.Unmarshal(configFile, &ConfigData)
	if err != nil {
		panic(fmt.Sprintf("Unable to parse configuration file. Exiting with error %v", err.Error()))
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
