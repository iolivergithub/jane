package eat

import (
	"html/template"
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

// The summary page (GET /ear/summary): what the EAT service has done over the last 5 minutes,
// hour and day, computed from Jane's log entries (channel EAT, and the AUTH entries for
// EAT requests). It is a snapshot; the Web UI's Live page shows the log as it happens.

// The time windows the page counts over; the longest is how far back the log is read.
var summaryWindows = []struct {
	Name string
	Span time.Duration
}{
	{"5 minutes", 5 * time.Minute},
	{"1 hour", time.Hour},
	{"1 day", 24 * time.Hour},
}

// How many recent events, requestors and sessions the page lists.
const (
	summaryRecent = 25
	summaryTop    = 10
)

// The log messages written by endpoints.go, read back here. The user is quoted with %q; the
// address is the connection's (IPv6 addresses contain ':' but never ": ").
var (
	reIssued  = regexp.MustCompile(`^token (\S+) issued to ("(?:[^"\\]|\\.)*") from (\S+?): (.*)$`)
	reRefused = regexp.MustCompile(`^token refused to ("(?:[^"\\]|\\.)*") from (\S+?): (.*)$`)
	reVerify  = regexp.MustCompile(`^token (\S+) checked by ("(?:[^"\\]|\\.)*") from (\S+?): valid (true|false)(.*)$`)
	reAuthEAT = regexp.MustCompile(`^eat requests? (?:.*? )?from (\S+?)(?::? |:?$)`)
)

// windowCounts are the counts for one time window.
type windowCounts struct {
	Name            string
	Issued          int
	RefusedOpen     int
	RefusedOld      int
	Refused         int
	Verified        int
	VerifiedInvalid int
	Failed          int // token/FAILED and token/SIGNFAILED
	AuthFailed      int // EAT requests refused by authentication (logged at most once an hour per address)
}

// requestor is a user and address seen in the last day.
type requestor struct {
	User     string
	Address  string
	Issued   int
	Refused  int
	Verified int
	Last     time.Time
}

// sessionCount is a session tokens were asked for in the last day.
type sessionCount struct {
	SID     string
	Issued  int
	Refused int
	Last    time.Time
}

// event is one log entry, as listed on the page.
type event struct {
	Time      time.Time
	Operation string
	Session   string
	User      string
	Address   string
	Detail    string
}

// summaryData is everything the page shows except the configuration.
type summaryData struct {
	Now        time.Time
	Windows    []windowCounts
	Requestors []requestor
	Sessions   []sessionCount
	Recent     []event
	LastIssued time.Time
	Entries    int // log entries read
}

// unquote reads a %q-quoted user; on error it returns the text as it is.
func unquote(s string) string {
	if u, err := strconv.Unquote(s); err == nil {
		return u
	}
	return s
}

// parse reads one log entry into an event. ok is false for entries the page does not count.
func parse(e structures.LogEntry) (ev event, ok bool) {
	ev = event{Time: time.Unix(0, int64(e.Timestamp)), Operation: e.Operation, Detail: e.Message}
	if e.RefType == "session" {
		ev.Session = e.RefID
	}
	switch {
	case e.Channel == "AUTH":
		m := reAuthEAT.FindStringSubmatch(e.Message)
		if m == nil {
			return ev, false
		}
		ev.Address = m[1]
		ev.User = e.RefID // the user name, if the entry has one
		return ev, true
	case e.Operation == "token/ISSUED":
		if m := reIssued.FindStringSubmatch(e.Message); m != nil {
			ev.User, ev.Address, ev.Detail = unquote(m[2]), m[3], "token "+m[1]+": "+m[4]
		}
	case e.Operation == "token/REFUSED":
		if m := reRefused.FindStringSubmatch(e.Message); m != nil {
			ev.User, ev.Address, ev.Detail = unquote(m[1]), m[2], m[3]
		}
	case e.Operation == "token/VERIFY":
		if m := reVerify.FindStringSubmatch(e.Message); m != nil {
			ev.User, ev.Address, ev.Detail = unquote(m[2]), m[3], "token "+m[1]+": valid "+m[4]+m[5]
		}
	case e.Operation == "token/FAILED", e.Operation == "token/SIGNFAILED":
	default:
		return ev, false
	}
	return ev, true
}

// summarise counts the log entries (any order) as seen at now.
func summarise(entries []structures.LogEntry, now time.Time) summaryData {
	d := summaryData{Now: now, Entries: len(entries)}
	for _, w := range summaryWindows {
		d.Windows = append(d.Windows, windowCounts{Name: w.Name})
	}
	requestors := map[string]*requestor{}
	sessions := map[string]*sessionCount{}
	var events []event

	for _, e := range entries {
		ev, ok := parse(e)
		if !ok {
			continue
		}
		age := now.Sub(ev.Time)
		if age > summaryWindows[len(summaryWindows)-1].Span {
			continue
		}
		events = append(events, ev)

		for i, w := range summaryWindows {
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
				case strings.HasPrefix(ev.Detail, reasonOpen):
					c.RefusedOpen++
				case strings.HasPrefix(ev.Detail, reasonOld):
					c.RefusedOld++
				}
			case ev.Operation == "token/VERIFY":
				c.Verified++
				if strings.Contains(ev.Detail, ": valid false") {
					c.VerifiedInvalid++
				}
			default:
				c.Failed++
			}
		}

		if e.Channel == "AUTH" {
			continue
		}
		if ev.Operation == "token/ISSUED" && ev.Time.After(d.LastIssued) {
			d.LastIssued = ev.Time
		}
		if ev.User != "" || ev.Address != "" {
			key := ev.User + "\x00" + ev.Address
			r := requestors[key]
			if r == nil {
				r = &requestor{User: ev.User, Address: ev.Address}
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
			if ev.Time.After(r.Last) {
				r.Last = ev.Time
			}
		}
		if ev.Session != "" && (ev.Operation == "token/ISSUED" || ev.Operation == "token/REFUSED") {
			s := sessions[ev.Session]
			if s == nil {
				s = &sessionCount{SID: ev.Session}
				sessions[ev.Session] = s
			}
			if ev.Operation == "token/ISSUED" {
				s.Issued++
			} else {
				s.Refused++
			}
			if ev.Time.After(s.Last) {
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
		return a.Last.After(b.Last)
	})
	if len(d.Requestors) > summaryTop {
		d.Requestors = d.Requestors[:summaryTop]
	}

	for _, s := range sessions {
		d.Sessions = append(d.Sessions, *s)
	}
	sort.Slice(d.Sessions, func(i, j int) bool {
		a, b := d.Sessions[i], d.Sessions[j]
		if a.Issued+a.Refused != b.Issued+b.Refused {
			return a.Issued+a.Refused > b.Issued+b.Refused
		}
		return a.Last.After(b.Last)
	})
	if len(d.Sessions) > summaryTop {
		d.Sessions = d.Sessions[:summaryTop]
	}

	sort.Slice(events, func(i, j int) bool { return events[i].Time.After(events[j].Time) })
	if len(events) > summaryRecent {
		events = events[:summaryRecent]
	}
	d.Recent = events
	return d
}

// summaryPageData is what the template gets.
type summaryPageData struct {
	summaryData
	System        string
	Version       string
	Alg           string
	Kid           string
	DefaultTTL    int
	MaxTTL        int
	MaxSessionAge string
	AuthEAT       bool
	Error         string
}

var summaryTemplate = template.Must(template.New("summary").Funcs(template.FuncMap{
	"when": func(t time.Time) string {
		if t.IsZero() {
			return "—"
		}
		return t.UTC().Format("2006-01-02 15:04:05Z")
	},
	"ago": func(now, t time.Time) string {
		if t.IsZero() {
			return ""
		}
		return now.Sub(t).Truncate(time.Second).String() + " ago"
	},
	"orNone": func(s string) string {
		if s == "" {
			return "(none)"
		}
		return s
	},
}).Parse(summaryHTML))

// getSummary serves the summary page.
func getSummary(c echo.Context) error {
	now := time.Now()
	since := structures.Timestamp(now.Add(-summaryWindows[len(summaryWindows)-1].Span).UnixNano())

	p := summaryPageData{
		System:  configuration.ConfigData.System.Name,
		Version: version,
		Alg:     tokenKey.Alg(),
		Kid:     tokenKey.Kid(),
		AuthEAT: auth.EATEnabled(),
	}
	p.DefaultTTL, p.MaxTTL = ttls()
	p.MaxSessionAge = "no limit"
	if a := maxSessionAge(); a > 0 {
		p.MaxSessionAge = a.String()
	}

	var entries []structures.LogEntry
	eat, err := operations.GetLogEntriesForChannelSince("EAT", since)
	if err != nil {
		p.Error = "the log could not be read: " + err.Error()
	}
	entries = append(entries, eat...)
	authEntries, err := operations.GetLogEntriesForChannelSince("AUTH", since)
	if err != nil && p.Error == "" {
		p.Error = "the authentication log could not be read: " + err.Error()
	}
	for _, e := range authEntries {
		if e.Operation == "login/FAIL" || e.Operation == "login/BLOCKED" {
			entries = append(entries, e)
		}
	}
	p.summaryData = summarise(entries, now)

	var b strings.Builder
	if err := summaryTemplate.Execute(&b, p); err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, err.Error())
	}
	return c.HTML(http.StatusOK, b.String())
}

// summaryHTML is the page: self-contained, no scripts, no outside styles.
const summaryHTML = `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>EAT service summary · {{ .System }}</title>
<style>
  :root { color-scheme: light dark; --bg:#f7f9f8; --fg:#1b2a2e; --muted:#607378; --line:#cdd8d5; --card:#ffffff; --bad:#b4232a; --good:#1f7a3a; }
  @media (prefers-color-scheme: dark) { :root { --bg:#172124; --fg:#dde7e5; --muted:#8fa3a7; --line:#2e4044; --card:#1d2a2d; --bad:#f2777d; --good:#6fd08c; } }
  body { margin: 0; padding: 24px; background: var(--bg); color: var(--fg); font: 14px/1.45 system-ui, sans-serif; }
  h1 { font-size: 20px; margin: 0 0 4px; } h2 { font-size: 15px; margin: 28px 0 8px; }
  .muted { color: var(--muted); } .bad { color: var(--bad); font-weight: 600; } .good { color: var(--good); }
  table { border-collapse: collapse; background: var(--card); width: 100%; max-width: 1100px; }
  th, td { text-align: left; padding: 5px 10px; border-bottom: 1px solid var(--line); vertical-align: top; }
  th { font-weight: 600; } td.n, th.n { text-align: right; font-variant-numeric: tabular-nums; }
  code { font: 12.5px ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; }
  .error { border: 1px solid var(--bad); color: var(--bad); padding: 8px 12px; max-width: 1100px; }
</style>
</head>
<body>
<h1>EAT service summary</h1>
<div class="muted">{{ .System }} · janeserver {{ .Version }} · as of {{ when .Now }} · from {{ .Entries }} log entries of the last day · reload the page to update</div>
{{ if .Error }}<p class="error">{{ .Error }}</p>{{ end }}

<h2>Activity</h2>
<table>
<tr><th></th>{{ range .Windows }}<th class="n">last {{ .Name }}</th>{{ end }}</tr>
<tr><td>Tokens issued</td>{{ range .Windows }}<td class="n">{{ .Issued }}</td>{{ end }}</tr>
<tr><td>Tokens refused</td>{{ range .Windows }}<td class="n">{{ if .Refused }}<span class="bad">{{ .Refused }}</span>{{ else }}0{{ end }}</td>{{ end }}</tr>
<tr><td class="muted">&nbsp;&nbsp;session still open</td>{{ range .Windows }}<td class="n muted">{{ .RefusedOpen }}</td>{{ end }}</tr>
<tr><td class="muted">&nbsp;&nbsp;evidence too old</td>{{ range .Windows }}<td class="n muted">{{ .RefusedOld }}</td>{{ end }}</tr>
<tr><td>Tokens checked (/ear/verify)</td>{{ range .Windows }}<td class="n">{{ .Verified }}</td>{{ end }}</tr>
<tr><td class="muted">&nbsp;&nbsp;not valid</td>{{ range .Windows }}<td class="n muted">{{ if .VerifiedInvalid }}<span class="bad">{{ .VerifiedInvalid }}</span>{{ else }}0{{ end }}</td>{{ end }}</tr>
<tr><td>Errors (could not read or sign)</td>{{ range .Windows }}<td class="n">{{ if .Failed }}<span class="bad">{{ .Failed }}</span>{{ else }}0{{ end }}</td>{{ end }}</tr>
<tr><td>Refused by authentication<span class="muted">*</span></td>{{ range .Windows }}<td class="n">{{ if .AuthFailed }}<span class="bad">{{ .AuthFailed }}</span>{{ else }}0{{ end }}</td>{{ end }}</tr>
</table>
<p class="muted">Last token issued: {{ when .LastIssued }} {{ ago .Now .LastIssued }}.
* Failed API keys are logged at most once an hour per address, so this is a lower bound.</p>

<h2>Requestors, last day</h2>
{{ if .Requestors }}<table>
<tr><th>User</th><th>Address</th><th class="n">Issued</th><th class="n">Refused</th><th class="n">Checked</th><th>Last seen</th></tr>
{{ range .Requestors }}<tr><td>{{ orNone .User }}</td><td><code>{{ .Address }}</code></td><td class="n">{{ .Issued }}</td><td class="n">{{ if .Refused }}<span class="bad">{{ .Refused }}</span>{{ else }}0{{ end }}</td><td class="n">{{ .Verified }}</td><td>{{ when .Last }}</td></tr>
{{ end }}</table>{{ else }}<p class="muted">No token requests in the last day.</p>{{ end }}
<p class="muted">User is "(none)" while EAT authentication is off (auth: eat:).</p>

<h2>Sessions with token requests, last day</h2>
{{ if .Sessions }}<table>
<tr><th>Session</th><th class="n">Issued</th><th class="n">Refused</th><th>Last request</th></tr>
{{ range .Sessions }}<tr><td><code>{{ .SID }}</code></td><td class="n">{{ .Issued }}</td><td class="n">{{ if .Refused }}<span class="bad">{{ .Refused }}</span>{{ else }}0{{ end }}</td><td>{{ when .Last }}</td></tr>
{{ end }}</table>{{ else }}<p class="muted">None.</p>{{ end }}

<h2>Recent events</h2>
{{ if .Recent }}<table>
<tr><th>Time</th><th>Event</th><th>User</th><th>Address</th><th>Session</th><th>Detail</th></tr>
{{ range .Recent }}<tr><td>{{ when .Time }}</td><td><code>{{ .Operation }}</code></td><td>{{ orNone .User }}</td><td><code>{{ .Address }}</code></td><td><code>{{ .Session }}</code></td><td class="muted">{{ .Detail }}</td></tr>
{{ end }}</table>{{ else }}<p class="muted">None in the last day.</p>{{ end }}

<h2>Configuration</h2>
<table>
<tr><td>Token key</td><td><code>{{ .Alg }}</code> <code>{{ .Kid }}</code></td></tr>
<tr><td>Token lifetime</td><td>default {{ .DefaultTTL }}s, maximum {{ .MaxTTL }}s</td></tr>
<tr><td>Session age limit</td><td>{{ .MaxSessionAge }}</td></tr>
<tr><td>API key required</td><td>{{ if .AuthEAT }}<span class="good">yes</span>{{ else }}<span class="bad">no</span> (auth: eat: false){{ end }}</td></tr>
</table>
</body>
</html>
`
