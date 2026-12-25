// SPDX-FileCopyrightText: (C) 2026 Ian Oliver
// SPDX-License-Identifier: BSD-3-Clause-Clear

package auth

import (
	"strings"
	"time"
)

// Status summarises the authentication set-up, for display (e.g. on the Web UI home page).
type Status struct {
	Web            bool   // Web UI requires a login
	Rest           bool   // REST API requires an API key
	EAT            bool   // EAT service requires an API key
	X3270          bool   // x3270 interface requires a logon
	SessionTimeout string // e.g. "8h", "30m"
	Users          int64  // number of users; -1 if the users collection could not be read
	APIKeys        int64  // number of users with an API key; -1 if unknown
	ActiveSessions int    // Web UI logins that have not expired
	PasswordHash   string // how passwords are stored
	UserTool       string // how users are added, their passwords reset and API keys made
}

// CurrentStatus returns the current authentication status.
func CurrentStatus() Status {
	st := Status{
		Web:            cfg.Web,
		Rest:           cfg.Rest,
		EAT:            cfg.EAT,
		X3270:          cfg.X3270,
		SessionTimeout: shortDuration(cfg.SessionTimeout),
		Users:          -1,
		APIKeys:        -1,
		PasswordHash:   "Argon2id",
		UserTool:       "/opt/jane/addjaneuser (deb package) or etc/addjaneuser/addjaneuser (source)",
	}
	if users != nil {
		if n, err := users.Count(); err == nil {
			st.Users = n
		}
		if n, err := users.CountAPIKeys(); err == nil {
			st.APIKeys = n
		}
	}
	if sessions != nil {
		st.ActiveSessions = sessions.Active()
	}
	return st
}

// shortDuration formats 8h0m0s as "8h" and 1h30m0s as "1h30m".
func shortDuration(d time.Duration) string {
	s := d.String()
	if strings.HasSuffix(s, "m0s") {
		s = strings.TrimSuffix(s, "0s")
	}
	if strings.HasSuffix(s, "h0m") {
		s = strings.TrimSuffix(s, "0m")
	}
	return s
}
