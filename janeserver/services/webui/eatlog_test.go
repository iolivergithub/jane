// SPDX-FileCopyrightText: (C) 2026 Ian Oliver
// SPDX-License-Identifier: BSD-3-Clause-Clear

package webui

import (
	"testing"
	"time"

	"a10/structures"
)

func TestEATSummarise(t *testing.T) {
	now := time.Unix(1765276332, 0)
	at := func(d time.Duration) structures.Timestamp { return structures.Timestamp(now.Add(-d).UnixNano()) }
	entry := func(d time.Duration, ch, op, refid, msg string) structures.LogEntry {
		return structures.LogEntry{Timestamp: at(d), Channel: ch, Operation: op, RefID: refid, RefType: "session", Message: msg}
	}
	entries := []structures.LogEntry{
		entry(time.Minute, "EAT", "token/ISSUED", "s1", `token j1 issued to "ian" from ::1: 1 element(s), 2 result(s), 1 session(s), expires x, sha256 ab`),
		entry(2*time.Minute, "EAT", "token/REFUSED", "s2", `token refused to "ian" from ::1: session still open`),
		entry(30*time.Minute, "EAT", "token/ISSUED", "s1", `token j2 issued to "rp" from 10.0.0.5: 1 element(s), 2 result(s), 1 session(s), expires x, sha256 cd`),
		entry(40*time.Minute, "EAT", "token/REFUSED", "s3", `token refused to "rp" from 10.0.0.5: evidence too old (evidence from …)`),
		entry(3*time.Hour, "EAT", "token/VERIFY", "s1", `token j2 checked by "rp" from 10.0.0.5: valid false (expiry fail)`),
		entry(4*time.Hour, "EAT", "token/VERIFY", "s1", `token j1 checked by "rp" from 10.0.0.5: valid true`),
		entry(5*time.Hour, "EAT", "token/SIGNFAILED", "s4", `signing failed`),
		entry(time.Minute, "AUTH", "login/FAIL", "", `eat request without an API key from 10.0.0.9`),
		entry(time.Minute, "AUTH", "login/FAIL", "", `rest request without an API key from 10.0.0.9`),
		entry(time.Minute, "AUTH", "login/BLOCKED", "", `eat requests from ::1 refused: too many failed attempts`),
		entry(25*time.Hour, "EAT", "token/ISSUED", "s9", `token j0 issued to "old" from ::1: …`),
	}
	d := eatSummarise(entries, now)

	want := []eatWindowCounts{
		{Name: "5 minutes", Issued: 1, Refused: 1, RefusedOpen: 1, AuthFailed: 2},
		{Name: "1 hour", Issued: 2, Refused: 2, RefusedOpen: 1, RefusedOld: 1, AuthFailed: 2},
		{Name: "1 day", Issued: 2, Refused: 2, RefusedOpen: 1, RefusedOld: 1, Verified: 2, VerifiedInvalid: 1, Failed: 1, AuthFailed: 2},
	}
	for i, w := range want {
		if d.Windows[i] != w {
			t.Errorf("window %v: got %+v, want %+v", w.Name, d.Windows[i], w)
		}
	}
	if len(d.Requestors) != 2 || d.Requestors[0].User != "rp" || d.Requestors[0].Issued != 1 || d.Requestors[0].Refused != 1 || d.Requestors[0].Verified != 2 {
		t.Errorf("requestors: %+v", d.Requestors)
	}
	if len(d.Sessions) != 3 || d.Sessions[0].SID != "s1" || d.Sessions[0].Issued != 2 {
		t.Errorf("sessions: %+v", d.Sessions)
	}
	if d.LastIssued != at(time.Minute) {
		t.Errorf("last issued: %v", d.LastIssued)
	}
	if len(d.Recent) != 9 || d.Recent[0].Time < d.Recent[len(d.Recent)-1].Time {
		t.Errorf("recent: %d events", len(d.Recent))
	}
	bad := 0
	for _, e := range d.Recent {
		if e.Bad {
			bad++
		}
	}
	if bad != 6 { // 2 refused, 1 invalid check, 1 sign failure, 2 auth
		t.Errorf("bad events: %d", bad)
	}
}
