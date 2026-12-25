// SPDX-FileCopyrightText: (C) 2026 Ian Oliver
// SPDX-License-Identifier: BSD-3-Clause-Clear

package webui

import (
	"bytes"
	"reflect"
	"strings"
	"testing"

	"a10/structures"
)

func relatedElement(id, name string, rels ...string) structures.Element {
	e := structures.Element{ItemID: id, Name: name}
	for i := 0; i < len(rels); i += 2 {
		e.Relationships = append(e.Relationships, structures.ElementRelationship{RelationshipType: rels[i], ItemID: rels[i+1]})
	}
	return e
}

func noResults(string) []structures.Result { return nil }

// A node has the results of the element's latest session only, by rule name.
func TestElementGraphLatestSession(t *testing.T) {
	result := func(id, session, rule, message string, v structures.ResultValue) structures.Result {
		return structures.Result{ItemID: id, Session: structures.Session{ItemID: session}, RuleName: rule, Message: message, Result: v, VerifiedAt: 1}
	}
	g := buildElementGraph([]structures.Element{relatedElement("h", "host"), relatedElement("v", "vm", "hosted-on", "h")}, func(id string) []structures.Result {
		if id != "v" {
			return nil
		}
		return []structures.Result{
			result("r3", "new", "b", "", structures.Success),
			result("r2", "new", "a", "wrong", structures.Fail),
			result("r1", "old", "a", "", structures.Success),
		}
	})
	if g.Nodes[0].Session != nil {
		t.Errorf("an element without results has the session %+v", g.Nodes[0].Session)
	}
	s := g.Nodes[1].Session
	if s == nil {
		t.Fatal("the latest session is missing")
	}
	want := []graphResult{{"r2", outcomeFail, "a: wrong"}, {"r3", outcomePass, "b"}}
	if s.ID != "new" || s.Label != "01-01 00:00" || !reflect.DeepEqual(s.Results, want) {
		t.Errorf("latest session = %+v, want new with %+v", *s, want)
	}
}

// Every element is a node, edges point from the element holding the
// relationship to its target, a deleted target appears once, as missing, and
// types in use are suggested besides the conventional ones.
func TestBuildElementGraph(t *testing.T) {
	g := buildElementGraph([]structures.Element{
		relatedElement("h", "host"),
		relatedElement("x", "unrelated"),
		relatedElement("v", "vm", "hosted-on", "h", "copy-of", "gone"),
		relatedElement("w", "vm2", "hosted-on", "gone"),
	}, noResults)

	names := []string{}
	for _, n := range g.Nodes {
		names = append(names, n.Name)
	}
	if want := []string{"host", "unrelated", "vm", "vm2", "(missing)"}; !reflect.DeepEqual(names, want) {
		t.Errorf("nodes = %q, want %q", names, want)
	}
	if n := g.Nodes[len(g.Nodes)-1]; !n.Missing || n.ID != "gone" {
		t.Errorf("last node = %+v, want the missing element", n)
	}
	if want := []graphEdge{{2, 0, "hosted-on"}, {2, 4, "copy-of"}, {3, 4, "hosted-on"}}; !reflect.DeepEqual(g.Edges, want) {
		t.Errorf("edges = %+v, want %+v", g.Edges, want)
	}
	if want := []string{"copy-of", "hosted-on", "runs-on"}; !reflect.DeepEqual(g.Types, want) {
		t.Errorf("types = %q, want %q", g.Types, want)
	}
	if g.Related != 3 || g.Total != 4 || g.Unrelated() != 1 {
		t.Errorf("related %d of %d, %d unrelated; want 3 of 4, 1 unrelated", g.Related, g.Total, g.Unrelated())
	}
}

// The page renders with and without relationships and elements, and names
// cannot break out of the script.
func TestElementGraphPage(t *testing.T) {
	page := parseTemplates(templateFunctions())["elementgraph.html"]
	render := func(es ...structures.Element) string {
		var b bytes.Buffer
		if err := page.ExecuteTemplate(&b, "base.html", buildElementGraph(es, noResults)); err != nil {
			t.Fatal(err)
		}
		return b.String()
	}

	out := render(relatedElement("h", "</script><b>x"), relatedElement("v", "vm", "hosted-on", "h"))
	if strings.Contains(out, "</script><b>x") {
		t.Error("element name is not escaped in the script")
	}
	if !strings.Contains(out, `"type":"hosted-on"`) {
		t.Error("the relationship is not in the page")
	}

	out = render(relatedElement("h", "host"))
	if !strings.Contains(out, "without relationships (1)") || !strings.Contains(out, "checked>") {
		t.Error("without relationships the page should show the unrelated elements")
	}
	if out = render(); !strings.Contains(out, "No elements defined yet") || strings.Contains(out, "graphGroups") {
		t.Error("without elements the page should only say so")
	}
}
