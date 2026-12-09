package eat

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"strings"
	"testing"
	"time"

	"github.com/google/go-tpm/tpm2"

	"a10/configuration"
	"a10/signing"
	"a10/structures"
)

func testKey(t *testing.T) *signing.Key {
	t.Helper()
	k, err := signing.LoadKey("", "test token", "test: signingkey:")
	if err != nil {
		t.Fatal(err)
	}
	return k
}

// rsaAKPublic is an RSA key as a base64 TPM2B_PUBLIC, the form of tpm2.ak.public.
func rsaAKPublic(t *testing.T) (string, *rsa.PrivateKey) {
	t.Helper()
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	pub := tpm2.TPMTPublic{
		Type:             tpm2.TPMAlgRSA,
		NameAlg:          tpm2.TPMAlgSHA256,
		ObjectAttributes: tpm2.TPMAObject{FixedTPM: true, FixedParent: true, SensitiveDataOrigin: true, UserWithAuth: true, Restricted: true, SignEncrypt: true},
		Parameters: tpm2.NewTPMUPublicParms(tpm2.TPMAlgRSA, &tpm2.TPMSRSAParms{
			Symmetric: tpm2.TPMTSymDefObject{Algorithm: tpm2.TPMAlgNull},
			Scheme:    tpm2.TPMTRSAScheme{Scheme: tpm2.TPMAlgNull},
			KeyBits:   2048,
		}),
		Unique: tpm2.NewTPMUPublicID(tpm2.TPMAlgRSA, &tpm2.TPM2BPublicKeyRSA{Buffer: k.N.Bytes()}),
	}
	return base64.StdEncoding.EncodeToString(tpm2.Marshal(tpm2.New2B(pub))), k
}

func testGathered(t *testing.T) gathered {
	ak, _ := rsaAKPublic(t)
	e1 := structures.Element{ItemID: "e1", Name: "z17-lpar3", ElementType: "virtual-machine"}
	e1.TPM2.AK.Public = ak
	e2 := structures.Element{ItemID: "e2", Name: "enclave"}

	c1 := structures.Claim{ItemID: "c1"}
	c1.Header.Element = e1
	c1.Header.Intent = structures.Intent{Name: "std::intent::tpm2::quote"}
	c2 := structures.Claim{ItemID: "c2"}
	c2.Header.Element = e2
	c2.Header.Intent = structures.Intent{Name: "std::intent::nitro::pcr0"}

	root := structures.Session{ItemID: "s1", ClaimList: []string{"c1"}, ResultList: []string{"r1", "r2"},
		Timing:                structures.SessionTiming{Opened: 1765132752000000000, Closed: 1765132798000000000},
		AttestationProfileRun: &structures.ProfileRun{Name: "default"}}
	child := structures.Session{ItemID: "s2", Parent: "s1", ClaimList: []string{"c2"}, ResultList: []string{"r3"},
		Timing: structures.SessionTiming{Opened: 1, Closed: 2}}

	r1 := structures.Result{ItemID: "r1", ClaimID: "c1", ElementID: "e1", RuleName: "tpm2_firmware", Result: structures.Success,
		ExpectedValue: structures.ExpectedValue{ItemID: "ev1"}}
	r2 := structures.Result{ItemID: "r2", ClaimID: "c1", ElementID: "e1", RuleName: "tpm2_safe", Result: structures.Fail}
	r3 := structures.Result{ItemID: "r3", ClaimID: "c2", ElementID: "e2", RuleName: "nitro_pcr0", Result: structures.VerifyCallFailure}

	return gathered{
		root:         root,
		sessions:     []structures.Session{root, child},
		openChildren: []string{"s3"},
		claims:       map[string]structures.Claim{"c1": c1, "c2": c2},
		results:      []structures.Result{r1, r2, r3},
	}
}

func TestAssemble(t *testing.T) {
	now := time.Unix(1765132800, 0)
	tok := assemble(testGathered(t), "q9V3d1zR8kUeX2pLr0aYfA", now, 15*time.Minute, "jti1", "ASVR")

	if tok.Profile != earProfile || tok.IssuedAt != 1765132800 || tok.Expires != 1765133700 || tok.ID != "jti1" || tok.Nonce == "" {
		t.Fatalf("header claims: %+v", tok)
	}
	s := tok.Session
	if s.SID != "s1" || s.Profile != "default" || s.Server != "ASVR" || len(s.Children) != 1 || s.Children[0] != "s2" ||
		len(s.OpenChildren) != 1 || !strings.HasPrefix(s.Closed, "2025-") {
		t.Fatalf("jane.session: %+v", s)
	}
	if len(tok.Submods) != 2 {
		t.Fatalf("submods: %+v", tok.Submods)
	}
	a := tok.Submods["e1"]
	if a.Status != "none" || a.Element.Name != "z17-lpar3" || a.Element.Type != "virtual-machine" || len(a.Results) != 2 {
		t.Fatalf("e1: %+v", a)
	}
	if r := a.Results[0]; r.SID != "s1" || r.RID != "r1" || r.CID != "c1" || r.Intent != "std::intent::tpm2::quote" ||
		r.Rule != "tpm2_firmware" || r.EV != "ev1" || r.Result != "Success" || r.Code != 0 {
		t.Fatalf("e1 result 0: %+v", r)
	}
	if r := a.Results[1]; r.Result != "Fail" || r.Code != 9001 {
		t.Fatalf("e1 result 1: %+v", r)
	}
	if a.Cnf == nil || a.Cnf.JWK["kty"] != "RSA" || a.Cnf.JWK["e"] != "AQAB" {
		t.Fatalf("e1 cnf: %+v", a.Cnf)
	}
	b := tok.Submods["e2"]
	if b.Status != "none" || b.Cnf != nil || len(b.Results) != 1 || b.Results[0].SID != "s2" || b.Results[0].Result != "VerifyCallFailure" {
		t.Fatalf("e2: %+v", b)
	}
}

// encode and decode round-trip, and the signature verifies with the token key.
func TestEncodeDecode(t *testing.T) {
	k := testKey(t)
	tok := assemble(testGathered(t), "", time.Now(), time.Minute, "jti2", "ASVR")
	s, err := encode(k, tok)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(s, ".") != 2 {
		t.Fatalf("not compact JWS: %v", s)
	}
	d, err := decode(s)
	if err != nil {
		t.Fatal(err)
	}
	if d.header.Alg != k.Alg() || d.header.Kid != k.Kid() || d.header.Typ != "eat+jwt" {
		t.Fatalf("header: %+v", d.header)
	}
	if d.token.ID != "jti2" || d.claims["eat_profile"] != earProfile || len(d.token.Submods) != 2 {
		t.Fatalf("claims: %+v", d.token)
	}
	if err := signing.Verify(k.Public(), d.header.Alg, d.input, d.signature); err != nil {
		t.Fatalf("signature: %v", err)
	}

	// a changed payload no longer verifies
	parts := strings.Split(s, ".")
	other, _ := encode(k, assemble(testGathered(t), "", time.Now(), time.Hour, "jti3", "ASVR"))
	forged := parts[0] + "." + strings.Split(other, ".")[1] + "." + parts[2]
	d, err = decode(forged)
	if err != nil {
		t.Fatal(err)
	}
	if err := signing.Verify(k.Public(), d.header.Alg, d.input, d.signature); err == nil {
		t.Fatalf("a forged token verified")
	}

	for _, bad := range []string{"", "a.b", "a.b.c.d", "!!.e30.AA"} {
		if _, err := decode(bad); err == nil {
			t.Errorf("decode(%q) succeeded", bad)
		}
	}
}

func TestPublicJWK(t *testing.T) {
	k := testKey(t)
	jwk, err := publicJWK(k.Public())
	if err != nil {
		t.Fatal(err)
	}
	pub, _ := jwk["pub"].(string)
	if jwk["kty"] != "AKP" || jwk["alg"] != "ML-DSA-65" || len(pub) != b64.EncodedLen(1952) {
		t.Fatalf("ML-DSA JWK: %v", jwk)
	}
	ec, _ := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	jwk, err = publicJWK(&ec.PublicKey)
	if err != nil || jwk["kty"] != "EC" || jwk["crv"] != "P-384" || len(jwk["x"].(string)) != b64.EncodedLen(48) {
		t.Fatalf("EC JWK: %v %v", jwk, err)
	}
}

func TestTTLs(t *testing.T) {
	saved := configuration.ConfigData
	defer func() { configuration.ConfigData = saved }()
	configuration.ConfigData = &configuration.ConfigurationStruct{}
	for _, c := range []struct{ def, max, wantDef, wantMax int }{
		{0, 0, 900, 3600},
		{60, 0, 60, 3600},
		{0, 300, 300, 300},
		{120, 600, 120, 600},
	} {
		configuration.ConfigData.EAT.DefaultTTL, configuration.ConfigData.EAT.MaxTTL = c.def, c.max
		if d, m := ttls(); d != c.wantDef || m != c.wantMax {
			t.Errorf("defaultttl %d maxttl %d: got %d %d, want %d %d", c.def, c.max, d, m, c.wantDef, c.wantMax)
		}
	}
}

func TestResultName(t *testing.T) {
	if resultName(structures.Success) != "Success" || resultName(structures.MissingExpectedValue) != "MissingExpectedValue" || resultName(42) != "Unknown" {
		t.Fatal("result names")
	}
}

// The token ends no later than maxsessionage after the evidence; too old is refused.
func TestLifetime(t *testing.T) {
	now := time.Unix(1765276332, 0)
	ttl := 15 * time.Minute
	hour := time.Hour
	for _, c := range []struct {
		name     string
		evidence time.Time
		maxAge   time.Duration
		want     time.Duration
		old      bool
	}{
		{"fresh", now.Add(-time.Minute), hour, ttl, false},
		{"capped", now.Add(-50 * time.Minute), hour, 10 * time.Minute, false},
		{"too old", now.Add(-time.Hour), hour, 0, true},
		{"a year old", now.Add(-365 * 24 * time.Hour), hour, 0, true},
		{"no limit", now.Add(-365 * 24 * time.Hour), 0, ttl, false},
	} {
		got, err := lifetime(now, c.evidence, ttl, c.maxAge)
		if c.old != (err == errSessionOld) || got != c.want {
			t.Errorf("%v: got %v %v, want %v old %v", c.name, got, err, c.want, c.old)
		}
	}
}

// The evidence time is the oldest closed session included.
func TestEvidenceTime(t *testing.T) {
	g := testGathered(t)
	if got := g.evidenceTime(); got != time.Unix(0, 2) {
		t.Fatalf("evidence time %v", got)
	}
	g.sessions = g.sessions[:1]
	if got := g.evidenceTime(); got != time.Unix(0, int64(g.root.Timing.Closed)) {
		t.Fatalf("evidence time, root only: %v", got)
	}
}

func TestEvidenceCheck(t *testing.T) {
	now := time.Unix(1765276332, 0)
	at := func(d time.Duration) string { return now.Add(-d).UTC().Format(time.RFC3339Nano) }
	for _, c := range []struct {
		name   string
		s      tokenSession
		maxAge time.Duration
		fail   bool
	}{
		{"fresh", tokenSession{Evidence: at(time.Minute)}, time.Hour, false},
		{"old", tokenSession{Evidence: at(2 * time.Hour)}, time.Hour, true},
		{"no limit", tokenSession{Evidence: at(9000 * time.Hour)}, 0, false},
		{"older token, closed only", tokenSession{Closed: at(2 * time.Hour)}, time.Hour, true},
		{"no time", tokenSession{}, time.Hour, true},
	} {
		_, err, _, _ := evidenceCheck(c.s, now, c.maxAge)
		if c.fail != (err != nil) {
			t.Errorf("%v: %v", c.name, err)
		}
	}
}

func TestSummarise(t *testing.T) {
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
		entry(25*time.Hour, "EAT", "token/ISSUED", "s9", `token j0 issued to "old" from ::1: …`),
	}
	d := summarise(entries, now)

	want := []windowCounts{
		{Name: "5 minutes", Issued: 1, Refused: 1, RefusedOpen: 1, AuthFailed: 1},
		{Name: "1 hour", Issued: 2, Refused: 2, RefusedOpen: 1, RefusedOld: 1, AuthFailed: 1},
		{Name: "1 day", Issued: 2, Refused: 2, RefusedOpen: 1, RefusedOld: 1, Verified: 2, VerifiedInvalid: 1, Failed: 1, AuthFailed: 1},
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
	if !d.LastIssued.Equal(time.Unix(0, int64(at(time.Minute)))) {
		t.Errorf("last issued: %v", d.LastIssued)
	}
	if len(d.Recent) != 8 || d.Recent[0].Time.Before(d.Recent[len(d.Recent)-1].Time) {
		t.Errorf("recent: %d events", len(d.Recent))
	}
}
