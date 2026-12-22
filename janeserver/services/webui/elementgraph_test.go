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

// Only elements at either end of a relationship are in the graph, edges point
// from the element holding the relationship to its target, and a deleted
// target appears once, as missing.
func TestBuildElementGraph(t *testing.T) {
	g := buildElementGraph([]structures.Element{
		relatedElement("h", "host"),
		relatedElement("x", "unrelated"),
		relatedElement("v", "vm", "hosted-on", "h", "runs-on", "gone"),
		relatedElement("w", "vm2", "hosted-on", "gone"),
	})

	names := []string{}
	for _, n := range g.Nodes {
		names = append(names, n.Name)
	}
	if want := []string{"host", "vm", "vm2", "(missing)"}; !reflect.DeepEqual(names, want) {
		t.Errorf("nodes = %q, want %q", names, want)
	}
	if n := g.Nodes[len(g.Nodes)-1]; !n.Missing || n.ID != "gone" {
		t.Errorf("last node = %+v, want the missing element", n)
	}
	if want := []graphEdge{{1, 0, "hosted-on"}, {1, 3, "runs-on"}, {2, 3, "hosted-on"}}; !reflect.DeepEqual(g.Edges, want) {
		t.Errorf("edges = %+v, want %+v", g.Edges, want)
	}
	if g.Shown != 3 || g.Total != 4 || g.Unrelated() != 1 {
		t.Errorf("shown %d of %d, %d unrelated; want 3 of 4, 1 unrelated", g.Shown, g.Total, g.Unrelated())
	}
}

// The page renders with and without relationships, and names cannot break out
// of the script.
func TestElementGraphPage(t *testing.T) {
	page := parseTemplates(templateFunctions())["elementgraph.html"]
	render := func(es ...structures.Element) string {
		var b bytes.Buffer
		if err := page.ExecuteTemplate(&b, "base.html", buildElementGraph(es)); err != nil {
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
	if !strings.Contains(out, "No element has a relationship") || strings.Contains(out, "graphGroups") {
		t.Error("without relationships the page should only say so")
	}
}
