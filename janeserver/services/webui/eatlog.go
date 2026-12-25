// SPDX-FileCopyrightText: (C) 2026 Ian Oliver
// SPDX-License-Identifier: BSD-3-Clause-Clear

package webui

import (
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/labstack/echo/v4"

	"a10/auth"
	"a10/configuration"
	"a10/operations"
	"a10/structures"
)

// The EAT log page (/log/eat): what the EAT service (services/eat) has done over the last 5
// minutes, hour and day, computed from Jane's log entries: channel EAT, and the AUTH entries for
// EAT requests refused by authentication. It reads the log only and never calls the EAT service.
// A snapshot; the Live page shows the log as it happens.

// The time windows counted over; the longest is how far back the log is read.
var eatWindows = []struct {
	Name string
	Span time.Duration
}{
	{"5 minutes", 5 * time.Minute},
	{"1 hour", time.Hour},
	{"1 day", 24 * time.Hour},
}

// How many recent events, requestors and sessions the page lists.
const (
	eatRecent = 25
	eatTop    = 10
)

// The EAT service's log messages (services/eat/endpoints.go), read back here. The user is
// quoted with %q; the address is the connection's (IPv6 addresses contain ':' but never ": ").
var (
	eatIssued  = regexp.MustCompile(`^token (\S+) issued to ("(?:[^"\\]|\\.)*") from (\S+?): (.*)$`)
	eatRefused = regexp.MustCompile(`^token refused to ("(?:[^"\\]|\\.)*") from (\S+?): (.*)$`)
	eatVerify  = regexp.MustCompile(`^token (\S+) checked by ("(?:[^"\\]|\\.)*") from (\S+?): valid (true|false)(.*)$`)
	eatAuth    = regexp.MustCompile(`^eat requests? (?:.*? )?from (\S+?)(?::? |:?$)`)
)

// The reasons at the start of a token/REFUSED message's reason.
const (
	eatReasonOpen = "session still open"
	eatReasonOld  = "evidence too old"
)

// eatWindowCounts are the counts for one time window.
type eatWindowCounts struct {
	Name            string
	Issued          int
	Refused         int
	RefusedOpen     int
	RefusedOld      int
	Verified        int
	VerifiedInvalid int
	Failed          int // token/FAILED and token/SIGNFAILED
	AuthFailed      int // EAT requests refused by authentication (logged at most once an hour per address)
}

// eatRequestor is a user and address seen in the last day.
type eatRequestor struct {
	User     string
	Address  string
	Issued   int
	Refused  int
	Verified int
	Last     structures.Timestamp
}

// eatSession is a session tokens were asked for in the last day.
type eatSession struct {
	SID     string
	Issued  int
	Refused int
	Last    structures.Timestamp
}

// eatEvent is one log entry, as listed on the page.
type eatEvent struct {
	Time      structures.Timestamp
	Operation string
	Session   string
	User      string
	Address   string
	Detail    string
	Bad       bool // a refusal, an invalid token, an error or an authentication failure
}

// eatSummary is what the page shows.
type eatSummary struct {
	Windows    []eatWindowCounts
	Requestors []eatRequestor
	Sessions   []eatSession
	Recent     []eatEvent
	LastIssued structures.Timestamp
	Entries    int
	Error      string

	// configuration (as in config.yaml; empty or 0 means the service's default)
	Configured    bool
	Port          string
	UseHTTP       bool
	SigningKey    string
	DefaultTTL    int
	MaxTTL        int
	MaxSessionAge string
	AuthEAT       bool
}

func eatUnquote(s string) string {
	if u, err := strconv.Unquote(s); err == nil {
		return u
	}
	return s
}

// eatParse reads one log entry into an event; ok is false for entries the page does not count.
func eatParse(e structures.LogEntry) (ev eatEvent, ok bool) {
	ev = eatEvent{Time: e.Timestamp, Operation: e.Operation, Detail: e.Message}
	if e.RefType == "session" {
		ev.Session = e.RefID
	}
	switch {
	case e.Channel == "AUTH":
		m := eatAuth.FindStringSubmatch(e.Message)
		if m == nil {
			return ev, false
		}
		ev.Address, ev.User, ev.Bad = m[1], e.RefID, true
		return ev, true
	case e.Operation == "token/ISSUED":
		if m := eatIssued.FindStringSubmatch(e.Message); m != nil {
			ev.User, ev.Address, ev.Detail = eatUnquote(m[2]), m[3], "token "+m[1]+": "+m[4]
		}
	case e.Operation == "token/REFUSED":
		if m := eatRefused.FindStringSubmatch(e.Message); m != nil {
			ev.User, ev.Address, ev.Detail = eatUnquote(m[1]), m[2], m[3]
		}
		ev.Bad = true
	case e.Operation == "token/VERIFY":
		if m := eatVerify.FindStringSubmatch(e.Message); m != nil {
			ev.User, ev.Address, ev.Detail = eatUnquote(m[2]), m[3], "token "+m[1]+": valid "+m[4]+m[5]
		}
		ev.Bad = strings.Contains(ev.Detail, ": valid false")
	case e.Operation == "token/FAILED", e.Operation == "token/SIGNFAILED":
		ev.Bad = true
	default:
		return ev, false
	}
	return ev, true
}

// eatSummarise counts the log entries (any order) as seen at now.
func eatSummarise(entries []structures.LogEntry, now time.Time) eatSummary {
	d := eatSummary{Entries: len(entries)}
	for _, w := range eatWindows {
		d.Windows = append(d.Windows, eatWindowCounts{Name: w.Name})
	}
	requestors := map[string]*eatRequestor{}
	sessions := map[string]*eatSession{}
	var events []eatEvent

	for _, e := range entries {
		ev, ok := eatParse(e)
		if !ok {
			continue
		}
		age := now.Sub(time.Unix(0, int64(ev.Time)))
		if age > eatWindows[len(eatWindows)-1].Span {
			continue
		}
		events = append(events, ev)

		for i, w := range eatWindows {
			if age > w.Span {
				continue
			}
			c := &d.Windows[i]
			switch {
			case e.Channel == "AUTH":
				c.AuthFailed++
			case ev.Operation == "token/ISSUED":
				c.Issued++
			case ev.Operation == "token/REFUSED":
				c.Refused++
				switch {
				case strings.HasPrefix(ev.Detail, eatReasonOpen):
					c.RefusedOpen++
				case strings.HasPrefix(ev.Detail, eatReasonOld):
					c.RefusedOld++
				}
			case ev.Operation == "token/VERIFY":
				c.Verified++
				if ev.Bad {
					c.VerifiedInvalid++
				}
			default:
				c.Failed++
			}
		}

		if e.Channel == "AUTH" {
			continue
		}
		if ev.Operation == "token/ISSUED" && ev.Time > d.LastIssued {
			d.LastIssued = ev.Time
		}
		if ev.User != "" || ev.Address != "" {
			key := ev.User + "\x00" + ev.Address
			r := requestors[key]
			if r == nil {
				r = &eatRequestor{User: ev.User, Address: ev.Address}
				requestors[key] = r
			}
			switch ev.Operation {
			case "token/ISSUED":
				r.Issued++
			case "token/REFUSED":
				r.Refused++
			case "token/VERIFY":
				r.Verified++
			}
			if ev.Time > r.Last {
				r.Last = ev.Time
			}
		}
		if ev.Session != "" && (ev.Operation == "token/ISSUED" || ev.Operation == "token/REFUSED") {
			s := sessions[ev.Session]
			if s == nil {
				s = &eatSession{SID: ev.Session}
				sessions[ev.Session] = s
			}
			if ev.Operation == "token/ISSUED" {
				s.Issued++
			} else {
				s.Refused++
			}
			if ev.Time > s.Last {
				s.Last = ev.Time
			}
		}
	}

	for _, r := range requestors {
		d.Requestors = append(d.Requestors, *r)
	}
	sort.Slice(d.Requestors, func(i, j int) bool {
		a, b := d.Requestors[i], d.Requestors[j]
		if a.Issued+a.Refused+a.Verified != b.Issued+b.Refused+b.Verified {
			return a.Issued+a.Refused+a.Verified > b.Issued+b.Refused+b.Verified
		}
		return a.Last > b.Last
	})
	if len(d.Requestors) > eatTop {
		d.Requestors = d.Requestors[:eatTop]
	}

	for _, s := range sessions {
		d.Sessions = append(d.Sessions, *s)
	}
	sort.Slice(d.Sessions, func(i, j int) bool {
		a, b := d.Sessions[i], d.Sessions[j]
		if a.Issued+a.Refused != b.Issued+b.Refused {
			return a.Issued+a.Refused > b.Issued+b.Refused
		}
		return a.Last > b.Last
	})
	if len(d.Sessions) > eatTop {
		d.Sessions = d.Sessions[:eatTop]
	}

	sort.Slice(events, func(i, j int) bool { return events[i].Time > events[j].Time })
	if len(events) > eatRecent {
		events = events[:eatRecent]
	}
	d.Recent = events
	return d
}

// showEATLog serves /log/eat.
func showEATLog(c echo.Context) error {
	now := time.Now()
	since := structures.Timestamp(now.Add(-eatWindows[len(eatWindows)-1].Span).UnixNano())

	var entries []structures.LogEntry
	var problems []string
	eat, err := operations.GetLogEntriesForChannelSince("EAT", since)
	if err != nil {
		problems = append(problems, "the EAT log entries could not be read: "+err.Error())
	}
	entries = append(entries, eat...)
	authEntries, err := operations.GetLogEntriesForChannelSince("AUTH", since)
	if err != nil {
		problems = append(problems, "the AUTH log entries could not be read: "+err.Error())
	}
	for _, e := range authEntries {
		if e.Operation == "login/FAIL" || e.Operation == "login/BLOCKED" {
			entries = append(entries, e)
		}
	}

	d := eatSummarise(entries, now)
	d.Error = strings.Join(problems, "; ")

	cfg := configuration.ConfigData.EAT
	d.Configured = cfg.Port != ""
	d.Port, d.UseHTTP, d.SigningKey = cfg.Port, cfg.UseHTTP, cfg.SigningKey
	d.DefaultTTL, d.MaxTTL = cfg.DefaultTTL, cfg.MaxTTL
	switch {
	case cfg.MaxSessionAge == nil:
		d.MaxSessionAge = "default"
	case *cfg.MaxSessionAge <= 0:
		d.MaxSessionAge = "no limit"
	default:
		d.MaxSessionAge = (time.Duration(*cfg.MaxSessionAge) * time.Second).String()
	}
	d.AuthEAT = auth.EATEnabled()

	return c.Render(http.StatusOK, "eatlog.html", d)
}
