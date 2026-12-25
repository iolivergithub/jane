// SPDX-FileCopyrightText: (C) 2026 Ian Oliver
// SPDX-License-Identifier: BSD-3-Clause-Clear

// Package auth provides authentication (who are you?) and authorisation (may you do this?)
// for Jane's Echo-based services.
//
// Everything to do with users, passwords, sessions and cookies lives in this package.
// The rest of the codebase touches it at only a few points:
//
//	janeserver.go                     auth.Initialise(configFile)
//	services/webui/initwebapi.go      auth.RegisterEndpoints(router); router.Use(auth.WebUIMiddleware())
//	services/restapi/initrestapi.go   router.Use(auth.RESTMiddleware())
//	services/eat/initeat.go           router.Use(auth.EATMiddleware())
//	services/webui/templates.go       "authEnabled": auth.WebEnabled   (shows the logout button)
//	services/x3270/session.go         auth.X3270Enabled, auth.Authenticate, auth.LogLogoff
//
// Configuration is read from an optional `auth:` section of the normal config.yaml.
// If that section is missing, authentication is disabled and Jane behaves exactly as before.
//
//	auth:
//	  web: true            # protect the Web UI (username and password)
//	  rest: false          # protect the REST API with API keys (restkeys.go)
//	  eat: false           # protect the EAT service with the same API keys (restkeys.go)
//	  x3270: false         # require a logon on the x3270 (tn3270) interface
//	  sessiontimeout: 30m  # sliding expiry of a Web UI login; idle timeout of an x3270 logon
package auth

import (
	"fmt"
	"os"
	"time"

	"gopkg.in/yaml.v3"

	"a10/configuration"
	"a10/logging"
)

// Config is the `auth:` section of config.yaml.
type Config struct {
	Web            bool          `yaml:"web"`
	Rest           bool          `yaml:"rest"`
	EAT            bool          `yaml:"eat"`
	X3270          bool          `yaml:"x3270"`
	SessionTimeout time.Duration `yaml:"sessiontimeout"`
}

const defaultSessionTimeout = 30 * time.Minute

// Package state. Set once by Initialise (or by tests) before any service starts.
var (
	cfg        Config
	users      UserStore
	sessions   SessionStore
	authoriser Authoriser = AllowAuthenticated{}

	// logEntry writes to Jane's normal log (database, MQTT and file). It is a variable so tests can replace it.
	logEntry = logging.MakeLogEntry
)

// Initialise reads the `auth:` section of the configuration file and sets up the
// user store and session store. It must be called after the datalayer is initialised
// and before the Web UI or REST services are started.
//
// As with the main configuration, an unreadable or unparsable file causes a panic.
func Initialise(configFile string) {
	cfg = readConfig(configFile)

	users = newMongoUserStore()
	sessions = newMemorySessionStore(cfg.SessionTimeout)

	msg := fmt.Sprintf("Authentication: web %v, rest %v, eat %v, x3270 %v, session timeout %v", cfg.Web, cfg.Rest, cfg.EAT, cfg.X3270, cfg.SessionTimeout)
	fmt.Println("JANE: " + msg)
	logEntry("SYS", "startup/AUTH", configuration.ConfigData.System.Name, "auth", msg)

	for _, warn := range startupWarnings(cfg, users) {
		fmt.Println("JANE: WARNING: " + warn)
		logEntry("SYS", "startup/AUTH", configuration.ConfigData.System.Name, "auth", warn)
	}
}

// startupWarnings lists configurations that are probably mistakes.
func startupWarnings(c Config, u UserStore) []string {
	var warns []string
	if c.Web || c.Rest || c.EAT || c.X3270 {
		if n, err := u.Count(); err != nil || n == 0 {
			warns = append(warns, fmt.Sprintf("Authentication is enabled but the %q collection has no users (err=%v); nobody will be able to log in", usersCollection, err))
		}
	}
	if c.Rest || c.EAT {
		if n, err := u.CountAPIKeys(); err != nil || n == 0 {
			warns = append(warns, "REST or EAT auth is on but no user has an API key: those interfaces are unusable; create one with addjaneuser --apikey")
		}
	}
	if c.Web && !c.X3270 {
		warns = append(warns, "The Web UI requires a login but the x3270 interface does not (auth: x3270: false); anyone who can reach its port can use it")
	}
	if cd := configuration.ConfigData; cd != nil {
		if c.Rest && cd.Rest.UseHTTP {
			warns = append(warns, "REST auth is on but the REST API uses plain HTTP (rest: usehttp: true): API keys are sent unencrypted")
		}
		if c.EAT && cd.EAT.Port != "" && cd.EAT.UseHTTP {
			warns = append(warns, "EAT auth is on but the EAT service uses plain HTTP (eat: usehttp: true): API keys are sent unencrypted")
		}
		if c.Web && cd.Web.UseHTTP {
			warns = append(warns, "Web UI logins are on but the Web UI uses plain HTTP (web: usehttp: true): passwords and session cookies are sent unencrypted")
		}
	}
	return warns
}

// readConfig reads only the `auth:` section of the configuration file; the rest of the file
// is ignored, so the main configuration package needs no knowledge of authentication.
func readConfig(configFile string) Config {
	raw, err := os.ReadFile(configFile)
	if err != nil {
		configuration.ConfigErrorExit("auth: cannot read configuration file %v: %v", configFile, err) // #161
	}

	var wrapper struct {
		Auth *Config `yaml:"auth"`
	}
	if err := yaml.Unmarshal(raw, &wrapper); err != nil {
		configuration.ConfigErrorExit("auth: cannot parse the auth section of %v: %v", configFile, err) // #161
	}

	c := Config{}
	if wrapper.Auth != nil {
		c = *wrapper.Auth
	}
	if c.SessionTimeout <= 0 {
		c.SessionTimeout = defaultSessionTimeout
	}
	return c
}

// WebEnabled reports whether the Web UI requires a login.
// It is exposed to the Web UI templates so that the logout button only appears when it means something.
func WebEnabled() bool { return cfg.Web }

// RESTEnabled reports whether the REST API requires an API key.
func RESTEnabled() bool { return cfg.Rest }

// SetAuthoriser replaces the authorisation policy. The default allows any authenticated user to do anything.
func SetAuthoriser(a Authoriser) { authoriser = a }

// EATEnabled reports whether the EAT service requires an API key.
func EATEnabled() bool { return cfg.EAT }

// X3270Enabled reports whether the x3270 interface requires a logon.
func X3270Enabled() bool { return cfg.X3270 }

// SessionTimeout is how long a login may go unused before it expires.
func SessionTimeout() time.Duration { return cfg.SessionTimeout }

// Authenticate checks a username and password for an interface other than the
// Web UI (which has its own handlers), and logs the attempt as the Web UI does.
// via names the interface ("x3270") and remote the client's address.
// An address with too many recent failures is refused without checking (#89).
func Authenticate(username, password, via, remote string) bool {
	if !loginAllowed(username, via, remote) {
		return false
	}
	if users == nil || !users.Authenticate(username, password) {
		failures.fail(remote)
		logEntry("AUTH", "login/FAIL", username, "user", fmt.Sprintf("failed %s login from %s", via, remote))
		return false
	}
	logEntry("AUTH", "login/OK", username, "user", fmt.Sprintf("%s login from %s", via, remote))
	return true
}

// loginAllowed reports whether remote may try a password now, logging a refusal.
func loginAllowed(username, via, remote string) bool {
	if isBlocked, _ := failures.blocked(remote); isBlocked {
		logEntry("AUTH", "login/BLOCKED", username, "user", fmt.Sprintf("%s login from %s refused: too many failed attempts", via, remote))
		return false
	}
	return true
}

// LogLogoff records the end of a login made through Authenticate. reason is
// e.g. "logoff", "exit", "disconnected" or "timed out".
func LogLogoff(username, via, remote, reason string) {
	logEntry("AUTH", "logout", username, "user", fmt.Sprintf("%s %s from %s", via, reason, remote))
}
