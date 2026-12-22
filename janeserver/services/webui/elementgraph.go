package webui

import (
	"net/http"
	"strings"

	"github.com/labstack/echo/v4"

	"a10/operations"
	"a10/structures"
)

// The graph view of the elements page: the elements that have relationships
// (#118) and those relationships as directed edges. Display only. The layout
// is done in the browser, in elementgraph.html.

// graphNode is one element; Missing if it is the target of a relationship but
// no longer exists.
type graphNode struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Type    string `json:"type"`
	Search  string `json:"search"`
	Missing bool   `json:"missing"`
}

// graphEdge is one relationship. From and To are indexes into Nodes, From
// being the element the relationship is stored on.
type graphEdge struct {
	From int    `json:"from"`
	To   int    `json:"to"`
	Type string `json:"type"`
}

type elementGraph struct {
	Nodes []graphNode
	Edges []graphEdge
	Shown int // elements in the graph, without the missing ones
	Total int // all elements
}

// Unrelated is the number of elements left out as they have no relationships.
func (g elementGraph) Unrelated() int { return g.Total - g.Shown }

// buildElementGraph keeps the elements at either end of a relationship, in the
// order given, followed by the missing ones.
func buildElementGraph(es []structures.Element) elementGraph {
	g := elementGraph{Total: len(es)}

	related := map[string]bool{}
	for _, e := range es {
		for _, r := range e.Relationships {
			related[e.ItemID] = true
			related[r.ItemID] = true
		}
	}

	index := map[string]int{}
	for _, e := range es {
		if !related[e.ItemID] {
			continue
		}
		index[e.ItemID] = len(g.Nodes)
		search := append([]string{e.Name, e.ElementType, e.Host.Hostname}, e.Tags...)
		g.Nodes = append(g.Nodes, graphNode{ID: e.ItemID, Name: e.Name, Type: e.ElementType, Search: strings.ToLower(strings.Join(search, " "))})
	}
	g.Shown = len(g.Nodes)

	for _, e := range es {
		for _, r := range e.Relationships {
			to, ok := index[r.ItemID]
			if !ok {
				to = len(g.Nodes)
				index[r.ItemID] = to
				g.Nodes = append(g.Nodes, graphNode{ID: r.ItemID, Name: "(missing)", Search: "(missing) " + strings.ToLower(r.ItemID), Missing: true})
			}
			g.Edges = append(g.Edges, graphEdge{From: index[e.ItemID], To: to, Type: r.RelationshipType})
		}
	}

	return g
}

func showElementGraph(c echo.Context) error {
	es, _ := operations.GetElementsAll()
	return c.Render(http.StatusOK, "elementgraph.html", buildElementGraph(es))
}
