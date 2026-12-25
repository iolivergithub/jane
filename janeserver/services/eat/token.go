// SPDX-FileCopyrightText: (C) 2026 Ian Oliver
// SPDX-License-Identifier: BSD-3-Clause-Clear

package eat

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"a10/operations"
	"a10/signing"
	"a10/structures"
	"a10/utilities"
)

// The EAR profile (draft-ietf-rats-ear-04) the tokens follow.
const earProfile = "tag:ietf.org,2026:rats/ear#04"

// The token type in the JOSE header.
const tokenType = "eat+jwt"

// statusNone is the AR4SI trustworthiness tier "none": no claim is made. There is no decision
// logic, so every appraisal carries it.
const statusNone = "none"

// earToken is the claims set of a token: an EAR with Jane's own (private) claims.
type earToken struct {
	Profile    string               `json:"eat_profile"`
	IssuedAt   int64                `json:"iat"`
	Expires    int64                `json:"exp"`
	ID         string               `json:"jti"`
	Nonce      string               `json:"eat_nonce,omitempty"`
	VerifierID verifierID           `json:"ear.verifier-id"`
	Session    tokenSession         `json:"jane.session"`
	Submods    map[string]appraisal `json:"submods"`
}

type verifierID struct {
	Developer string `json:"developer"`
	Build     string `json:"build"`
}

// tokenSession describes the session the token is for and the sessions under it that are included.
type tokenSession struct {
	SID          string   `json:"sid"`
	Parent       string   `json:"parent,omitempty"`
	Opened       string   `json:"opened"`
	Closed       string   `json:"closed"`
	Evidence     string   `json:"evidence"`               // when the oldest included session closed: the age of the evidence
	Profile      string   `json:"profile,omitempty"`      // the attestation profile, for a profile run
	Children     []string `json:"children,omitempty"`     // sessions under this one whose results are included
	OpenChildren []string `json:"openchildren,omitempty"` // sessions under this one still open, left out
	Server       string   `json:"server"`                 // system: name: of the Jane that issued the token
}

// appraisal is one submod: one element.
type appraisal struct {
	Status  string        `json:"ear.status"`
	Element tokenElement  `json:"jane.element"`
	Results []tokenResult `json:"jane.results"`
	Cnf     *confirmation `json:"cnf,omitempty"`
}

type tokenElement struct {
	EID  string `json:"eid"`
	Name string `json:"name"`
	Type string `json:"type,omitempty"`
}

// tokenResult refers to a result in Jane by its item ID, with enough to read it without Jane.
type tokenResult struct {
	SID    string `json:"sid"`
	RID    string `json:"rid"`
	CID    string `json:"cid"`
	Intent string `json:"intent"`
	Rule   string `json:"rule"`
	EV     string `json:"ev,omitempty"`
	Result string `json:"result"`
	Code   int    `json:"code"`
}

// confirmation is the cnf claim (RFC 7800): the element's TPM attestation key.
type confirmation struct {
	JWK map[string]any `json:"jwk"`
}

// tokenRequest is the optional body of POST /ear/session/:sid.
type tokenRequest struct {
	Nonce    string `json:"nonce"`
	TTL      int    `json:"ttl"`      // seconds; 0 means the default
	Children *bool  `json:"children"` // include the sessions under this one; missing means true
}

// The errors the token endpoint maps to HTTP status codes.
var (
	errSessionOpen = fmt.Errorf("session is still open")
	errSessionOld  = fmt.Errorf("session is too old")
)

// evidenceTime is when the oldest of the included sessions closed: the token can be no
// fresher than that.
func (g gathered) evidenceTime() time.Time {
	oldest := g.root.Timing.Closed
	for _, s := range g.sessions {
		if s.Timing.Closed != 0 && s.Timing.Closed < oldest {
			oldest = s.Timing.Closed
		}
	}
	return time.Unix(0, int64(oldest))
}

// lifetime is the token's lifetime: ttl, but ending no later than maxAge after the evidence
// (maxAge 0: no limit). If that point has already passed, errSessionOld.
func lifetime(now, evidence time.Time, ttl, maxAge time.Duration) (time.Duration, error) {
	if maxAge <= 0 {
		return ttl, nil
	}
	left := evidence.Add(maxAge).Sub(now).Truncate(time.Second)
	if left < time.Second {
		return 0, errSessionOld
	}
	if left < ttl {
		return left, nil
	}
	return ttl, nil
}

// gathered is everything a token is made from.
type gathered struct {
	root         structures.Session
	sessions     []structures.Session // root first, then the sessions under it, breadth first
	openChildren []string
	claims       map[string]structures.Claim
	results      []structures.Result // in session order, each session's results in its list's order
}

// gather reads the session sid and, if children is true, the closed sessions under it at any
// depth, with all their claims and results. The session sid must be closed.
func gather(sid string, children bool) (gathered, error) {
	g := gathered{claims: map[string]structures.Claim{}}

	root, err := operations.GetSessionByItemID(sid)
	if err != nil {
		return g, err
	}
	if root.Timing.Closed == 0 {
		return g, errSessionOpen
	}
	g.root = root
	g.sessions = []structures.Session{root}

	if children {
		visited := map[string]bool{root.ItemID: true}
		queue := []string{root.ItemID}
		for len(queue) > 0 {
			parent := queue[0]
			queue = queue[1:]
			kids, err := operations.GetSessionsByParent(parent)
			if err != nil {
				return g, fmt.Errorf("reading the sessions under %v: %w", parent, err)
			}
			for _, k := range kids {
				if visited[k.ItemID] {
					continue
				}
				visited[k.ItemID] = true
				if k.Timing.Closed == 0 {
					g.openChildren = append(g.openChildren, k.ItemID)
					continue
				}
				full, err := operations.GetSessionByItemID(k.ItemID)
				if err != nil {
					return g, fmt.Errorf("reading session %v: %w", k.ItemID, err)
				}
				g.sessions = append(g.sessions, full)
				queue = append(queue, k.ItemID)
			}
		}
	}

	for _, s := range g.sessions {
		for _, cid := range s.ClaimList {
			if _, ok := g.claims[cid]; ok {
				continue
			}
			c, err := operations.GetClaimByItemID(cid)
			if err != nil {
				return g, fmt.Errorf("reading claim %v of session %v: %w", cid, s.ItemID, err)
			}
			g.claims[cid] = c
		}
		for _, rid := range s.ResultList {
			r, err := operations.GetResultByItemID(rid)
			if err != nil {
				return g, fmt.Errorf("reading result %v of session %v: %w", rid, s.ItemID, err)
			}
			g.results = append(g.results, r)
			if _, ok := g.claims[r.ClaimID]; !ok && r.ClaimID != "" {
				// a result of a claim from elsewhere; its claim gives the intent and element
				if c, err := operations.GetClaimByItemID(r.ClaimID); err == nil {
					g.claims[r.ClaimID] = c
				}
			}
		}
	}
	return g, nil
}

// assemble makes the token's claims set from what gather read. It reads nothing itself.
func assemble(g gathered, nonce string, now time.Time, ttl time.Duration, id, server string) earToken {
	t := earToken{
		Profile:    earProfile,
		IssuedAt:   now.Unix(),
		Expires:    now.Add(ttl).Unix(),
		ID:         id,
		Nonce:      nonce,
		VerifierID: verifierID{Developer: "https://github.com/iolivergithub/jane", Build: "janeserver " + version + " build " + build},
		Session: tokenSession{
			SID:          g.root.ItemID,
			Parent:       g.root.Parent,
			Opened:       timestamp(g.root.Timing.Opened),
			Closed:       timestamp(g.root.Timing.Closed),
			Evidence:     g.evidenceTime().UTC().Format(time.RFC3339Nano),
			OpenChildren: g.openChildren,
			Server:       server,
		},
		Submods: map[string]appraisal{},
	}
	if g.root.AttestationProfileRun != nil {
		t.Session.Profile = g.root.AttestationProfileRun.Name
	}
	for _, s := range g.sessions[1:] {
		t.Session.Children = append(t.Session.Children, s.ItemID)
	}

	// The element of each submod is taken from the claims' snapshots (the element as it was
	// attested), the latest claim winning; an element with only results falls back to its item ID.
	snapshots := map[string]structures.Claim{}
	for _, s := range g.sessions {
		for _, cid := range s.ClaimList {
			c, ok := g.claims[cid]
			if !ok {
				continue
			}
			eid := c.Header.Element.ItemID
			if old, ok := snapshots[eid]; !ok || c.Header.Timing.Received >= old.Header.Timing.Received {
				snapshots[eid] = c
			}
			if _, ok := t.Submods[eid]; !ok {
				t.Submods[eid] = appraisal{Status: statusNone, Results: []tokenResult{}}
			}
		}
	}

	resultSession := map[string]string{}
	for _, s := range g.sessions {
		for _, rid := range s.ResultList {
			resultSession[rid] = s.ItemID
		}
	}
	for _, r := range g.results {
		a, ok := t.Submods[r.ElementID]
		if !ok {
			a = appraisal{Status: statusNone, Results: []tokenResult{}}
		}
		intent := ""
		if c, ok := g.claims[r.ClaimID]; ok {
			intent = c.Header.Intent.Name
			if _, ok := snapshots[r.ElementID]; !ok && c.Header.Element.ItemID == r.ElementID {
				snapshots[r.ElementID] = c
			}
		}
		a.Results = append(a.Results, tokenResult{
			SID:    resultSession[r.ItemID],
			RID:    r.ItemID,
			CID:    r.ClaimID,
			Intent: intent,
			Rule:   r.RuleName,
			EV:     r.ExpectedValue.ItemID,
			Result: resultName(r.Result),
			Code:   int(r.Result),
		})
		t.Submods[r.ElementID] = a
	}

	for eid, a := range t.Submods {
		a.Element = tokenElement{EID: eid}
		if c, ok := snapshots[eid]; ok {
			e := c.Header.Element
			a.Element.Name = e.Name
			a.Element.Type = e.ElementType
			if jwk := akJWK(e.TPM2.AK.Public); jwk != nil {
				a.Cnf = &confirmation{JWK: jwk}
			}
		}
		t.Submods[eid] = a
	}
	return t
}

// akJWK is the JWK of an element's AK (tpm2.ak.public, a base64 TPM2B_PUBLIC), or nil if
// there is none or it cannot be used (as for the tpm2 rules, only RSA AKs are read today).
func akJWK(public string) map[string]any {
	if public == "" {
		return nil
	}
	b, err := base64.StdEncoding.DecodeString(public)
	if err != nil {
		return nil
	}
	pub, err := utilities.ParseTPMKey(b)
	if err != nil {
		return nil
	}
	jwk, err := publicJWK(pub)
	if err != nil {
		return nil
	}
	return jwk
}

// timestamp formats one of Jane's timestamps (nanoseconds since 1970) as RFC 3339 in UTC.
func timestamp(t structures.Timestamp) string {
	if t == 0 {
		return ""
	}
	return time.Unix(0, int64(t)).UTC().Format(time.RFC3339Nano)
}

// resultName is the machine-readable name of a result value.
func resultName(v structures.ResultValue) string {
	switch v {
	case structures.Success:
		return "Success"
	case structures.Fail:
		return "Fail"
	case structures.VerifyCallFailure:
		return "VerifyCallFailure"
	case structures.VerifyClaimErrorAttempt:
		return "VerifyClaimErrorAttempt"
	case structures.NoResult:
		return "NoResult"
	case structures.MissingExpectedValue:
		return "MissingExpectedValue"
	case structures.RuleCallFailure:
		return "RuleCallFailure"
	case structures.UnsetResultValue:
		return "UnsetResultValue"
	}
	return "Unknown"
}

// jwsHeader is the JOSE header of a token.
type jwsHeader struct {
	Alg string `json:"alg"`
	Kid string `json:"kid"`
	Typ string `json:"typ"`
}

// encode signs claims with k and returns the token in JWS compact serialisation.
func encode(k *signing.Key, claims any) (string, error) {
	h, err := json.Marshal(jwsHeader{Alg: k.Alg(), Kid: k.Kid(), Typ: tokenType})
	if err != nil {
		return "", err
	}
	p, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	input := b64.EncodeToString(h) + "." + b64.EncodeToString(p)
	sig, err := k.Sign([]byte(input))
	if err != nil {
		return "", fmt.Errorf("signing the token: %w", err)
	}
	return input + "." + b64.EncodeToString(sig), nil
}

// decoded is a token split into its parts.
type decoded struct {
	header    jwsHeader
	claims    map[string]any // the claims set as sent
	token     earToken       // the same, in Jane's form
	input     []byte         // the signed part: header "." payload
	signature []byte
}

// decode splits a token in JWS compact serialisation and reads its header and claims.
// It checks nothing else.
func decode(token string) (decoded, error) {
	var d decoded
	parts := strings.Split(strings.TrimSpace(token), ".")
	if len(parts) != 3 {
		return d, fmt.Errorf("not a JWS in compact form (header.payload.signature)")
	}
	h, err := b64.DecodeString(parts[0])
	if err != nil {
		return d, fmt.Errorf("header is not base64url: %v", err)
	}
	if err := json.Unmarshal(h, &d.header); err != nil {
		return d, fmt.Errorf("header is not JSON: %v", err)
	}
	p, err := b64.DecodeString(parts[1])
	if err != nil {
		return d, fmt.Errorf("payload is not base64url: %v", err)
	}
	if err := json.Unmarshal(p, &d.claims); err != nil {
		return d, fmt.Errorf("payload is not a JSON object: %v", err)
	}
	if err := json.Unmarshal(p, &d.token); err != nil {
		return d, fmt.Errorf("payload is not an EAR from Jane: %v", err)
	}
	d.signature, err = b64.DecodeString(parts[2])
	if err != nil {
		return d, fmt.Errorf("signature is not base64url: %v", err)
	}
	d.input = []byte(parts[0] + "." + parts[1])
	return d, nil
}
