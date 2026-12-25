// SPDX-FileCopyrightText: (C) 2026 Ian Oliver
// SPDX-License-Identifier: BSD-3-Clause-Clear

package auth

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/iolivergithub/jane/lib/janeapi"
	"github.com/labstack/echo/v4"
)

// REST API authentication by API key (#89).
//
// A client sends its key on every request:
//
//	Authorization: Bearer jane_<43 base64url characters>
//
// Keys are 32 random bytes made by addjaneuser, which stores only
// "sha256:" + the hex SHA-256 of the whole key in the user's `apikey` field.
// Jane checks the format first (so only keys made by addjaneuser can ever
// work, and the prefix marks Jane's own keys apart from any external tokens
// in future, #48), then looks the hash up. Nothing is hashed slowly and no
// state is kept per client.
//
// The REST API and the Web UI are kept separate: this file is the REST side;
// they share only the user store and the failed-attempt limiter.

const apiKeyHashTag = "sha256:"

// validKeyFormat reports whether k looks like a key made by addjaneuser
// (the same check as jp's, lib/janeapi).
func validKeyFormat(k string) bool {
	return janeapi.ValidAPIKey(k)
}

// hashAPIKey is the form stored in the users collection (addjaneuser computes the same).
func hashAPIKey(k string) string {
	sum := sha256.Sum256([]byte(k))
	return apiKeyHashTag + hex.EncodeToString(sum[:])
}

// RESTMiddleware protects the REST API with API keys.
//
// CORS preflight (OPTIONS) and /health are left open so browsers and health checks keep working.
// If REST authentication is disabled this middleware does nothing (a key, if sent, is ignored).
func RESTMiddleware() echo.MiddlewareFunc {
	return apiKeyMiddleware("rest", func() bool { return cfg.Rest }, "/health")
}

// EATMiddleware protects the EAT service (services/eat) with the same API keys as the REST API.
//
// CORS preflight (OPTIONS) and the public token key (/.well-known/jwks.json, and /ear/jwks
// which redirects to it) are left open. If EAT authentication is disabled (auth: eat:) this
// middleware does nothing.
func EATMiddleware() echo.MiddlewareFunc {
	return apiKeyMiddleware("eat", func() bool { return cfg.EAT }, "/.well-known/jwks.json", "/ear/jwks")
}

// apiKeyMiddleware checks API keys for the interface via ("rest", "eat") when enabled() is true.
// OPTIONS requests and the paths in open are let through without a key.
func apiKeyMiddleware(via string, enabled func() bool, open ...string) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			if !enabled() {
				return next(c)
			}
			req := c.Request()
			if req.Method == http.MethodOptions || slices.Contains(open, req.URL.Path) {
				return next(c)
			}
			remote := c.RealIP()

			if isBlocked, left := failures.blocked(remote); isBlocked {
				if hourly.first("blocked|" + hostOnly(remote)) {
					logEntry("AUTH", "login/BLOCKED", "", "user", fmt.Sprintf("%s requests from %s refused: too many failed attempts", via, remote))
				}
				c.Response().Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(left.Seconds()))))
				return echo.NewHTTPError(http.StatusTooManyRequests, "too many failed attempts; try again later")
			}

			header := req.Header.Get(echo.HeaderAuthorization)
			scheme, value, _ := strings.Cut(header, " ")

			switch {
			case strings.EqualFold(scheme, "Basic"):
				// Old clients (jp before 1.5.5, curl -u). Not counted as a guess, logged once an hour per address.
				if hourly.first(via + "|basic|" + hostOnly(remote)) {
					logEntry("AUTH", "login/FAIL", "", "user", fmt.Sprintf("%s request with HTTP Basic from %s: no longer supported, an API key is needed", via, remote))
				}
				return echo.NewHTTPError(http.StatusUnauthorized, "HTTP Basic is no longer supported; use an API key (Authorization: Bearer jane_...) and jp 1.5.5 or later - see docs/authentication.md")

			case !strings.EqualFold(scheme, "Bearer") || strings.TrimSpace(value) == "":
				if hourly.first(via + "|nokey|" + hostOnly(remote)) {
					logEntry("AUTH", "login/FAIL", "", "user", fmt.Sprintf("%s request without an API key from %s", via, remote))
				}
				c.Response().Header().Set(echo.HeaderWWWAuthenticate, `Bearer realm="Jane"`)
				return echo.NewHTTPError(http.StatusUnauthorized, "API key required (Authorization: Bearer jane_...)")
			}

			key := strings.TrimSpace(value)
			username := ""
			ok := false
			if validKeyFormat(key) {
				username, ok = users.UserForAPIKey(hashAPIKey(key))
			}
			if !ok {
				failures.fail(remote)
				logEntry("AUTH", "login/FAIL", "", "user", fmt.Sprintf("%s request with an unknown or malformed API key from %s", via, remote))
				c.Response().Header().Set(echo.HeaderWWWAuthenticate, `Bearer realm="Jane", error="invalid_token"`)
				return echo.NewHTTPError(http.StatusUnauthorized, "unknown or malformed API key")
			}

			c.Set(contextUserKey, username)
			if !authoriser.Allowed(username, req.Method, c.Path()) {
				return echo.NewHTTPError(http.StatusForbidden, "not permitted")
			}
			if hourly.first(via + "|ok|" + username + "|" + hostOnly(remote)) {
				logEntry("AUTH", "login/OK", username, "user", fmt.Sprintf("%s API key used from %s (logged once an hour per address)", via, remote))
			}
			return next(c)
		}
	}
}
