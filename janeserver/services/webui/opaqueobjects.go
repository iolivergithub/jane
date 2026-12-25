// SPDX-FileCopyrightText: (C) 2021 Nokia
// SPDX-FileCopyrightText: (C) 2024 Ian Oliver
// SPDX-License-Identifier: BSD-3-Clause-Clear

package webui

import (
	"net/http"

	"github.com/labstack/echo/v4"

	"a10/logging"
	"a10/operations"
	"a10/structures"
)

func showOpaqueObjects(c echo.Context) error {
	os, _ := operations.GetOpaqueObjects()

	return c.Render(http.StatusOK, "opaqueobjects.html", os)
}

func showOpaqueObject(c echo.Context) error {
	o, _ := operations.GetOpaqueObjectByValue(c.Param("name"))

	return c.Render(http.StatusOK, "opaqueobject.html", o)
}

func newOpaqueObject(c echo.Context) error {

	return c.Render(http.StatusOK, "editopaqueobject.html", nil)
}

func processOpaqueObject(c echo.Context) error {
	value := c.FormValue("value")
	otype := c.FormValue("type")
	shortdescription := c.FormValue("shortdescription")
	longdescription := c.FormValue("longdescription")

	var newoo = structures.OpaqueObject{value, otype, shortdescription, longdescription}

	if _, err := operations.AddOpaqueObject(newoo); err != nil {
		logging.MakeLogEntry("UI", "add", value, "object", "adding the opaque object failed: "+err.Error())
	}

	return c.Redirect(http.StatusSeeOther, "/opaqueobjects")
}
