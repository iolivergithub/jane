// SPDX-FileCopyrightText: (C) 2021 Nokia
// SPDX-FileCopyrightText: (C) 2024 Ian Oliver
// SPDX-License-Identifier: BSD-3-Clause-Clear

package webui

import (
	"net/http"
	"os"

	"github.com/labstack/echo/v4"

	"a10/auth"
	"a10/configuration"
	"a10/operations"
	"a10/signing"
)

type homepagestructure struct {
	Nes           int
	Nps           int
	Nevs          int
	Ncs           int
	Nrs           int
	Nprs          int
	Nhs           int
	Nses          int64
	Nrus          int
	Nlog          int64
	Szlog         int64
	Cfg           *configuration.ConfigurationStruct
	CmdLineLength int
	CmdLine       []string
	Info          SystemInfo
	Auth          auth.Status
	Signing       signing.Status
}

func homepage(c echo.Context) error {
	var hps homepagestructure

	es, _ := operations.GetElements()
	ps, _ := operations.GetIntents()
	evs, _ := operations.GetExpectedValues()
	cs, _ := operations.GetClaims()
	rs, _ := operations.GetResults()
	nprs := operations.GetProtocols()
	nhs, _ := operations.GetOpaqueObjects()
	nrus := operations.GetRules()

	hps.Nes = len(es)
	hps.Nps = len(ps)
	hps.Nevs = len(evs)
	hps.Ncs = len(cs)
	hps.Nrs = len(rs)

	hps.Nprs = len(nprs)
	hps.Nhs = len(nhs)
	hps.Nrus = len(nrus)

	hps.Nlog = operations.CountLogEntries()
	hps.Nses = operations.CountSessions()

	lsz, lerr := os.Stat(configuration.ConfigData.Logging.LogFileLocation)
	if lerr != nil {
		hps.Szlog = -1
	} else {
		hps.Szlog = lsz.Size()
	}

	hps.Cfg = configuration.ConfigData

	hps.CmdLineLength = len(os.Args)
	hps.CmdLine = os.Args

	hps.Info = sysInfo
	hps.Auth = auth.CurrentStatus()
	hps.Signing = signing.CurrentStatus()

	return c.Render(http.StatusOK, "home.html", hps)
}

// helpredirect keeps the old /help address working: help now lives on the about page.
func helpredirect(c echo.Context) error {
	return c.Redirect(http.StatusMovedPermanently, PREFIX+"/about")
}

func aboutpage(c echo.Context) error {
	return c.Render(http.StatusOK, "about.html", sysInfo)
}

func historypage(c echo.Context) error {
	return c.Render(http.StatusOK, "history.html", nil)
}
