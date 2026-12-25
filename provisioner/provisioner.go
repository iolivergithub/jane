// SPDX-FileCopyrightText: (C) 2026 Ian Oliver
// SPDX-License-Identifier: BSD-3-Clause-Clear

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/go-tpm/tpm2"
	"github.com/iolivergithub/jane/lib/tpmopen"

	"jp/tpm"

	"github.com/iolivergithub/jane/lib/janeapi"
)

// Element is the element record sent to janeserver (a subset of its
// structures.Element). Optional sections are only sent when collected.
type Element struct {
	ItemID      string              `json:"itemid,omitempty"`
	Name        string              `json:"name"`
	Description string              `json:"description"`
	Tags        []string            `json:"tags"`
	ElementType string              `json:"elementtype,omitempty"` // #118
	Endpoints   map[string]Endpoint `json:"endpoints"`
	Host        *HostInfo           `json:"host,omitempty"`
	UEFI        *UEFIInfo           `json:"uefi,omitempty"`
	TPM2        *TPM2               `json:"tpm2,omitempty"`
	IMA         *IMAInfo            `json:"ima,omitempty"`
}

// HostInfo, UEFIInfo and IMAInfo are the element's sections as Jane stores
// them (lib/janeapi, shared with janeserver).
type (
	HostInfo = janeapi.HostMachine
	UEFIInfo = janeapi.UEFI
	IMAInfo  = janeapi.IMA
)

const (
	uefiEventLog = "/sys/kernel/security/tpm0/binary_bios_measurements"
	imaASCIILog  = "/sys/kernel/security/ima/ascii_runtime_measurements"
)

// Provisioner runs a provisioning file's worklist against a Jane server.
type Provisioner struct {
	P      *ProvisioningFile
	Client *Client
	Op     string // "create", "update" or "attest"

	// ReprovisionTPM allows the worklist's destructive TPM steps, tpmclear
	// (evict the keys at the EK/AK handles) and tpmprovision (create new
	// ones). Without it create and update skip them, so jp can run
	// unattended without ever changing the TPM; attest never runs them.
	ReprovisionTPM bool

	// Recreate lets create register a new element for a machine that is
	// already registered. Without it create refuses.
	Recreate bool

	IDFile string // where the element's itemid is stored
	KeyDir string // where tpmprovision writes ek.pub, ak.pub and ak.name

	Out      io.Writer
	Now      func() time.Time
	HostInfo func() (HostInfo, error)

	// OpenTPM opens the TPM named by the provisioning file's tpm2.device.
	OpenTPM func(device string) (TPMDevice, string, error)
	tpmDev  TPMDevice
}

func NewProvisioner(p *ProvisioningFile, op string) *Provisioner {
	return &Provisioner{
		P:        p,
		Client:   NewClient(p.AttestationServer),
		Op:       op,
		IDFile:   defaultIDFile(),
		KeyDir:   os.TempDir(),
		Out:      os.Stdout,
		Now:      time.Now,
		HostInfo: collectHostInfo,
		OpenTPM:  openTPMDevice,
	}
}

// timeNow formats the current UTC time the way Python's
// str(datetime.now(timezone.utc)) does, e.g. 2026-09-29 19:53:12.123456+00:00.
func (pv *Provisioner) timeNow() string {
	return pv.Now().UTC().Format("2006-01-02 15:04:05.000000-07:00")
}

//
// Worklist
//

func (pv *Provisioner) initialElement() *Element {
	return &Element{
		Name:        pv.P.Element.Name,
		Description: pv.P.Element.Description,
		Tags:        pv.P.Element.Tags,
		ElementType: pv.P.Element.ElementType,
		Endpoints:   pv.P.Endpoints,
	}
}

// ProcessWorklist runs each worklist step in order and returns the element
// as built.
func (pv *Provisioner) ProcessWorklist() (*Element, error) {
	defer pv.closeTPM()
	e := pv.initialElement()
	eid := ""

	for _, w := range pv.P.ProvisionWorklist {
		switch w {
		case "tpmclear", "tpmprovision":
			if !pv.tpmStepAllowed(w) {
				continue
			}
			step := pv.tpmClear
			if w == "tpmprovision" {
				step = pv.tpmProvision
			}
			if err := step(); err != nil {
				return e, fmt.Errorf("%s: %w", w, err)
			}
		case "makebetterdescription":
			e.Description = pv.betterDescription()
		case "collecthostinfo":
			h, err := pv.HostInfo()
			if err != nil {
				return e, fmt.Errorf("collecthostinfo: %w", err)
			}
			e.Host = &h
		case "collectuefi":
			e.UEFI = &UEFIInfo{Eventlog: uefiEventLog}
		case "collecttpm2":
			e.TPM2 = pv.collectTPM2()
		case "collectima":
			e.IMA = &IMAInfo{ASCIILog: imaASCIILog}
		case "processelement":
			id, err := pv.processElement(e)
			if err != nil {
				return e, fmt.Errorf("processelement: %w", err)
			}
			eid = id
			if err := pv.writeID(eid); err != nil {
				return e, err
			}
		case "processevs":
			// Rules are only run by jp attest (#72).
			if eid == "" {
				return e, fmt.Errorf("%s needs an element ID: put processelement before it in the worklist", w)
			}
			if err := pv.processEVs(eid); err != nil {
				return e, fmt.Errorf("%s: %w", w, err)
			}
		default:
			fmt.Fprintln(pv.Out, "Unknown provision work command", w)
		}
	}
	return e, nil
}

func (pv *Provisioner) betterDescription() string {
	return pv.P.Element.Description +
		"Element name: (" + pv.P.Element.Name + ") " +
		"Entry added at " + pv.timeNow() + " UTC"
}

func (pv *Provisioner) processElement(e *Element) (string, error) {
	switch pv.Op {
	case "create":
		fmt.Fprintln(pv.Out, "creating...")
		return pv.Client.CreateElement(e)
	case "update":
		id, err := pv.readID()
		if err != nil {
			return "", err
		}
		fmt.Fprintln(pv.Out, "updating element...", id)
		e.ItemID = id
		return pv.Client.UpdateElement(e)
	default:
		return "", fmt.Errorf("unknown operation %q", pv.Op)
	}
}

//
// Expected values
//

// processEVs attests every intent in the evs list, in one session, and
// records an expected value for each entry with a type. It runs no rules:
// that is jp attest's job.
func (pv *Provisioner) processEVs(eid string) (err error) {
	sid, err := pv.Client.OpenSession("Provisioning Session")
	if err != nil {
		return err
	}
	defer func() {
		if cerr := pv.Client.CloseSession(sid); err == nil {
			err = cerr
		}
	}()

	for _, ev := range pv.P.EVS {
		pid, epn := ev.IntentID, ev.Spec.Protocol
		fmt.Fprintln(pv.Out, eid, pid, epn, sid)

		cid, err := pv.Client.Attest(eid, pid, epn, sid)
		if err != nil {
			return err
		}
		claim, err := pv.Client.GetClaim(cid)
		if err != nil {
			return err
		}

		if ev.Spec.Type != "" {
			if err := pv.processExpectedValueType(ev, eid, claim); err != nil {
				return fmt.Errorf("intent %s: %w", pid, err)
			}
		}

	}
	return nil
}

// Claim values are kept as raw JSON so they reach the expected value
// unchanged (a uint64 firmwareVersion would lose precision as float64).
type machineIDBody struct {
	MachineID json.RawMessage `json:"machineid"`
}

type tpm2QuoteBody struct {
	Quote struct {
		Attested struct {
			PCRDigest json.RawMessage `json:"pcrdigest"`
		} `json:"attested"`
		FirmwareVersion json.RawMessage `json:"firmwareVersion"`
	} `json:"quote"`
}

func missing(v json.RawMessage) bool {
	return len(v) == 0 || string(v) == "null"
}

// processExpectedValueType turns a claim into an expected value for the
// intent, according to the evs entry's type.
func (pv *Provisioner) processExpectedValueType(ev EVEntry, eid string, c *Claim) error {
	pid, epn, typ := ev.IntentID, ev.Spec.Protocol, ev.Spec.Type
	name := pv.P.Element.Name + "---" + pid
	desc := pv.P.Element.Name + "---" + typ + " at " + pv.timeNow() + " UTC"

	// An error claim (the trust agent did not answer) stops the types that
	// need a value, saying why, rather than as a claim without that value.
	// uefieventlog and tpm2ekcert record nothing instead, as for a machine
	// without an event log or EK certificate.
	if err := c.Err(); err != nil && typ != "uefieventlog" && typ != "tpm2ekcert" {
		return err
	}

	var evs map[string]any
	switch typ {
	case "sysmachineid":
		var b machineIDBody
		if err := json.Unmarshal(c.Body, &b); err != nil {
			return err
		}
		if missing(b.MachineID) {
			return errors.New("claim body has no machineid")
		}
		if string(b.MachineID) == `""` {
			// not an error (#144): tarzan found none, so there is nothing to record
			fmt.Fprintln(pv.Out, "Warning: no expected value for", pid+": the trust agent found no machine ID")
			return nil
		}
		evs = map[string]any{"machineid": b.MachineID}

	case "tpm2quote":
		var b tpm2QuoteBody
		if err := json.Unmarshal(c.Body, &b); err != nil {
			return err
		}
		if missing(b.Quote.Attested.PCRDigest) || missing(b.Quote.FirmwareVersion) {
			return errors.New("claim body has no quote pcrdigest/firmwareVersion")
		}
		fmt.Fprintln(pv.Out, "*********************")
		fmt.Fprintln(pv.Out, string(b.Quote.Attested.PCRDigest))
		fmt.Fprintln(pv.Out, string(b.Quote.FirmwareVersion))
		fmt.Fprintln(pv.Out, "*********************")
		// The original appends the intent ID a second time for quotes; kept
		// so names match EVs already created by the Python provisioner.
		name = name + "-" + pid
		evs = map[string]any{
			"attestedValue":   b.Quote.Attested.PCRDigest,
			"firmwareVersion": b.Quote.FirmwareVersion,
		}

	case "uefiefivars":
		v, err := uefiEVs(c.Body, pv.Out)
		if err != nil {
			return err
		}
		evs = v

	case "uefieventlog":
		// for janeserver's uefi_log rules (#134): the measured UEFI state.
		// A log that can't be read is not an error: nothing is recorded.
		v, err := uefiEventLogEVs(c.Body)
		if err != nil {
			fmt.Fprintln(pv.Out, "No expected value for", pid+":", err)
			return nil
		}
		fmt.Fprintln(pv.Out, "Measured UEFI state: Secure Boot", v["secureboot"])
		evs = v

	case "tpm2ekcert":
		// for tpm2_ekCertIssuer (#63): where the issuer certificates are.
		// No certificate or no URL is not an error: some TPMs have none.
		url, why := ev.Spec.IssuerURL, ""
		if url == "" {
			url, why = ekCertIssuerURL(c.Body)
		}
		if url == "" {
			fmt.Fprintln(pv.Out, "No expected value for", pid+":", why)
			return nil
		}
		fmt.Fprintln(pv.Out, "EK certificate issuer URL", url)
		evs = map[string]any{"issuerurl": url}

	default:
		fmt.Fprintln(pv.Out, "Unknown expected value type", typ, "for", pid)
		return nil
	}

	return pv.createOrUpdateEV(&ExpectedValue{
		Name: name, Description: desc, EVS: evs,
		ElementID: eid, IntentID: pid, EndpointName: epn,
	})
}

func (pv *Provisioner) createOrUpdateEV(ev *ExpectedValue) error {
	id, found, err := pv.Client.FindExpectedValue(ev.ElementID, ev.IntentID, ev.EndpointName)
	if err != nil {
		return err
	}
	if found {
		fmt.Fprintln(pv.Out, " ... updating evs...", id)
		ev.ItemID = id
		return pv.Client.UpdateExpectedValue(ev)
	}
	fmt.Fprintln(pv.Out, " ... creating evs")
	return pv.Client.CreateExpectedValue(ev)
}

//
// TPM (native, via go-tpm)
//

// TPMDevice is the set of TPM operations the worklist uses; *tpm.TPM
// provides them over a real transport.
type TPMDevice interface {
	Evict(h tpm2.TPMHandle) (bool, error)
	CreateEK(h tpm2.TPMHandle) (*tpm.Key, error)
	CreateAK(ek, ak tpm2.TPMHandle) (*tpm.Key, error)
	ReadKey(h tpm2.TPMHandle) (*tpm.Key, error)
	PersistentHandles() ([]tpm2.TPMHandle, error)
	Close() error
}

type tpmConn struct {
	*tpm.TPM
	io.Closer
}

func openTPMDevice(device string) (TPMDevice, string, error) {
	t, desc, err := tpmopen.Open(device)
	if err != nil {
		return nil, "", err
	}
	return tpmConn{&tpm.TPM{T: t}, t}, desc, nil
}

// device opens the TPM on first use and keeps it open for the run.
func (pv *Provisioner) device() (TPMDevice, error) {
	if pv.tpmDev != nil {
		return pv.tpmDev, nil
	}
	if pv.Op == "attest" {
		return nil, errors.New("attest does not use the TPM")
	}
	d, desc, err := pv.OpenTPM(pv.P.TPM2.Device)
	if err != nil {
		return nil, fmt.Errorf("opening TPM %q: %w", pv.P.TPM2.Device, err)
	}
	fmt.Fprintln(pv.Out, "Using", desc)
	pv.tpmDev = d
	return d, nil
}

func (pv *Provisioner) closeTPM() {
	if pv.tpmDev != nil {
		pv.tpmDev.Close()
		pv.tpmDev = nil
	}
}

func (pv *Provisioner) handles() (ek, ak tpm2.TPMHandle, err error) {
	if ek, err = tpm.ParseHandle(pv.P.TPM2.EK.Handle); err != nil {
		return 0, 0, fmt.Errorf("tpm2.ek.handle: %w", err)
	}
	if ak, err = tpm.ParseHandle(pv.P.TPM2.AK.Handle); err != nil {
		return 0, 0, fmt.Errorf("tpm2.ak.handle: %w", err)
	}
	return ek, ak, nil
}

// tpmClear evicts the persistent EK and AK. A handle with nothing at it is
// reported, not an error.
func (pv *Provisioner) tpmClear() error {
	ek, ak, err := pv.handles()
	if err != nil {
		return err
	}
	d, err := pv.device()
	if err != nil {
		return err
	}
	fmt.Fprintln(pv.Out, "ek,ak", tpm.Hex(ek), tpm.Hex(ak))
	for _, h := range []tpm2.TPMHandle{ek, ak} {
		existed, err := d.Evict(h)
		if err != nil {
			return err
		}
		if existed {
			fmt.Fprintln(pv.Out, "  evicted", tpm.Hex(h))
		} else {
			fmt.Fprintln(pv.Out, "  nothing at", tpm.Hex(h))
		}
	}
	return nil
}

// tpmProvision creates and persists the EK and AK, writes their public parts
// to KeyDir as tpm2_createek/tpm2_createak did (ek.pub as TPM2B_PUBLIC,
// ak.pub as PEM, ak.name as the raw name), and lists persistent handles.
func (pv *Provisioner) tpmProvision() error {
	ekH, akH, err := pv.handles()
	if err != nil {
		return err
	}
	d, err := pv.device()
	if err != nil {
		return err
	}
	fmt.Fprintln(pv.Out, "ek,ak", tpm.Hex(ekH), tpm.Hex(akH))

	ek, err := d.CreateEK(ekH)
	if err != nil {
		return err
	}
	fmt.Fprintln(pv.Out, "  created EK at", tpm.Hex(ekH), "name", ek.NameHex())
	if err := pv.writeKeyFile("ek.pub", tpm2.Marshal(&ek.Public)); err != nil {
		return err
	}

	ak, err := d.CreateAK(ekH, akH)
	if err != nil {
		return err
	}
	fmt.Fprintln(pv.Out, "  created AK at", tpm.Hex(akH), "name", ak.NameHex())
	akPEM, err := ak.PublicPEM()
	if err != nil {
		return err
	}
	if err := pv.writeKeyFile("ak.pub", akPEM); err != nil {
		return err
	}
	if err := pv.writeKeyFile("ak.name", ak.Name.Buffer); err != nil {
		return err
	}

	hs, err := d.PersistentHandles()
	if err != nil {
		return err
	}
	fmt.Fprintln(pv.Out, "  persistent handles:")
	for _, h := range hs {
		fmt.Fprintln(pv.Out, "  -", tpm.Hex(h))
	}
	return nil
}

func (pv *Provisioner) writeKeyFile(name string, data []byte) error {
	p := filepath.Join(pv.KeyDir, name)
	if err := os.WriteFile(p, data, 0o644); err != nil {
		return err
	}
	fmt.Fprintln(pv.Out, "  wrote", p)
	return nil
}

// collectTPM2 copies the provisioning file's tpm2 section and fills in the
// EK and AK public areas and names from the TPM where the file leaves them
// empty. The TPM is optional here: if it or a key is unavailable, the
// section is sent as written, with a note.
func (pv *Provisioner) collectTPM2() *TPM2 {
	t := pv.P.TPM2
	d, err := pv.device()
	if err != nil {
		fmt.Fprintln(pv.Out, "  note: tpm2 keys not read:", err)
		return &t
	}
	for _, k := range []*TPMKey{&t.EK, &t.AK} {
		if k.Public != "" && k.Name != "" {
			continue
		}
		h, err := tpm.ParseHandle(k.Handle)
		if err != nil {
			fmt.Fprintln(pv.Out, "  note:", err)
			continue
		}
		key, err := d.ReadKey(h)
		if err != nil {
			fmt.Fprintln(pv.Out, "  note:", err)
			continue
		}
		if key == nil {
			fmt.Fprintln(pv.Out, "  note: no key at", tpm.Hex(h))
			continue
		}
		if k.Public == "" {
			k.Public = key.PublicBase64()
		}
		if k.Name == "" {
			k.Name = key.NameHex()
		}
	}
	return &t
}

//
// Element ID file
//

// writeID stores the element's itemid, read-only (0444). It writes nothing
// if the file already holds this ID, so update leaves it alone; otherwise
// (create, or create --recreate) it replaces it.
func (pv *Provisioner) writeID(id string) error {
	return writeIDFile(pv.IDFile, id)
}

func writeIDFile(path, id string) error {
	if b, err := os.ReadFile(path); err == nil {
		if cur, err := parseID(path, b); err == nil && cur == id {
			return nil
		}
		// read-only: make it writable first (on Windows the read-only
		// attribute blocks writes even for Administrator)
		if err := os.Chmod(path, 0o644); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(path, []byte(id), 0o644); err != nil {
		return err
	}
	return os.Chmod(path, 0o444)
}

// existingIDFile is the element ID file if it exists, or "".
func (pv *Provisioner) existingIDFile() string {
	if fi, err := os.Stat(pv.IDFile); err == nil && fi.Mode().IsRegular() {
		return pv.IDFile
	}
	return ""
}

// idFileUnreadable returns an error when an element ID file exists but this
// process may not read it (e.g. /etc/opt/jane not accessible to this user), so
// that it is not reported as missing.
func (pv *Provisioner) idFileUnreadable() error {
	f := pv.IDFile
	_, err := os.Stat(f)
	if err == nil {
		var fh *os.File
		if fh, err = os.Open(f); err == nil {
			fh.Close()
		}
	}
	if errors.Is(err, fs.ErrPermission) {
		return fmt.Errorf("cannot read the element ID file %s: permission denied (run jp with sudo, or check the permissions of %s)", f, filepath.Dir(f))
	}
	return nil
}

func (pv *Provisioner) readID() (string, error) {
	f := pv.existingIDFile()
	if f == "" {
		f = pv.IDFile
	}
	b, err := os.ReadFile(f)
	if err != nil {
		return "", err
	}
	return parseID(f, b)
}

func parseID(path string, b []byte) (string, error) {
	id, _, _ := strings.Cut(string(b), "\n")
	id = strings.TrimRight(id, "\r")
	if id == "" {
		return "", fmt.Errorf("%s is empty", path)
	}
	return id, nil
}

func (pv *Provisioner) idFileExists() bool {
	return pv.existingIDFile() != ""
}

//
// Destructive TPM steps
//

// tpmStepAllowed reports whether a destructive TPM worklist step (tpmclear,
// tpmprovision) may run: only for create or update with --reprovisiontpm,
// never for attest. A skipped step is reported, so the output says what was
// left alone.
func (pv *Provisioner) tpmStepAllowed(step string) bool {
	if pv.Op == "attest" {
		fmt.Fprintf(pv.Out, "%s: skipped, attest never changes the TPM\n", step)
		return false
	}
	if !pv.ReprovisionTPM {
		fmt.Fprintf(pv.Out, "%s: skipped, the TPM is left unchanged (give --reprovisiontpm to run it)\n", step)
		return false
	}
	return true
}
