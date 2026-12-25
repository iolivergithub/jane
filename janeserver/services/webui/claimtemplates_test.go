// SPDX-FileCopyrightText: (C) 2026 Ian Oliver
// SPDX-License-Identifier: BSD-3-Clause-Clear

package webui

import (
	"bytes"
	"encoding/json"
	"html/template"
	"strings"
	"testing"
)

// Every page template parses with its partials (template.Must panics otherwise).
func TestAllTemplatesParse(t *testing.T) {
	if len(parseTemplates(templateFunctions())) == 0 {
		t.Fatal("no templates")
	}
}

func renderPartial(t *testing.T, name, body string) string {
	t.Helper()
	var b map[string]interface{}
	if err := json.Unmarshal([]byte(body), &b); err != nil {
		t.Fatal(err)
	}
	tm := template.Must(template.New("x").Funcs(templateFunctions()).ParseFS(WPFS, T+name, T+"genericList.html"))
	var out bytes.Buffer
	if err := tm.ExecuteTemplate(&out, name, b); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

func TestQuoteSafeBadge(t *testing.T) {
	for safe, want := range map[string]string{"true": "Safe (true)", "false": "Unsafe (false)"} {
		html := renderPartial(t, "claim_quote.html", `{"quote":{"clockinfo":{"safe":"`+safe+`"},"attested":{}},"signature":{}}`)
		if !strings.Contains(html, want) {
			t.Errorf("safe=%s: page lacks %q", safe, want)
		}
	}
}

func TestGetTimeTemplate(t *testing.T) {
	html := renderPartial(t, "claim_gettime.html", `{"time":{"magic":"ff544347","type":"8019","clock":"x",
		"clockinfo":{"clock":"123","resetcount":"7","restartcount":"0","safe":"false"},"time":"456","firmwareVersion":"1a"},
		"attest":"QUJD","rawsignature":"REVG","signature":{"sigAlg":20}}`)
	for _, want := range []string{"456 ms", "Unsafe (false)", "8019", "QUJD", "REVG"} {
		if !strings.Contains(html, want) {
			t.Errorf("page lacks %q", want)
		}
	}
}

func TestCapabilitiesTemplate(t *testing.T) {
	html := renderPartial(t, "claim_tpm2capabilities.html", `{"summary":{"manufacturer":"IFX","vendorstring":"SLB9670","firmwareversion":"0007003d00000000",
		"family":"2.0","level":"0","revision":"1.38","fips140_2":true},"properties":{"TPM_PT_MANUFACTURER":"IFX"},
		"pcrbanks":{"sha256":24},"algorithms":["TPM_ALG_SHA256"],"ecccurves":[],"persistenthandles":["0x81010001"]}`)
	for _, want := range []string{"IFX", "SLB9670", "revision 1.38", "24 PCRs allocated", "TPM_ALG_SHA256", "0x81010001", "TPM_PT_MANUFACTURER"} {
		if !strings.Contains(html, want) {
			t.Errorf("page lacks %q", want)
		}
	}
	if strings.Contains(html, "Commands (") {
		t.Errorf("Commands section shown for a claim without commands (tarzan before 1.5.5)")
	}

	html = renderPartial(t, "claim_tpm2capabilities.html", `{"summary":{},"properties":{},"pcrbanks":{},
		"commands":["TPM_CC_Quote (0x158)","vendor command (0x20000002)"]}`)
	for _, want := range []string{"Commands (2 implemented)", "TPM_CC_Quote (0x158)", "vendor command (0x20000002)"} {
		if !strings.Contains(html, want) {
			t.Errorf("page lacks %q", want)
		}
	}
}

// #124: sections the TPM refused are shown with the reason; the rest of the
// claim as usual.
func TestCapabilitiesTemplateUnavailable(t *testing.T) {
	html := renderPartial(t, "claim_tpm2capabilities.html", `{"summary":{"manufacturer":"IFX","vendorstring":"SLB9665","firmwareversion":"0005000000044102",
		"family":"2.0","level":"0","revision":"0.99","fips140_2":false},"properties":{},"pcrbanks":{"sha256":24},
		"algorithms":["TPM_ALG_RSA"],"ecccurves":[],"persistenthandles":[],
		"unavailable":{"ecccurves":"ECC not supported by this TPM (TPM_ALG_ECC is not in its algorithm list)",
		"commands":"TPM2_GetCapability(TPM_CAP_COMMANDS, 0x11f) failed: TPM_RC_VALUE"}}`)
	for _, want := range []string{"SLB9665", "revision 0.99", "TPM_ALG_RSA", "ECC not supported by this TPM",
		"Commands: not available on this TPM", "TPM_RC_VALUE"} {
		if !strings.Contains(html, want) {
			t.Errorf("page lacks %q", want)
		}
	}

	// older claims have no "unavailable": the page is as before
	html = renderPartial(t, "claim_tpm2capabilities.html", `{"summary":{},"properties":{},"pcrbanks":{},"algorithms":["TPM_ALG_ECC"],"ecccurves":["TPM_ECC_NIST_P256"]}`)
	if !strings.Contains(html, "TPM_ECC_NIST_P256") || strings.Contains(html, "not available") {
		t.Errorf("older claim rendered differently:\n%s", html)
	}
}

// #63
func TestGetCertTemplate(t *testing.T) {
	html := renderPartial(t, "claim_tpm2getcert.html", `{"handle":"0x01C00002","size":1177,"certificate":"MIIEmTCC",
		"summary":{"subject":"","issuer":"CN=Infineon OPTIGA(TM) RSA Manufacturing CA 003","serial":"5a3c","notbefore":"2019-01-01T00:00:00Z",
		"notafter":"2034-01-01T00:00:00Z","keytype":"RSA","keybits":2048,"tpmmanufacturer":"id:49465800","tpmmodel":"SLB9670",
		"tpmversion":"id:0007003D","issuingcertificateurl":["http://pki.infineon.com/OptigaRsaMfrCA003/OptigaRsaMfrCA003.crt"],"sha256":"ab12"}}`)
	for _, want := range []string{"Infineon OPTIGA", "2048 bits", "SLB9670", "OptigaRsaMfrCA003.crt", "1177 bytes from NV index 0x01C00002", "MIIEmTCC", "(empty"} {
		if !strings.Contains(html, want) {
			t.Errorf("page lacks %q", want)
		}
	}
	html = renderPartial(t, "claim_tpm2getcert.html", `{"handle":"0x01C00002","size":5,"certificate":"MAMCAQE=","summary":{"sha256":"cd34","parseerror":"x509: malformed"}}`)
	if !strings.Contains(html, "could not be parsed") || !strings.Contains(html, "x509: malformed") {
		t.Errorf("parse error not shown:\n%s", html)
	}
}
