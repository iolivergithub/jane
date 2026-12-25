// SPDX-FileCopyrightText: (C) 2021 Nokia
// SPDX-FileCopyrightText: (C) 2024 Ian Oliver
// SPDX-FileContributor: Thore Sommer
// SPDX-License-Identifier: BSD-3-Clause-Clear

package webui

import (
	"crypto/tls"
	"embed"
	"fmt"
	"html/template"
	"io"
	"net/http"
	"time"

	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"

	"a10/auth"
	"a10/configuration"
	"a10/logging"

	"context"
)

// file embedding
//
//go:embed templates/*.html
var WPFS embed.FS

// favicon and other static files, served without login (see auth.WebUIMiddleware)
//
//go:embed static/*
var staticFS embed.FS

const PREFIX = ""
const T = "templates/"

type TemplateRegistry struct {
	templates map[string]*template.Template
}

func (t *TemplateRegistry) Render(w io.Writer, name string, data interface{}, c echo.Context) error {
	tmpl, ok := t.templates[name]
	if !ok {
		return fmt.Errorf("Error rendering %v with %v\n", name, data)
	}

	// Bind per-request template functions (e.g. currentUser) to a copy of the page template.
	// The registered templates are never executed directly, so they can always be cloned.
	page, err := tmpl.Clone()
	if err != nil {
		return err
	}
	return page.Funcs(auth.RequestTemplateFuncs(c)).ExecuteTemplate(w, "base.html", data)
}

func StartWebUI(ctx context.Context) {
	templates := parseTemplates(templateFunctions())

	// Create the router
	router := echo.New()

	router.HideBanner = true
	// Client addresses (logs, login limits) come from the connection itself, not
	// from X-Forwarded-For/X-Real-IP headers, which any client can set (#89).
	router.IPExtractor = echo.ExtractIPDirect()
	router.Renderer = &TemplateRegistry{
		templates: templates,
	}

	// Middlewares
	// A panic in a handler gives the client a 500 and its stack on stdout (the journal),
	// instead of a dropped connection (#167). First, so it covers the other middleware too.
	router.Use(middleware.Recover())
	router.Use(middleware.Logger())
	router.Use(middleware.Secure())

	// Login required for everything; /login and /logout are provided by the auth package
	auth.RegisterEndpoints(router)
	router.Use(auth.WebUIMiddleware())

	//Ignore this as it causes issues with nginx and rewriting of URLs
	//Easier to let nginx deal with this anyway
	//router.Use(middleware.GzipWithConfig(middleware.GzipConfig{Level: 5}))

	//setup endpoints
	setupStaticEndpoints(router)
	setupHomeEndpoints(router)
	setUpDisplayEndpoints(router)
	setUpAttestationEndpoints(router)
	setupEditEndpoints(router)

	//get configuration data
	crt := configuration.ConfigData.Web.Crt
	key := configuration.ConfigData.Web.Key
	usehttp := configuration.ConfigData.Web.UseHTTP
	listenon := configuration.ConfigData.Web.ListenOn
	port := configuration.ConfigData.Web.Port
	addr := configuration.ListenAddress(listenon, port)

	//start the server
	if usehttp == true {
		msg := fmt.Sprintf("WEB UI HTTP mode starting, listening on %v at %v.", listenon, port)
		logging.MakeLogEntry("SYS", "startup", configuration.ConfigData.System.Name, "WEBUI", msg)
		go func() {
			if err := router.Start(addr); err != nil && err != http.ErrServerClosed {
				msg := fmt.Sprintf("WEB UI HTTP failed to start on %v: %v", addr, err)
				logging.MakeLogEntry("SYS", "startup/FAILED", configuration.ConfigData.System.Name, "WEBUI", msg)
				router.Logger.Fatal(msg) // exit 1: may be temporary (e.g. port in use), systemd restarts Jane
			}
		}()
	} else {
		msg := fmt.Sprintf("WEB UI HTTPS mode starting, listening on %v at %v.", listenon, port)
		logging.MakeLogEntry("SYS", "startup", configuration.ConfigData.System.Name, "WEBUI", msg)
		go func() {
			// Not router.StartTLS: it replaces any tls.Config. TLS 1.3 only, so that Go's default
			// hybrid post-quantum key exchange (X25519MLKEM768) is always available (#163).
			cert, err := tls.LoadX509KeyPair(crt, key)
			if err != nil {
				// a configuration error: exit 78, not restarted by systemd (#161)
				msg := fmt.Sprintf("WEB UI HTTPS cannot load TLS certificate %v and key %v: %v", crt, key, err)
				logging.MakeLogEntry("SYS", "startup/FAILED", configuration.ConfigData.System.Name, "WEBUI", msg)
				configuration.ConfigErrorExit("%v", msg)
			}
			router.TLSServer.Addr = addr
			router.TLSServer.TLSConfig = &tls.Config{
				MinVersion:   tls.VersionTLS13,
				Certificates: []tls.Certificate{cert},
				NextProtos:   []string{"h2"}, // as router.StartTLS
			}
			if err := router.StartServer(router.TLSServer); err != nil && err != http.ErrServerClosed {
				msg := fmt.Sprintf("WEB UI HTTPS failed to start on %v: %v", addr, err)
				logging.MakeLogEntry("SYS", "startup/FAILED", configuration.ConfigData.System.Name, "WEBUI", msg)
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

	msg := fmt.Sprintf("WEB UI graceful shutdown")
	logging.MakeLogEntry("SYS", "shutdown", configuration.ConfigData.System.Name, "WEBUI", msg)
}

func setupEditEndpoints(router *echo.Echo) {
	router.GET(PREFIX+"/new/element", newElement)
	router.POST(PREFIX+"/new/element", processNewElement)

	router.POST(PREFIX+"/element/:itemid/relationships/add", processAddRelationship)
	router.POST(PREFIX+"/element/:itemid/relationships/remove", processRemoveRelationship)

	router.GET(PREFIX+"/new/intent", newIntent)
	router.POST(PREFIX+"/new/intent", processNewIntent)

	router.GET(PREFIX+"/new/expectedvalue", newExpectedValue)
	router.POST(PREFIX+"/new/expectedvalue", processNewExpectedValue)

	router.GET(PREFIX+"/loadstandardintents", loadstandardintents)
	router.GET(PREFIX+"/loadstandardobjects", loadstandardobjects)

	router.GET(PREFIX+"/new/opaqueobject", newOpaqueObject)
	router.POST(PREFIX+"/new/opaqueobject", processOpaqueObject)
}

func setupStaticEndpoints(router *echo.Echo) {
	router.StaticFS(PREFIX+"/static", echo.MustSubFS(staticFS, "static"))
	router.FileFS(PREFIX+"/favicon.ico", "static/favicon.ico", staticFS)
}

func setupHomeEndpoints(router *echo.Echo) {
	router.GET(PREFIX+"/", homepage)
	router.GET(PREFIX+"/help", helpredirect)
	router.GET(PREFIX+"/about", aboutpage)
	router.GET(PREFIX+"/history", historypage)
}

func setUpDisplayEndpoints(router *echo.Echo) {
	router.GET(PREFIX+"/elements", showElements)
	router.GET(PREFIX+"/elements/graph", showElementGraph)
	router.GET(PREFIX+"/element/:itemid", showElement)
	router.GET(PREFIX+"/element/:itemid/profile/:name", showProfile)
	router.POST(PREFIX+"/element/:itemid/profile/:name", processProfile)
	router.GET(PREFIX+"/intents", showIntents)
	router.GET(PREFIX+"/intent/:itemid", showIntent)
	router.GET(PREFIX+"/expectedvalues", showExpectedValues)
	router.GET(PREFIX+"/expectedvalue/:itemid", showExpectedValue)

	router.GET(PREFIX+"/claims", showClaims)
	router.GET(PREFIX+"/claim/:itemid", showClaim)

	router.GET(PREFIX+"/results", showResults)
	router.GET(PREFIX+"/result/:itemid", showResult)

	// sessions
	router.GET(PREFIX+"/sessions", showSessions)
	router.GET(PREFIX+"/session/:itemid", showSession)
	router.POST(PREFIX+"/session/:itemid/close", processSessionClose)

	// protocols

	router.GET(PREFIX+"/protocols", showProtocols)

	// opaqueobjects
	router.GET(PREFIX+"/opaqueobjects", showOpaqueObjects)
	router.GET(PREFIX+"/pcrnames", showPCRNames)
	router.GET(PREFIX+"/pcrname/:key", showPCRName)
	router.GET(PREFIX+"/opaqueobject/:name", showOpaqueObject)

	// rules
	router.GET(PREFIX+"/rules", showRules)

	//log
	router.GET(PREFIX+"/log", showLog)
	router.GET(PREFIX+"/log/since", showLogSince)
	router.GET(PREFIX+"/log/eat", showEATLog)

	//live
	router.GET(PREFIX+"/live", showLive)
	router.GET(PREFIX+"/live/element", liveElementName)

}

func setUpAttestationEndpoints(router *echo.Echo) {
	router.GET(PREFIX+"/attest", showAttest)
	router.POST(PREFIX+"/attest", processAttest)

}
