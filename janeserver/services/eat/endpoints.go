// SPDX-FileCopyrightText: (C) 2026 Ian Oliver
// SPDX-License-Identifier: BSD-3-Clause-Clear

package eat

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/labstack/echo/v4"

	"a10/auth"
	"a10/configuration"
	"a10/logging"
	"a10/operations"
	"a10/signing"
	"a10/utilities"
)

// maxBody bounds request bodies; a token for a large session is still far below it.
const maxBody = 4 << 20

// readBody reads a request body of at most maxBody bytes.
func readBody(c echo.Context) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(c.Request().Body, maxBody+1))
	if err != nil {
		return nil, echo.NewHTTPError(http.StatusBadRequest, "cannot read the request body")
	}
	if len(b) > maxBody {
		return nil, echo.NewHTTPError(http.StatusRequestEntityTooLarge, "request body too large")
	}
	return b, nil
}

type homepageData struct {
	Name    string `json:"name"`
	Profile string `json:"eat_profile"`
	Alg     string `json:"alg"`
	Kid     string `json:"kid"`
	Version string `json:"version"`
}

func homepage(c echo.Context) error {
	return c.JSON(http.StatusOK, homepageData{"Jane EAT service", earProfile, tokenKey.Alg(), tokenKey.Kid(), version})
}

// getJWKS publishes the token signing key's public part, so tokens can be checked without Jane.
func getJWKS(c echo.Context) error {
	jwk, err := publicJWK(tokenKey.Public())
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, err.Error())
	}
	jwk["kid"] = tokenKey.Kid()
	jwk["alg"] = tokenKey.Alg()
	jwk["use"] = "sig"
	return c.JSON(http.StatusOK, map[string]any{"keys": []any{jwk}})
}

// redirectJWKS sends /ear/jwks to /.well-known/jwks.json, so the key can also be found next to
// the other /ear/ endpoints. 302 (not permanent), so clients do not cache the redirect.
func redirectJWKS(c echo.Context) error {
	return c.Redirect(http.StatusFound, PREFIX+"/.well-known/jwks.json")
}

// postSessionToken issues a token for the closed session :sid.
//
// The body is optional JSON: {"nonce": "...", "ttl": 900, "children": true}. The token is
// returned as the response body, Content-Type application/eat+jwt.
func postSessionToken(c echo.Context) error {
	sid := c.Param("sid")

	body, err := readBody(c)
	if err != nil {
		return err
	}
	req := tokenRequest{}
	if strings.TrimSpace(string(body)) != "" {
		if err := json.Unmarshal(body, &req); err != nil {
			return echo.NewHTTPError(http.StatusBadRequest, fmt.Sprintf("request body is not valid JSON: %v", err))
		}
	}

	// the nonce is echoed as eat_nonce: 8 to 88 bytes, as EAT requires
	if req.Nonce != "" && (len(req.Nonce) < 8 || len(req.Nonce) > 88) {
		return echo.NewHTTPError(http.StatusBadRequest, "nonce must be 8 to 88 bytes long")
	}

	def, max := ttls()
	ttl := req.TTL
	switch {
	case ttl < 0:
		return echo.NewHTTPError(http.StatusBadRequest, "ttl must not be negative")
	case ttl == 0:
		ttl = def
	case ttl > max:
		return echo.NewHTTPError(http.StatusBadRequest, fmt.Sprintf("ttl %d is above the maximum of %d seconds (eat: maxttl:)", ttl, max))
	}

	children := req.Children == nil || *req.Children

	g, err := gather(sid, children)
	switch {
	case errors.Is(err, operations.ErrorItemNotFound):
		return echo.NewHTTPError(http.StatusNotFound, fmt.Sprintf("session %v not found", sid))
	case errors.Is(err, errSessionOpen):
		refused(c, sid, reasonOpen)
		return echo.NewHTTPError(http.StatusConflict, fmt.Sprintf("session %v is still open; tokens are issued for closed sessions only", sid))
	case err != nil:
		logging.MakeLogEntry("EAT", "token/FAILED", sid, "session", err.Error())
		return echo.NewHTTPError(http.StatusInternalServerError, err.Error())
	}

	// the token ends no later than eat: maxsessionage: after the evidence was collected
	now := time.Now()
	evidence := g.evidenceTime()
	life, err := lifetime(now, evidence, time.Duration(ttl)*time.Second, maxSessionAge())
	if err != nil {
		detail := fmt.Sprintf("evidence from %v, %v ago, older than eat: maxsessionage: (%v)",
			evidence.UTC().Format(time.RFC3339), now.Sub(evidence).Truncate(time.Second), maxSessionAge())
		refused(c, sid, reasonOld+" ("+detail+")")
		return echo.NewHTTPError(http.StatusConflict, fmt.Sprintf("session %v: its %v", sid, detail))
	}
	t := assemble(g, req.Nonce, now, life, utilities.MakeID(), configuration.ConfigData.System.Name)

	token, err := encode(tokenKey, t)
	if err != nil {
		// as for footers (#160): the failure goes to Jane's log
		logging.MakeLogEntry("EAT", "token/SIGNFAILED", sid, "session", err.Error())
		return echo.NewHTTPError(http.StatusServiceUnavailable, "the token could not be signed")
	}

	nresults := 0
	for _, a := range t.Submods {
		nresults += len(a.Results)
	}
	digest := sha256.Sum256([]byte(token))
	msg := fmt.Sprintf("token %v issued to %q from %v: %d element(s), %d result(s), %d session(s), expires %v, sha256 %x",
		t.ID, auth.CurrentUser(c), c.RealIP(), len(t.Submods), nresults, len(g.sessions),
		time.Unix(t.Expires, 0).UTC().Format(time.RFC3339), digest)
	logging.MakeLogEntry("EAT", "token/ISSUED", sid, "session", msg)

	return c.Blob(http.StatusOK, "application/eat+jwt", []byte(token))
}

// The reasons a token request is refused with 409, at the start of a token/REFUSED message's
// reason; the Web UI's EAT log page (/log/eat) counts them by these.
const (
	reasonOpen = "session still open"
	reasonOld  = "evidence too old"
)

// refused logs a token request refused with 409 (token/REFUSED, against the session).
// Message: token refused to "<user>" from <address>: <reason>
func refused(c echo.Context, sid, reason string) {
	msg := fmt.Sprintf("token refused to %q from %v: %v", auth.CurrentUser(c), c.RealIP(), reason)
	logging.MakeLogEntry("EAT", "token/REFUSED", sid, "session", msg)
}

// A check made by /ear/verify.
type check struct {
	Name    string `json:"name"`
	Result  string `json:"result"` // pass, fail or skipped
	Message string `json:"message,omitempty"`
}

type verifyResponse struct {
	Valid  bool           `json:"valid"`  // every check passed
	Checks []check        `json:"checks"` // format, signature, expiry, evidence, session, elements
	Claims map[string]any `json:"claims,omitempty"`
}

// postVerify checks a token: the body is the token itself, or JSON {"token": "..."}.
//
// Stateless checks: the token's form, its signature with the token key, that it has not
// expired and that its evidence is not older than eat: maxsessionage:. Stateful checks: the session it is for (and those under it) and its elements still
// exist in Jane. Every check is reported; valid is true only if all of them pass.
func postVerify(c echo.Context) error {
	body, err := readBody(c)
	if err != nil {
		return err
	}
	token := strings.TrimSpace(string(body))
	if strings.HasPrefix(token, "{") {
		var wrapped struct {
			Token string `json:"token"`
		}
		if err := json.Unmarshal(body, &wrapped); err != nil {
			return echo.NewHTTPError(http.StatusBadRequest, fmt.Sprintf("request body is not valid JSON: %v", err))
		}
		token = wrapped.Token
	}
	if token == "" {
		return echo.NewHTTPError(http.StatusBadRequest, "no token: send the token as the body, or JSON {\"token\": \"...\"}")
	}

	resp := verify(token, time.Now())

	sid := ""
	if s, ok := resp.Claims["jane.session"].(map[string]any); ok {
		sid, _ = s["sid"].(string)
	}
	jti, _ := resp.Claims["jti"].(string)
	var failed []string
	for _, ch := range resp.Checks {
		if ch.Result != "pass" {
			failed = append(failed, ch.Name+" "+ch.Result)
		}
	}
	msg := fmt.Sprintf("token %v checked by %q from %v: valid %v", jti, auth.CurrentUser(c), c.RealIP(), resp.Valid)
	if len(failed) > 0 {
		msg += " (" + strings.Join(failed, ", ") + ")"
	}
	logging.MakeLogEntry("EAT", "token/VERIFY", sid, "session", msg)

	return c.JSON(http.StatusOK, resp)
}

// evidenceCheck checks the age of a token's evidence against maxAge (0: no limit).
func evidenceCheck(s tokenSession, now time.Time, maxAge time.Duration) (string, error, bool, string) {
	when := s.Evidence
	if when == "" {
		when = s.Closed
	}
	t, err := time.Parse(time.RFC3339Nano, when)
	if err != nil {
		return "evidence", fmt.Errorf("the token gives no evidence time"), false, ""
	}
	age := now.Sub(t).Truncate(time.Second)
	if maxAge <= 0 {
		return "evidence", nil, false, fmt.Sprintf("collected %v ago (no limit)", age)
	}
	if age >= maxAge {
		return "evidence", fmt.Errorf("collected %v ago, older than eat: maxsessionage: (%v)", age, maxAge), false, ""
	}
	return "evidence", nil, false, fmt.Sprintf("collected %v ago", age)
}

// verify makes the checks of postVerify.
func verify(token string, now time.Time) verifyResponse {
	resp := verifyResponse{}
	add := func(name string, err error, skipped bool, ok string) {
		switch {
		case skipped:
			resp.Checks = append(resp.Checks, check{name, "skipped", ok})
		case err != nil:
			resp.Checks = append(resp.Checks, check{name, "fail", err.Error()})
		default:
			resp.Checks = append(resp.Checks, check{name, "pass", ok})
		}
	}

	d, err := decode(token)
	add("format", err, false, "")
	if err != nil {
		for _, n := range []string{"signature", "expiry", "evidence", "session", "elements"} {
			add(n, nil, true, "the token could not be read")
		}
		return resp
	}
	resp.Claims = d.claims

	// signature: only tokens signed with this Jane's token key are recognised
	switch {
	case d.header.Kid != tokenKey.Kid():
		add("signature", fmt.Errorf("kid %q is not this Jane's token key (%v)", d.header.Kid, tokenKey.Kid()), false, "")
	default:
		err := signing.Verify(tokenKey.Public(), d.header.Alg, d.input, d.signature)
		add("signature", err, false, fmt.Sprintf("signed with %v key %v", d.header.Alg, d.header.Kid))
	}

	// expiry
	exp := time.Unix(d.token.Expires, 0)
	switch {
	case d.token.Expires == 0:
		add("expiry", fmt.Errorf("the token has no exp"), false, "")
	case !now.Before(exp):
		add("expiry", fmt.Errorf("expired at %v", exp.UTC().Format(time.RFC3339)), false, "")
	default:
		add("expiry", nil, false, fmt.Sprintf("expires at %v", exp.UTC().Format(time.RFC3339)))
	}

	// evidence age, against the current eat: maxsessionage: (the limit may have been lowered
	// since the token was issued); tokens without jane.session.evidence fall back to closed
	add(evidenceCheck(d.token.Session, now, maxSessionAge()))

	// session, and the sessions under it that the token includes, still in Jane
	sids := append([]string{d.token.Session.SID}, d.token.Session.Children...)
	var missing []string
	for _, s := range sids {
		if s == "" {
			continue
		}
		if _, err := operations.GetSessionByItemID(s); err != nil {
			missing = append(missing, s)
		}
	}
	switch {
	case d.token.Session.SID == "":
		add("session", fmt.Errorf("the token names no session"), false, "")
	case len(missing) > 0:
		add("session", fmt.Errorf("not in Jane: %v", strings.Join(missing, ", ")), false, "")
	default:
		add("session", nil, false, fmt.Sprintf("%d session(s) in Jane", len(sids)))
	}

	// elements still in Jane
	missing = nil
	for eid := range d.token.Submods {
		if _, err := operations.GetElementByItemID(eid); err != nil {
			missing = append(missing, eid)
		}
	}
	if len(missing) > 0 {
		add("elements", fmt.Errorf("not in Jane: %v", strings.Join(missing, ", ")), false, "")
	} else {
		add("elements", nil, false, fmt.Sprintf("%d element(s) in Jane", len(d.token.Submods)))
	}

	resp.Valid = true
	for _, ch := range resp.Checks {
		if ch.Result != "pass" {
			resp.Valid = false
		}
	}
	return resp
}
