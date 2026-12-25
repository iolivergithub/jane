// SPDX-FileCopyrightText: (C) 2026 Ian Oliver
// SPDX-License-Identifier: BSD-3-Clause-Clear

package main

import (
	"bytes"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/go-tpm/tpm2"

	"jp/tpm"
)

// fakeJane records requests and answers like a minimal janeserver.
type fakeJane struct {
	mu       sync.Mutex
	calls    []string         // "METHOD path"
	bodies   map[string][]any // "METHOD path-prefix" -> decoded JSON bodies
	raw      map[string][]string
	evExists bool // whether GET /expectedValue/... finds one

	elements      []fakeElement // elements already in Jane, for create's checks
	elementLookup int           // if non-zero, element lookups answer this status
	claimBody     string        // if set, the body of every claim
	claimType     string        // if set, the bodytype of every claim (e.g. "*ERROR")

	ruleResults map[string]int  // rule -> result code; default 0 (Success)
	ruleErrors  map[string]bool // rule -> answer 500 without a result, as for an unknown rule
	failIntents map[string]bool // intent -> /attest fails

	wantKey  string   // if set, requests without "Authorization: Bearer <wantKey>" get 401
	authSeen []string // the Authorization header of each request

	profileStatus int    // if non-zero, PUT .../attestationprofile/... answers this status, as an old Jane would with 404
	runStatus     int    // if non-zero, POST .../runprov answers this status with runBody
	runBody       string // the answer to POST .../runprov (a report)
	queries       []string
}

func (f *fakeJane) handler(t *testing.T) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		key := r.Method + " " + r.URL.Path
		if strings.Contains(r.URL.Path, "/attestationprofile/") || strings.Contains(r.URL.Path, "/runprov") {
			key = r.Method + " /profile" + r.URL.Path // kept apart from the element calls
		}
		f.calls = append(f.calls, key)
		f.authSeen = append(f.authSeen, r.Header.Get("Authorization"))
		if f.wantKey != "" && r.Header.Get("Authorization") != "Bearer "+f.wantKey {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if b, _ := io.ReadAll(r.Body); len(b) > 0 {
			var v any
			if err := json.Unmarshal(b, &v); err != nil {
				t.Errorf("%s: body is not JSON: %s", key, b)
			}
			k := r.Method + " " + firstSeg(r.URL.Path)
			if strings.HasPrefix(key, r.Method+" /profile") {
				k = r.Method + " /profile"
			}
			f.bodies[k] = append(f.bodies[k], v)
			f.raw[k] = append(f.raw[k], string(b))
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == "PUT" && strings.HasPrefix(r.URL.Path, "/element/") && strings.Contains(r.URL.Path, "/attestationprofile/"):
			if f.profileStatus != 0 {
				w.WriteHeader(f.profileStatus)
				io.WriteString(w, `{"message":"Not Found"}`)
				return
			}
			io.WriteString(w, `{"itemid":"E1","error":""}`)
		case r.Method == "POST" && strings.HasPrefix(r.URL.Path, "/element/") && strings.Contains(r.URL.Path, "/runprov"):
			f.queries = append(f.queries, r.URL.RawQuery)
			if f.runStatus != 0 {
				w.WriteHeader(f.runStatus)
			}
			io.WriteString(w, f.runBody)
		case r.Method == "POST" && r.URL.Path == "/session":
			io.WriteString(w, `{"itemid":"S1"}`)
		case r.Method == "DELETE" && strings.HasPrefix(r.URL.Path, "/session/"):
			io.WriteString(w, `{}`)
		case r.Method == "GET" && (r.URL.Path == "/elements" || strings.HasPrefix(r.URL.Path, "/elements/name/") ||
			strings.HasPrefix(r.URL.Path, "/element/")):
			if f.elementLookup != 0 {
				w.WriteHeader(f.elementLookup)
				io.WriteString(w, `{"error":"database unavailable"}`)
				return
			}
			f.answerElementLookup(w, r.URL.Path)
		case r.URL.Path == "/element":
			io.WriteString(w, `{"itemid":"E1"}`)
		case r.Method == "POST" && r.URL.Path == "/attest":
			var a struct{ PID string }
			json.Unmarshal([]byte(f.raw["POST /attest"][len(f.raw["POST /attest"])-1]), &a)
			if f.failIntents[a.PID] {
				w.WriteHeader(http.StatusInternalServerError)
				io.WriteString(w, `{"itemid":"","error":"endpoint unreachable"}`)
				return
			}
			io.WriteString(w, `{"itemid":"C1"}`)
		case r.Method == "GET" && strings.HasPrefix(r.URL.Path, "/claim/"):
			body := f.claimBody
			if body == "" {
				body = `{"machineid":"abc123",
				"quote":{"attested":{"pcrdigest":"deadbeef"},"firmwareVersion":9007199254740993},
				"efivars":` + fakeEfivars + `,"count":6}`
			}
			io.WriteString(w, `{"itemid":"C1","bodytype":"`+f.claimType+`","body":`+body+`}`)
		case r.Method == "POST" && r.URL.Path == "/verify":
			var v struct{ Rule string }
			json.Unmarshal([]byte(f.raw["POST /verify"][len(f.raw["POST /verify"])-1]), &v)
			if f.ruleErrors[v.Rule] {
				w.WriteHeader(http.StatusInternalServerError)
				io.WriteString(w, `{"message":"Internal Server Error"}`)
				return
			}
			code := f.ruleResults[v.Rule]
			w.WriteHeader(http.StatusAccepted)
			fmt.Fprintf(w, `{"itemid":"R-%s","result":%d,"error":""}`, v.Rule, code)
		case r.Method == "GET" && strings.HasPrefix(r.URL.Path, "/expectedValue/"):
			if f.evExists {
				io.WriteString(w, `{"itemid":"EV9"}`)
			} else {
				w.WriteHeader(http.StatusNotFound)
				io.WriteString(w, `{"error":"not found"}`)
			}
		case r.URL.Path == "/expectedValue":
			io.WriteString(w, `{"itemid":"EV1"}`)
		default:
			t.Errorf("unexpected request %s", key)
			w.WriteHeader(http.StatusNotFound)
		}
	}
}

type fakeElement struct{ ID, Name, MachineID string }

func (f *fakeJane) answerElementLookup(w http.ResponseWriter, path string) {
	var ids []string
	switch {
	case path == "/elements":
		for _, e := range f.elements {
			ids = append(ids, e.ID)
		}
	case strings.HasPrefix(path, "/elements/name/"):
		name := strings.TrimPrefix(path, "/elements/name/")
		for _, e := range f.elements {
			if e.Name == name {
				ids = append(ids, e.ID)
			}
		}
	default: // /element/<id>
		id := strings.TrimPrefix(path, "/element/")
		for _, e := range f.elements {
			if e.ID == id {
				fmt.Fprintf(w, `{"itemid":%q,"name":%q,"host":{"machineid":%q}}`, e.ID, e.Name, e.MachineID)
				return
			}
		}
		w.WriteHeader(http.StatusInternalServerError)
		io.WriteString(w, `{"error":"no such element"}`)
		return
	}
	b, _ := json.Marshal(map[string]any{"elements": ids, "length": len(ids)}) // null when empty, as janeserver sends
	w.Write(b)
}

// mutations counts the requests that change anything in Jane.
func (f *fakeJane) mutations() int {
	n := 0
	for _, k := range []string{"POST /element", "PUT /element", "POST /expectedValue", "PUT /expectedValue", "POST /attest", "POST /session"} {
		n += f.count(k)
	}
	return n
}

func firstSeg(p string) string {
	s := strings.SplitN(strings.TrimPrefix(p, "/"), "/", 2)
	return "/" + s[0]
}

func (f *fakeJane) count(key string) int {
	n := 0
	for _, c := range f.calls {
		if c == key || strings.HasPrefix(c, key+"/") {
			n++
		}
	}
	return n
}

type harness struct {
	pv   *Provisioner
	jane *fakeJane
	tpm  *fakeTPM
}

func newHarness(t *testing.T, op string) *harness {
	t.Helper()
	p, err := loadProvisioningFile("testdata/examplecreateprovisioningfile.yaml")
	if err != nil {
		t.Fatal(err)
	}
	h := &harness{jane: &fakeJane{bodies: map[string][]any{}, raw: map[string][]string{}}, tpm: newFakeTPM()}
	srv := httptest.NewServer(h.jane.handler(t))
	t.Cleanup(srv.Close)
	p.AttestationServer = srv.URL

	pv := NewProvisioner(p, op)
	pv.ReprovisionTPM = op != "attest" // as if --reprovisiontpm were given
	pv.IDFile = filepath.Join(t.TempDir(), "janeelementid")
	pv.Out = io.Discard
	pv.Now = func() time.Time { return time.Date(2026, 9, 29, 19, 53, 12, 123456000, time.UTC) }
	pv.KeyDir = t.TempDir()
	pv.OpenTPM = h.tpm.open
	pv.HostInfo = func() (HostInfo, error) {
		return HostInfo{OS: "Linux-6.1-x86_64", Arch: "x86_64", Hostname: "vm", MachineID: "abc123"}, nil
	}
	h.pv = pv
	return h
}

func TestLoadExampleFile(t *testing.T) {
	p, err := loadProvisioningFile("testdata/examplecreateprovisioningfile.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if p.TPM2.EK.Handle != "0x810100EE" || p.TPM2.AK.Handle != "0x810100AA" {
		t.Errorf("handles = %q, %q", p.TPM2.EK.Handle, p.TPM2.AK.Handle)
	}
	if len(p.EVS) != 7 {
		t.Fatalf("got %d evs, want 7", len(p.EVS))
	}
	first := p.EVS[0]
	if first.IntentID != "std::intent::sys::info" || first.Spec.Type != "sysmachineid" || len(first.Spec.Rules) != 3 {
		t.Errorf("first ev = %+v", first)
	}
	if p.EVS[1].IntentID != "std::intent::sha256::crtm::pcr0" {
		t.Errorf("ev order not kept: %s", p.EVS[1].IntentID)
	}
	if got := p.ProvisionWorklist[len(p.ProvisionWorklist)-1]; got != "processevs" {
		t.Errorf("last worklist item = %s (the commented-out step should be skipped)", got)
	}
	if p.Endpoints["tarzan"].Protocol != "A10HTTPRESTv2" {
		t.Errorf("endpoints = %+v", p.Endpoints)
	}
}

func TestUnquotedHexHandleStaysLiteral(t *testing.T) {
	f := filepath.Join(t.TempDir(), "p.yaml")
	os.WriteFile(f, []byte("attestationserver: http://x\ntpm2:\n  ek:\n    handle: 0x810100EE\n"), 0o644)
	p, err := loadProvisioningFile(f)
	if err != nil {
		t.Fatal(err)
	}
	if p.TPM2.EK.Handle != "0x810100EE" {
		t.Errorf("handle = %q", p.TPM2.EK.Handle)
	}
}

func TestEVEntryRejectsMultipleIntents(t *testing.T) {
	f := filepath.Join(t.TempDir(), "p.yaml")
	os.WriteFile(f, []byte("attestationserver: http://x\nevs:\n  - a:\n      protocol: t\n    b:\n      protocol: t\n"), 0o644)
	if _, err := loadProvisioningFile(f); err == nil {
		t.Error("expected an error for an evs entry with two intents")
	}
}

func TestCreateRunsWholeWorklist(t *testing.T) {
	h := newHarness(t, "create")
	// keys from an earlier provisioning, to be replaced
	h.tpm.objs[0x810100EE] = fakeKey(0x810100EE, tpm2.RSAEKTemplate, 9)
	h.tpm.objs[0x810100AA] = fakeKey(0x810100AA, tpm.AKTemplate, 9)

	e, err := h.pv.ProcessWorklist()
	if err != nil {
		t.Fatal(err)
	}

	// TPM: old keys evicted, new ones created, device opened once and closed.
	wantLog := []string{"evict 0x810100EE", "evict 0x810100AA", "createek 0x810100EE", "createak 0x810100EE 0x810100AA"}
	if !slices.Equal(h.tpm.log, wantLog) {
		t.Errorf("tpm log = %v, want %v", h.tpm.log, wantLog)
	}
	if !slices.Equal(h.tpm.opened, []string{"/dev/tpmrm0"}) || h.tpm.closed != 1 {
		t.Errorf("opened %v, closed %d times", h.tpm.opened, h.tpm.closed)
	}

	// Key files as tpm2-tools wrote them.
	ek, ak := h.tpm.objs[0x810100EE], h.tpm.objs[0x810100AA]
	ekPub, _ := os.ReadFile(filepath.Join(h.pv.KeyDir, "ek.pub"))
	if !bytes.Equal(ekPub, tpm2.Marshal(&ek.Public)) {
		t.Error("ek.pub is not the EK's TPM2B_PUBLIC")
	}
	akPEM, _ := os.ReadFile(filepath.Join(h.pv.KeyDir, "ak.pub"))
	blk, _ := pem.Decode(akPEM)
	if blk == nil || blk.Type != "PUBLIC KEY" {
		t.Fatalf("ak.pub is not a PEM public key: %q", akPEM)
	}
	if _, err := x509.ParsePKIXPublicKey(blk.Bytes); err != nil {
		t.Errorf("ak.pub: %v", err)
	}
	if akName, _ := os.ReadFile(filepath.Join(h.pv.KeyDir, "ak.name")); !bytes.Equal(akName, ak.Name.Buffer) {
		t.Error("ak.name is not the AK's name")
	}

	// Element: created and ID written.
	if e.Host == nil || e.UEFI == nil || e.IMA == nil || e.TPM2 == nil {
		t.Errorf("element missing sections: %+v", e)
	}
	want := "Debian 13 VMElement name: (Debian13VM) Entry added at 2026-09-29 19:53:12.123456+00:00 UTC"
	if e.Description != want {
		t.Errorf("description = %q", e.Description)
	}
	if id, _ := os.ReadFile(h.pv.IDFile); string(id) != "E1" {
		t.Errorf("id file = %q", id)
	}
	el := h.jane.bodies["POST /element"][0].(map[string]any)
	if _, ok := el["itemid"]; ok {
		t.Error("create should not send itemid")
	}
	elAK := el["tpm2"].(map[string]any)["ak"].(map[string]any)
	if elAK["handle"] != "0x810100AA" || elAK["name"] != ak.NameHex() {
		t.Errorf("element tpm2 = %v", el["tpm2"])
	}
	// public is base64 TPM2B_PUBLIC, decodable as janeserver's ParseTPMKey does
	raw, err := base64.StdEncoding.DecodeString(elAK["public"].(string))
	if err != nil {
		t.Fatal(err)
	}
	pub, err := tpm2.Unmarshal[tpm2.TPM2BPublic](raw)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(pub.Bytes(), ak.Public.Bytes()) {
		t.Error("element AK public does not match the TPM's")
	}
	if el["uefi"].(map[string]any)["eventlog"] != uefiEventLog {
		t.Errorf("element uefi = %v", el["uefi"])
	}

	// EVs: one session, 7 attestations, 3 typed EVs created, no rules run (#72).
	j := h.jane
	for key, n := range map[string]int{
		"POST /session": 1, "DELETE /session": 1, "POST /attest": 7, "GET /claim": 7,
		"GET /expectedValue": 4, "POST /expectedValue": 4, "PUT /expectedValue": 0, "POST /verify": 0,
	} {
		if got := j.count(key); got != n {
			t.Errorf("%s called %d times, want %d", key, got, n)
		}
	}
	if last := j.calls[len(j.calls)-1]; last != "DELETE /session/S1" {
		t.Errorf("last call = %s, want the session closed", last)
	}

	at := j.bodies["POST /attest"][0].(map[string]any)
	if at["eid"] != "E1" || at["pid"] != "std::intent::sys::info" || at["epn"] != "tarzan" || at["sid"] != "S1" {
		t.Errorf("attest body = %v", at)
	}

	evs := j.bodies["POST /expectedValue"]
	sys := evs[0].(map[string]any)
	if sys["name"] != "Debian13VM---std::intent::sys::info" ||
		sys["evs"].(map[string]any)["machineid"] != "abc123" {
		t.Errorf("sysmachineid ev = %v", sys)
	}
	q := evs[1].(map[string]any)
	if q["name"] != "Debian13VM---std::intent::sha256::crtm::pcr0-std::intent::sha256::crtm::pcr0" {
		t.Errorf("quote ev name = %v", q["name"])
	}
	qe := q["evs"].(map[string]any)
	if qe["attestedValue"] != "deadbeef" {
		t.Errorf("quote evs = %v", qe)
	}
	// 2^53+1 must survive exactly (it would round through float64).
	if !strings.Contains(j.raw["POST /expectedValue"][1], `"firmwareVersion":9007199254740993`) {
		t.Errorf("firmwareVersion not passed through exactly: %s", j.raw["POST /expectedValue"][1])
	}
	if q["description"] != "Debian13VM---tpm2quote at 2026-09-29 19:53:12.123456+00:00 UTC" {
		t.Errorf("quote description = %v", q["description"])
	}
}

func TestUpdateUsesIDFileAndUpdatesEVs(t *testing.T) {
	h := newHarness(t, "update")
	h.jane.evExists = true
	os.WriteFile(h.pv.IDFile, []byte("E1\n"), 0o644)

	if code := h.pv.Run(); code != 0 {
		t.Fatalf("exit code %d", code)
	}
	el := h.jane.bodies["PUT /element"]
	if len(el) != 1 || el[0].(map[string]any)["itemid"] != "E1" {
		t.Errorf("PUT /element bodies = %v", el)
	}
	puts := h.jane.bodies["PUT /expectedValue"]
	if len(puts) != 4 || puts[0].(map[string]any)["itemid"] != "EV9" {
		t.Errorf("PUT /expectedValue bodies = %v", puts)
	}
	if h.jane.count("POST /expectedValue") != 0 {
		t.Error("existing EVs should be updated, not created")
	}
}

func TestUpdateWithoutIDFileFails(t *testing.T) {
	h := newHarness(t, "update")
	if code := h.pv.Run(); code != 1 {
		t.Errorf("exit code %d, want 1", code)
	}
	if len(h.jane.calls) != 0 {
		t.Errorf("no requests expected, got %v", h.jane.calls)
	}
}

func TestProcessEVsWithoutElementFails(t *testing.T) {
	h := newHarness(t, "create")
	h.pv.P.ProvisionWorklist = []string{"processevs"}
	if _, err := h.pv.ProcessWorklist(); err == nil {
		t.Error("expected an error without processelement first")
	}
}

func TestPlainProcessEVsRunsNoRules(t *testing.T) {
	h := newHarness(t, "create")
	h.pv.P.ProvisionWorklist = []string{"processelement", "processevs"}
	if _, err := h.pv.ProcessWorklist(); err != nil {
		t.Fatal(err)
	}
	if n := h.jane.count("POST /verify"); n != 0 {
		t.Errorf("verify called %d times", n)
	}
}

// Without --reprovisiontpm, create and update leave the TPM alone (tpmclear
// and tpmprovision are skipped and reported); with it they run, unasked.
func TestTPMStepsNeedReprovisionFlag(t *testing.T) {
	for _, op := range []string{"create", "update"} {
		h := newHarness(t, op)
		h.pv.ReprovisionTPM = false
		h.pv.P.ProvisionWorklist = []string{"tpmclear", "tpmprovision"}
		var out bytes.Buffer
		h.pv.Out = &out
		if _, err := h.pv.ProcessWorklist(); err != nil {
			t.Fatal(err)
		}
		if len(h.tpm.log) != 0 {
			t.Errorf("%s without --reprovisiontpm changed the TPM: %v", op, h.tpm.log)
		}
		if strings.Count(out.String(), "give --reprovisiontpm") != 2 {
			t.Errorf("%s: skipped steps not reported:\n%s", op, out.String())
		}

		h.pv.ReprovisionTPM = true
		if _, err := h.pv.ProcessWorklist(); err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(h.tpm.log, "createek 0x810100EE") {
			t.Errorf("%s with --reprovisiontpm: tpm log = %v", op, h.tpm.log)
		}
	}
}

// attest never opens the TPM, whatever the worklist or flags say.
func TestAttestNeverTouchesTPM(t *testing.T) {
	h := newHarness(t, "attest")
	h.pv.ReprovisionTPM = true // even if set by mistake
	h.pv.P.ProvisionWorklist = []string{"tpmclear", "tpmprovision", "collecttpm2"}
	h.pv.Out = io.Discard
	h.pv.ProcessWorklist()
	os.WriteFile(h.pv.IDFile, []byte("E1"), 0o444)
	h.pv.Run()
	if len(h.tpm.opened) != 0 || len(h.tpm.log) != 0 {
		t.Errorf("attest touched the TPM: opened %v, log %v", h.tpm.opened, h.tpm.log)
	}
	if _, err := h.pv.device(); err == nil {
		t.Error("device() should refuse for attest")
	}
}

func TestReprovisionFlagOnlyForCreateAndUpdate(t *testing.T) {
	if code := run([]string{"attest", "testdata/examplecreateprovisioningfile.yaml", "--reprovisiontpm"}); code != exitUsage {
		t.Errorf("attest --reprovisiontpm: exit %d, want %d", code, exitUsage)
	}
}

func TestServerErrorWithoutItemID(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		io.WriteString(w, `{"error":"boom"}`)
	}))
	defer srv.Close()
	_, err := NewClient(srv.URL).CreateElement(&Element{Name: "x"})
	if err == nil || !strings.Contains(err.Error(), "boom") {
		t.Errorf("err = %v", err)
	}
}

func TestRunCLIValidation(t *testing.T) {
	for _, args := range [][]string{
		{},
		{"create"},
		{"delete", "testdata/examplecreateprovisioningfile.yaml"},
		{"attest"},
		{"create", "testdata/nope.yaml"},
		{"create", "x.yaml", "--bogus"},
	} {
		if code := run(args); code == 0 {
			t.Errorf("run(%v) = 0, want non-zero", args)
		}
	}
}

func TestCollectHostInfo(t *testing.T) {
	if _, err := os.Stat("/etc/machine-id"); err != nil {
		t.Skip("no /etc/machine-id")
	}
	h, err := collectHostInfo()
	if err != nil {
		t.Fatal(err)
	}
	if h.Arch == "" || h.Hostname == "" || h.MachineID == "" || !strings.Contains(h.OS, h.Arch) {
		t.Errorf("host info = %+v", h)
	}
}

func TestProvisionOverExistingKeysFails(t *testing.T) {
	h := newHarness(t, "create")
	h.tpm.objs[0x810100EE] = fakeKey(0x810100EE, tpm2.RSAEKTemplate, 9)
	h.pv.P.ProvisionWorklist = []string{"tpmprovision", "processelement"}
	_, err := h.pv.ProcessWorklist()
	if !errors.Is(err, tpm.ErrHandleInUse) {
		t.Errorf("err = %v, want ErrHandleInUse", err)
	}
	if len(h.jane.calls) != 0 {
		t.Error("nothing should be registered after a TPM failure")
	}
}

func TestBadHandleFails(t *testing.T) {
	h := newHarness(t, "create")
	h.pv.P.TPM2.AK.Handle = "0x01"
	h.pv.P.ProvisionWorklist = []string{"tpmclear"}
	if _, err := h.pv.ProcessWorklist(); err == nil || !strings.Contains(err.Error(), "tpm2.ak.handle") {
		t.Errorf("err = %v", err)
	}
}

func TestCollectTPM2WithoutTPM(t *testing.T) {
	h := newHarness(t, "create")
	h.pv.OpenTPM = func(string) (TPMDevice, string, error) { return nil, "", errors.New("no TPM here") }
	h.pv.P.ProvisionWorklist = []string{"collecttpm2"}
	e, err := h.pv.ProcessWorklist()
	if err != nil {
		t.Fatal(err)
	}
	if e.TPM2 == nil || e.TPM2.EK.Handle != "0x810100EE" || e.TPM2.EK.Public != "" {
		t.Errorf("tpm2 = %+v", e.TPM2)
	}
}

func TestCollectTPM2KeepsGivenValues(t *testing.T) {
	h := newHarness(t, "create")
	h.tpm.objs[0x810100EE] = fakeKey(0x810100EE, tpm2.RSAEKTemplate, 9)
	h.pv.P.TPM2.EK.Public, h.pv.P.TPM2.EK.Name = "given", "given-name"
	h.pv.P.ProvisionWorklist = []string{"collecttpm2"}
	e, err := h.pv.ProcessWorklist()
	if err != nil {
		t.Fatal(err)
	}
	if e.TPM2.EK.Public != "given" || e.TPM2.EK.Name != "given-name" {
		t.Errorf("EK = %+v", e.TPM2.EK)
	}
	if e.TPM2.AK.Public != "" { // no AK in the TPM
		t.Errorf("AK = %+v", e.TPM2.AK)
	}
}

func attestHarness(t *testing.T) *harness {
	h := newHarness(t, "attest")
	os.WriteFile(h.pv.IDFile, []byte("E1\n"), 0o644)
	return h
}

func TestAttestAllPass(t *testing.T) {
	h := attestHarness(t)
	var out bytes.Buffer
	h.pv.Out = &out
	if code := h.pv.Run(); code != exitOK {
		t.Fatalf("exit %d\n%s", code, out.String())
	}
	j := h.jane
	for key, n := range map[string]int{
		"POST /session": 1, "DELETE /session": 1, "POST /attest": 7, "GET /claim": 7, "POST /verify": 18,
		// attest changes nothing and ignores the worklist
		"POST /element": 0, "PUT /element": 0, "GET /expectedValue": 0, "POST /expectedValue": 0, "PUT /expectedValue": 0,
	} {
		if got := j.count(key); got != n {
			t.Errorf("%s called %d times, want %d", key, got, n)
		}
	}
	if len(h.tpm.opened) != 0 {
		t.Error("attest should not open the TPM")
	}
	if j.bodies["POST /attest"][0].(map[string]any)["eid"] != "E1" {
		t.Error("attest should use the element ID from the ID file")
	}
	for _, want := range []string{
		"Attestation of Debian13VM (element E1), session S1",
		"PASS   tpm2_validNonce",
		"no rules listed; claim collected only",
		"Attestation PASSED: 18 rules passed, 0 failed, 0 of 7 intents could not be attested",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output lacks %q:\n%s", want, out.String())
		}
	}
}

func TestAttestReportsFailures(t *testing.T) {
	h := attestHarness(t)
	h.jane.ruleResults = map[string]int{"tpm2_firmware": ResultFail, "sys_machineID_Agent": ResultMissingExpectedValue}
	h.jane.ruleErrors = map[string]bool{"tpm2_safe": true}
	h.jane.failIntents = map[string]bool{"std::intent::tpm::pcrs": true}
	var out bytes.Buffer
	h.pv.Out = &out

	report, err := h.pv.Attest()
	if err != nil {
		t.Fatal(err)
	}
	// tpm2_firmware and tpm2_safe fail on 3 intents each, plus one sys rule
	passed, failed, errs := report.Counts()
	if passed != 11 || failed != 7 || errs != 1 || report.Trusted() {
		t.Errorf("counts = %d passed, %d failed, %d errors", passed, failed, errs)
	}
	if h.jane.count("POST /attest") != 7 || h.jane.count("DELETE /session") != 1 {
		t.Error("a failing intent should not stop the run, and the session must be closed")
	}

	report.Print(h.pv)
	for _, want := range []string{
		"FAIL   tpm2_firmware: 9001 Fail",
		"FAIL   sys_machineID_Agent: 9997 MissingExpectedValue",
		"FAIL   tpm2_safe: no result (HTTP 500:",
		"ERROR  attestation failed:",
		"endpoint unreachable",
		"Attestation FAILED: 11 rules passed, 7 failed, 1 of 7 intents could not be attested",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output lacks %q:\n%s", want, out.String())
		}
	}

	if code := h.pv.Run(); code != exitNotTrust {
		t.Errorf("exit %d, want %d", code, exitNotTrust)
	}
}

func TestAttestNeedsIDFile(t *testing.T) {
	h := newHarness(t, "attest")
	if code := h.pv.Run(); code != exitError {
		t.Errorf("exit %d", code)
	}
	if len(h.jane.calls) != 0 {
		t.Errorf("no requests expected, got %v", h.jane.calls)
	}
}

func TestAttestServerUnreachable(t *testing.T) {
	h := attestHarness(t)
	h.pv.Client = NewClient("http://127.0.0.1:1")
	if code := h.pv.Run(); code != exitError {
		t.Errorf("exit %d, want %d", code, exitError)
	}
}

func TestAttestNoIntents(t *testing.T) {
	h := attestHarness(t)
	h.pv.P.EVS = nil
	if _, err := h.pv.Attest(); err == nil {
		t.Error("expected an error with no intents")
	}
	if len(h.jane.calls) != 0 {
		t.Error("no session should be opened")
	}
}

func TestProcessEVsRunsNoRules(t *testing.T) {
	h := newHarness(t, "create")
	h.pv.P.ProvisionWorklist = []string{"processelement", "processevs"}
	if _, err := h.pv.ProcessWorklist(); err != nil {
		t.Fatal(err)
	}
	if n := h.jane.count("POST /verify"); n != 0 {
		t.Errorf("verify called %d times; create/update run no rules (#72)", n)
	}
	if h.jane.count("POST /expectedValue") == 0 {
		t.Error("expected values should be recorded")
	}
}

// processevs_withrules, a deprecated alias since 1.5.3, was removed in 1.5.6
// (#81): it is now an unknown step, so no expected values are recorded.
func TestWithRulesAliasRemoved(t *testing.T) {
	h := newHarness(t, "create")
	var out bytes.Buffer
	h.pv.Out = &out
	h.pv.P.ProvisionWorklist = []string{"processelement", "processevs_withrules"}
	if _, err := h.pv.ProcessWorklist(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Unknown provision work command processevs_withrules") {
		t.Errorf("output:\n%s", out.String())
	}
	if n := h.jane.count("POST /expectedValue") + h.jane.count("PUT /expectedValue"); n != 0 {
		t.Errorf("%d expected values written by a removed step", n)
	}
}

// -u/--unsafe was removed in 1.5.4: it is an unknown option now.
func TestUnsafeFlagRemoved(t *testing.T) {
	for _, f := range []string{"-u", "--unsafe"} {
		if code := run([]string{"update", "testdata/examplecreateprovisioningfile.yaml", f}); code != exitUsage {
			t.Errorf("%s: exit %d, want %d", f, code, exitUsage)
		}
	}
}

// The provisioning file's element type reaches Jane; without one the field is
// left out (#118).
func TestElementType(t *testing.T) {
	for _, typ := range []string{"virtual-machine", ""} {
		h := newHarness(t, "create")
		h.pv.P.Element.ElementType = typ
		h.pv.P.ProvisionWorklist = []string{"processelement"}
		if _, err := h.pv.ProcessWorklist(); err != nil {
			t.Fatal(err)
		}
		el := h.jane.bodies["POST /element"][0].(map[string]any)
		got, present := el["elementtype"]
		if typ == "" && present || typ != "" && got != typ {
			t.Errorf("type %q: element body has elementtype %v (present %v)", typ, got, present)
		}
	}
}
