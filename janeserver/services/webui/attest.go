// SPDX-FileCopyrightText: (C) 2021 Nokia
// SPDX-FileCopyrightText: (C) 2024 Ian Oliver
// SPDX-License-Identifier: BSD-3-Clause-Clear

package webui

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/labstack/echo/v4"

	"a10/logging"
	"a10/operations"
	"a10/structures"
)

type atteststr struct {
	ES []structures.Element
	IS []structures.Intent
	RS []structures.Rule

	// The element to preselect, from ?eid= (e.g. "Attest now" on an element's page, #111);
	// empty if none was given or it is unknown.
	EID, EName string
}

func showAttest(c echo.Context) error {
	es, _ := operations.GetElementsAll()
	is, _ := operations.GetIntentsAll()
	rs := operations.GetRules()

	as := atteststr{ES: es, IS: is, RS: rs}
	if eid := c.QueryParam("eid"); eid != "" {
		for _, e := range es {
			if e.ItemID == eid {
				as.EID, as.EName = e.ItemID, e.Name
				break
			}
		}
	}

	return c.Render(http.StatusOK, "attest.html", as)
}

type attestrequest struct {
	EidEpn string   `form:"eid"` // NOTE this actually contains the eid *AND* the name of the endpoint - comma delimited
	Pid    string   `form:"pid"`
	Rn     []string `form:"rn"`
	Av     string   `form:"av"`
	Pps    string   `form:"pps"`
	Rps    string   `form:"rps"`
	Msg    string   `form:"msg"`
}

type multipleresultsummary struct {
	ItemID   string
	RuleName string
	Message  string
	Result   structures.ResultValue
	EVID     string
}

func processAttest(c echo.Context) error {
	var attreq attestrequest

	err := c.Bind(&attreq)
	if err != nil {
		logging.MakeLogEntry("UI", "attest", "", "form", "attest form could not be read: "+err.Error())
	}

	// split the EidEpn into its constituent parts: "<eid>,<endpoint name>"
	// Each failure below is logged and goes back to the attest page (#168).

	eid, epn, ok := strings.Cut(attreq.EidEpn, ",")
	if !ok || eid == "" || epn == "" {
		logging.MakeLogEntry("UI", "attest", "", "form", fmt.Sprintf("element and endpoint %q not of the form <element>,<endpoint>", attreq.EidEpn))
		return c.Redirect(http.StatusSeeOther, "/attest")
	}

	// Get the objects
	e, err := operations.GetElementByItemID(eid)
	if err != nil {
		logging.MakeLogEntry("UI", "attest", eid, "element", "element not found: "+err.Error())
		return c.Redirect(http.StatusSeeOther, "/attest")
	}
	p, err := operations.GetIntentByItemID(attreq.Pid)
	if err != nil {
		logging.MakeLogEntry("UI", "attest", attreq.Pid, "intent", "intent not found: "+err.Error())
		return c.Redirect(http.StatusSeeOther, "/attest")
	}

	// Open a session
	sid, err := operations.OpenSession(attreq.Msg)
	if err != nil {
		logging.MakeLogEntry("UI", "attest", "", "session", "session could not be opened: "+err.Error())
		return c.Redirect(http.StatusSeeOther, "/attest")
	}
	s, err := operations.GetSessionByItemID(sid)
	if err != nil {
		logging.MakeLogEntry("UI", "attest", sid, "session", "session could not be read: "+err.Error())
		_ = operations.CloseSession(sid)
		return c.Redirect(http.StatusSeeOther, "/attest")
	}

	// Intent parameters from the page (JSON object) are passed as the additional parameters,
	// rule parameters (JSON object) are passed to every selected rule
	aps := make(map[string]interface{})
	if strings.TrimSpace(attreq.Pps) != "" {
		if err := json.Unmarshal([]byte(attreq.Pps), &aps); err != nil {
			logging.MakeLogEntry("UI", "attest", "", "form", "intent parameters are not a JSON object: "+err.Error())
			_ = operations.CloseSession(sid)
			return c.Redirect(http.StatusSeeOther, "/attest")
		}
	}
	rps := make(map[string]interface{})
	if attreq.Av != "AO" && strings.TrimSpace(attreq.Rps) != "" {
		if err := json.Unmarshal([]byte(attreq.Rps), &rps); err != nil {
			logging.MakeLogEntry("UI", "attest", "", "form", "rule parameters are not a JSON object: "+err.Error())
			_ = operations.CloseSession(sid)
			return c.Redirect(http.StatusSeeOther, "/attest")
		}
	}

	// Call attest
	cid, err := operations.Attest(e, epn, p, s, aps)

	// need to handle errors here - there will be no claim ID so we can't redirect there
	// for the moment, let's go back to the attest page

	if err != nil {
		logging.MakeLogEntry("UI", "attest", eid, "element", "attestation failed: "+err.Error())
		_ = operations.CloseSession(sid)
		return c.Redirect(http.StatusSeeOther, "/attest")
	}

	//

	//Check if we are attesting only
	// if so, close the session and redirect to the claim page
	if attreq.Av == "AO" {
		// Close the session now and return - we are not verifying
		_ = operations.CloseSession(sid)

		return c.Redirect(http.StatusSeeOther, "/claim/"+cid)
	}

	// And now we continue with the verification
	// first we need the claim just generated

	cl, err := operations.GetClaimByItemID(cid)
	if err != nil {
		logging.MakeLogEntry("UI", "attest", cid, "claim", "claim could not be read for verification: "+err.Error())
		_ = operations.CloseSession(sid)
		return c.Redirect(http.StatusSeeOther, "/claim/"+cid)
	}

	// And perform the verifications  <--- note the plural
	// This bit could be parallelised

	for _, rn := range attreq.Rn {
		r, err := operations.GetRule(rn)
		if err != nil { // an unknown rule has no call function: skip it rather than panic
			logging.MakeLogEntry("UI", "attest", rn, "rule", "rule not found, not run: "+err.Error())
			continue
		}

		operations.Verify(cl, r, s, rps)

	}
	// end of parallelism

	// Close the session
	_ = operations.CloseSession(sid)

	// Now we render the multiple (or even just one!) results

	return c.Redirect(http.StatusSeeOther, "/session/"+sid)
}
