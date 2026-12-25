// SPDX-FileCopyrightText: (C) 2021 Nokia
// SPDX-FileCopyrightText: (C) 2024 Ian Oliver
// SPDX-FileContributor: Thore Sommer
// SPDX-License-Identifier: BSD-3-Clause-Clear

package restapi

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

	"context"
)

const PREFIX = ""

//const PREFIX="/v3"

func StartRESTInterface(ctx context.Context) {
	router := echo.New()

	router.HideBanner = true
	// Client addresses (logs, login limits) come from the connection itself, not
	// from X-Forwarded-For/X-Real-IP headers, which any client can set (#89).
	router.IPExtractor = echo.ExtractIPDirect()

	// A panic in a handler gives the client a 500 and its stack on stdout (the journal),
	// instead of a dropped connection (#167). First, so it covers the other middleware too.
	router.Use(middleware.Recover())

	//not necessary, but I will keep this here because this is now my example of how to use middlewares
	//in echo, plus the import declaration above
	router.Use(middleware.GzipWithConfig(middleware.GzipConfig{Level: 5}))
	router.Use(middleware.CORSWithConfig(middleware.CORSConfig{
		Skipper:      middleware.DefaultSkipper,
		AllowOrigins: []string{"*"},
		AllowMethods: []string{http.MethodGet, http.MethodHead, http.MethodPut, http.MethodPatch, http.MethodPost, http.MethodDelete},
	}))
	//router.Use(middleware.Logger())

	// API key authentication (auth/restkeys.go), only active if auth.rest is true in the configuration
	router.Use(auth.RESTMiddleware())

	//setup endpoints
	setupStatusEndpoints(router)
	setUpOperationEndpoints(router)
	setupAuxillaryOperationEndpoints(router)
	setupAttestationEndpoints(router)
	setUpLoggingEndpoints(router)

	//get configuration data
	crt := configuration.ConfigData.Rest.Crt
	key := configuration.ConfigData.Rest.Key
	usehttp := configuration.ConfigData.Rest.UseHTTP
	listenon := configuration.ConfigData.Rest.ListenOn
	port := configuration.ConfigData.Rest.Port
	addr := configuration.ListenAddress(listenon, port)

	//start the server
	if usehttp == true {
		msg := fmt.Sprintf("REST HTTP mode starting, listening on %v at %v.", listenon, port)
		logging.MakeLogEntry("SYS", "startup", configuration.ConfigData.System.Name, "RESTAPI", msg)
		go func() {
			if err := router.Start(addr); err != nil && err != http.ErrServerClosed {
				msg := fmt.Sprintf("REST HTTP failed to start on %v: %v", addr, err)
				logging.MakeLogEntry("SYS", "startup/FAILED", configuration.ConfigData.System.Name, "RESTAPI", msg)
				router.Logger.Fatal(msg) // exit 1: may be temporary (e.g. port in use), systemd restarts Jane
			}
		}()
	} else {
		msg := fmt.Sprintf("REST HTTPS mode starting, listening on %v at %v.", listenon, port)
		logging.MakeLogEntry("SYS", "startup", configuration.ConfigData.System.Name, "RESTAPI", msg)
		go func() {
			// Not router.StartTLS: it replaces any tls.Config. TLS 1.3 only, so that Go's default
			// hybrid post-quantum key exchange (X25519MLKEM768) is always available (#163).
			cert, err := tls.LoadX509KeyPair(crt, key)
			if err != nil {
				// a configuration error: exit 78, not restarted by systemd (#161)
				msg := fmt.Sprintf("REST HTTPS cannot load TLS certificate %v and key %v: %v", crt, key, err)
				logging.MakeLogEntry("SYS", "startup/FAILED", configuration.ConfigData.System.Name, "RESTAPI", msg)
				configuration.ConfigErrorExit("%v", msg)
			}
			router.TLSServer.Addr = addr
			router.TLSServer.TLSConfig = &tls.Config{
				MinVersion:   tls.VersionTLS13,
				Certificates: []tls.Certificate{cert},
				NextProtos:   []string{"h2"}, // as router.StartTLS
			}
			if err := router.StartServer(router.TLSServer); err != nil && err != http.ErrServerClosed {
				msg := fmt.Sprintf("REST HTTPS failed to start on %v: %v", addr, err)
				logging.MakeLogEntry("SYS", "startup/FAILED", configuration.ConfigData.System.Name, "RESTAPI", msg)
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
	msg := fmt.Sprintf("RESI API graceful shutdown")
	logging.MakeLogEntry("SYS", "shutdown", configuration.ConfigData.System.Name, "RESTAPI", msg)

}

func setUpOperationEndpoints(router *echo.Echo) {
	router.GET(PREFIX+"/elements", getElements)
	router.GET(PREFIX+"/element/:itemid", getElement)
	router.GET(PREFIX+"/elements/name/:name", getElementsByName)
	router.GET(PREFIX+"/elements/tag/:tag", getElementsByTag)
	router.POST(PREFIX+"/element", postElement)
	router.PUT(PREFIX+"/element", putElement)
	router.DELETE(PREFIX+"/element/:itemid", deleteElement)
	router.GET(PREFIX+"/element/:itemid/relationships", getElementRelationships)
	router.POST(PREFIX+"/element/:itemid/relationships", postElementRelationship)
	router.DELETE(PREFIX+"/element/:itemid/relationships/:relationshiptype/:target", deleteElementRelationship)
	router.PUT(PREFIX+"/element/:itemid/attestationprofile/:name", putAttestationProfile)
	router.POST(PREFIX+"/element/:itemid/runprov", postRunProfile)
	router.POST(PREFIX+"/element/:itemid/runprov/:name", postRunProfile)

	router.GET(PREFIX+"/intents", getIntents)
	router.GET(PREFIX+"/intent/:itemid", getIntent)
	router.GET(PREFIX+"/intents/name/:name", getIntentsByName)
	router.POST(PREFIX+"/intent", postIntent)
	router.PUT(PREFIX+"/intent", putIntent)
	router.DELETE(PREFIX+"/intent/:itemid", deleteIntent)

	router.GET(PREFIX+"/expectedValues", getExpectedValues)
	router.GET(PREFIX+"/expectedValue/:itemid", getExpectedValue)
	router.GET(PREFIX+"/expectedValues/name/:name", getExpectedValuesByName)
	router.GET(PREFIX+"/expectedValues/element/:itemid", getExpectedValuesByElement)
	router.GET(PREFIX+"/expectedValues/intent/:itemid", getExpectedValuesByPolicy)
	router.GET(PREFIX+"/expectedValue/:eid/:pid/:epn", getExpectedValueByElementAndPolicy)

	router.POST(PREFIX+"/expectedValue", postExpectedValue)
	router.PUT(PREFIX+"/expectedValue", putExpectedValue)
	router.DELETE(PREFIX+"/expectedValue/:itemid", deleteExpectedValue)

	router.GET(PREFIX+"/claims", getClaims)
	router.GET(PREFIX+"/claim/:itemid", getClaim)
	router.GET(PREFIX+"/claims/element/:itemid", getClaimsByElementID)
	router.POST(PREFIX+"/claim", postClaim)

	router.GET(PREFIX+"/results", getResults)
	router.GET(PREFIX+"/result/:itemid", getResult)
	router.GET(PREFIX+"/results/element/:itemid", getResultsByElementID)
	router.POST(PREFIX+"/result", postResult)

	router.GET(PREFIX+"/sessions", getSessions)
	router.GET(PREFIX+"/session/:itemid", getSession)
	router.GET(PREFIX+"/sessions/parent/:itemid", getSessionsByParent)
	router.POST(PREFIX+"/session", postSession)
	router.DELETE(PREFIX+"/session/:itemid", deleteSession)

	router.PUT(PREFIX+"/session/:sid/claim/:cid", putSessionClaim)
	router.PUT(PREFIX+"/session/:sid/result/:rid", putSessionResult)

}

func setupAuxillaryOperationEndpoints(router *echo.Echo) {
	router.GET(PREFIX+"/protocols", getProtocols)
	router.GET(PREFIX+"/protocol/:name", getProtocol)

	router.GET(PREFIX+"/rules", getRules)
	router.GET(PREFIX+"/rule/:name", getRule)

	router.GET(PREFIX+"/opaqueobjects", getOpaqueObjects)
	router.GET(PREFIX+"/pcrnames", getPCRNames)
	router.GET(PREFIX+"/pcrname/:key", getPCRName)
	router.GET(PREFIX+"/opaqueobject/:value", getOpaqueObjectByValue)
	router.POST(PREFIX+"/opaqueobject", postOpaqueObject)
	router.PUT(PREFIX+"/opaqueobject", putOpaqueObject)
	router.DELETE(PREFIX+"/opaqueobject/:value", deleteOpaqueObject)

}

func setupAttestationEndpoints(router *echo.Echo) {
	router.POST(PREFIX+"/attest", postAttest)
	router.POST(PREFIX+"/verify", postVerify)
}

func setupStatusEndpoints(router *echo.Echo) {
	router.GET(PREFIX+"/", homepage)
	router.GET(PREFIX+"/config", config)
	router.GET(PREFIX+"/health", health)
}

func setUpLoggingEndpoints(router *echo.Echo) {
	//other endpoint will be put here
	router.GET(PREFIX+"/log", getLogEntries)
	router.GET(PREFIX+"/log/since", getLogEntriesSince)
}

type homepageData struct {
	Name           string `json:"name" xml:"name"`
	WelcomeMessage string `json:"welcomeMessage" xml:"welcomeMessage"`
	Prefix         string `json:"prefix" xml:"prefix"`
}

func homepage(c echo.Context) error {
	h := homepageData{"Jane", "Croeso, Tervetuola, Welcome", PREFIX}

	return FormattedResponse(c, http.StatusOK, h)
}

func config(c echo.Context) error {
	return FormattedResponse(c, http.StatusOK, configuration.ConfigData)
}
