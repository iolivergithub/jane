// SPDX-FileCopyrightText: (C) 2026 Ian Oliver
// SPDX-License-Identifier: BSD-3-Clause-Clear

// Package eat is the EAT service: attestation result tokens (EAR, draft-ietf-rats-ear) for
// closed sessions, signed with a key of its own. It is a front end like the REST API, the Web UI
// and x3270, on its own port, and shares no handlers with them. It only reads from Jane's core and
// writes log entries. See docs/eat.md.
//
// There is no decision logic: every token says ear.status "none" (AR4SI: no claim about
// trustworthiness is made), and the results are carried as they are. Trust decisions, when they
// come, belong here and not in Jane's core.
package eat

import (
	"crypto/tls"
	"fmt"
	"net/http"
	"time"

	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"

	"a10/auth"
	"a10/configuration"
	"a10/logging"
	"a10/signing"

	"context"
)

const PREFIX = ""

// Token lifetimes in seconds when eat: defaultttl:, eat: maxttl: and eat: maxsessionage: are missing.
const (
	defaultDefaultTTL    = 900
	defaultMaxTTL        = 3600
	defaultMaxSessionAge = 3600
)

// The token signing key (eat: signingkey:), separate from the footer key.
var tokenKey *signing.Key

// Version and build of janeserver, for ear.verifier-id; set by SetSystemInfo.
var (
	version = "unknown"
	build   = "unknown"
)

// SetSystemInfo records janeserver's version and build for the tokens' ear.verifier-id.
func SetSystemInfo(v, b string) {
	version, build = v, b
}

// Configured reports whether the configuration has an eat: section with a port.
func Configured() bool {
	return configuration.ConfigData.EAT.Port != ""
}

// ttls returns the default and maximum token lifetimes in seconds. A default above the
// maximum is lowered to it.
func ttls() (int, int) {
	def, max := configuration.ConfigData.EAT.DefaultTTL, configuration.ConfigData.EAT.MaxTTL
	if max <= 0 {
		max = defaultMaxTTL
	}
	if def <= 0 {
		def = defaultDefaultTTL
	}
	if def > max {
		def = max
	}
	return def, max
}

// maxSessionAge is how long after its evidence was collected a session may be vouched for
// (eat: maxsessionage:); 0 means no limit.
func maxSessionAge() time.Duration {
	a := configuration.ConfigData.EAT.MaxSessionAge
	switch {
	case a == nil:
		return defaultMaxSessionAge * time.Second
	case *a <= 0:
		return 0
	}
	return time.Duration(*a) * time.Second
}

func StartEATService(ctx context.Context) {
	if !Configured() {
		msg := "EAT service not started: no eat: port: in the configuration"
		logging.MakeLogEntry("SYS", "startup", configuration.ConfigData.System.Name, "EAT", msg)
		fmt.Println("JANE: " + msg)
		return
	}

	// the token signing key; a key that cannot be loaded is a configuration error (#161)
	k, err := signing.LoadKey(configuration.ConfigData.EAT.SigningKey, "EAT token", "eat: signingkey:")
	if err != nil {
		msg := fmt.Sprintf("EAT token signing key (eat: signingkey:): %v", err)
		logging.MakeLogEntry("SYS", "startup/FAILED", configuration.ConfigData.System.Name, "EAT", msg)
		configuration.ConfigErrorExit("%v", msg)
	}
	tokenKey = k

	router := echo.New()

	router.HideBanner = true
	// Client addresses (logs, login limits) come from the connection itself, not
	// from X-Forwarded-For/X-Real-IP headers, which any client can set (#89).
	router.IPExtractor = echo.ExtractIPDirect()

	// A panic in a handler gives the client a 500 and its stack on stdout (the journal),
	// instead of a dropped connection (#167). First, so it covers the other middleware too.
	router.Use(middleware.Recover())
	router.Use(middleware.CORSWithConfig(middleware.CORSConfig{
		Skipper:      middleware.DefaultSkipper,
		AllowOrigins: []string{"*"},
		AllowMethods: []string{http.MethodGet, http.MethodHead, http.MethodPost},
	}))

	// API key authentication, the same keys as the REST API (auth/restkeys.go),
	// only active if auth: eat: is true in the configuration
	router.Use(auth.EATMiddleware())

	//setup endpoints
	setupEATEndpoints(router)

	//get configuration data
	crt := configuration.ConfigData.EAT.Crt
	key := configuration.ConfigData.EAT.Key
	usehttp := configuration.ConfigData.EAT.UseHTTP
	listenon := configuration.ConfigData.EAT.ListenOn
	port := configuration.ConfigData.EAT.Port
	addr := configuration.ListenAddress(listenon, port)

	def, max := ttls()
	age := "no limit"
	if a := maxSessionAge(); a > 0 {
		age = fmt.Sprintf("%vs", int(a.Seconds()))
	}
	msg := fmt.Sprintf("EAT tokens signed with %v key %v; lifetime default %vs, maximum %vs; session age limit %v", tokenKey.Alg(), tokenKey.Kid(), def, max, age)
	logging.MakeLogEntry("SYS", "startup", configuration.ConfigData.System.Name, "EAT", msg)

	//start the server
	if usehttp == true {
		msg := fmt.Sprintf("EAT HTTP mode starting, listening on %v at %v.", listenon, port)
		logging.MakeLogEntry("SYS", "startup", configuration.ConfigData.System.Name, "EAT", msg)
		go func() {
			if err := router.Start(addr); err != nil && err != http.ErrServerClosed {
				msg := fmt.Sprintf("EAT HTTP failed to start on %v: %v", addr, err)
				logging.MakeLogEntry("SYS", "startup/FAILED", configuration.ConfigData.System.Name, "EAT", msg)
				router.Logger.Fatal(msg) // exit 1: may be temporary (e.g. port in use), systemd restarts Jane
			}
		}()
	} else {
		msg := fmt.Sprintf("EAT HTTPS mode starting, listening on %v at %v.", listenon, port)
		logging.MakeLogEntry("SYS", "startup", configuration.ConfigData.System.Name, "EAT", msg)
		go func() {
			// As the REST API: TLS 1.3 only, so that Go's default hybrid post-quantum key
			// exchange (X25519MLKEM768) is always available (#163).
			cert, err := tls.LoadX509KeyPair(crt, key)
			if err != nil {
				// a configuration error: exit 78, not restarted by systemd (#161)
				msg := fmt.Sprintf("EAT HTTPS cannot load TLS certificate %v and key %v: %v", crt, key, err)
				logging.MakeLogEntry("SYS", "startup/FAILED", configuration.ConfigData.System.Name, "EAT", msg)
				configuration.ConfigErrorExit("%v", msg)
			}
			router.TLSServer.Addr = addr
			router.TLSServer.TLSConfig = &tls.Config{
				MinVersion:   tls.VersionTLS13,
				Certificates: []tls.Certificate{cert},
				NextProtos:   []string{"h2"}, // as router.StartTLS
			}
			if err := router.StartServer(router.TLSServer); err != nil && err != http.ErrServerClosed {
				msg := fmt.Sprintf("EAT HTTPS failed to start on %v: %v", addr, err)
				logging.MakeLogEntry("SYS", "startup/FAILED", configuration.ConfigData.System.Name, "EAT", msg)
				router.Logger.Fatal(msg) // exit 1: may be temporary (e.g. port in use), systemd restarts Jane
			}
		}()
	}

	// Wait for interrupt signal to gracefully shut down the server with a timeout of 10 seconds.
	<-ctx.Done()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := router.Shutdown(ctx); err != nil {
		router.Logger.Fatal(err)
	}
	logging.MakeLogEntry("SYS", "shutdown", configuration.ConfigData.System.Name, "EAT", "EAT graceful shutdown")
}

func setupEATEndpoints(router *echo.Echo) {
	router.GET(PREFIX+"/", homepage)
	router.POST(PREFIX+"/ear/session/:sid", postSessionToken)
	router.POST(PREFIX+"/ear/verify", postVerify)
	router.GET(PREFIX+"/.well-known/jwks.json", getJWKS)
	router.GET(PREFIX+"/ear/jwks", redirectJWKS)
}
