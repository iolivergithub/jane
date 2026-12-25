// SPDX-FileCopyrightText: (C) 2026 Ian Oliver
// SPDX-License-Identifier: BSD-3-Clause-Clear

package webui

import (
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/labstack/echo/v4"

	"a10/auth"
	"a10/logging"
	"a10/operations"
	"a10/structures"
)

// The graph view of the elements page: the elements and their relationships
// (#118) as directed edges, where relationships are also added and removed.
// The layout is done in the browser, in elementgraph.html.

// graphNode is one element; Missing if it is the target of a relationship but
// no longer exists.
type graphNode struct {
	ID      string        `json:"id"`
	Name    string        `json:"name"`
	Type    string        `json:"type"`
	Search  string        `json:"search"`
	Missing bool          `json:"missing"`
	Session *graphSession `json:"session"` // the latest attestation session, nil if none
}

// graphSession is an element's results in one session, as on its card.
type graphSession struct {
	ID      string        `json:"id"`
	Label   string        `json:"label"` // "MM-DD HH:MM", UTC
	Time    string        `json:"time"`
	Results []graphResult `json:"results"`
}

type graphResult struct {
	ID      string `json:"id"`
	Outcome string `json:"outcome"` // pass, fail or other
	Title   string `json:"title"`
}

// graphLatest makes the latest session of an element's results (newest first).
func graphLatest(rs []structures.Result) *graphSession {
	latest := latestSessions(rs, 1)
	if len(latest) == 0 {
		return nil
	}
	s := latest[0]
	g := &graphSession{ID: s.SessionID, Label: shortLabel(s.VerifiedAt), Time: EpochToUTCsimple(s.VerifiedAt)}
	for _, r := range s.Results {
		title := r.RuleName
		if r.Message != "" {
			title += ": " + r.Message
		}
		g.Results = append(g.Results, graphResult{ID: r.ItemID, Outcome: resultOutcome(r.Result), Title: title})
	}
	return g
}

// graphEdge is one relationship. From and To are indexes into Nodes, From
// being the element the relationship is stored on.
type graphEdge struct {
	From int    `json:"from"`
	To   int    `json:"to"`
	Type string `json:"type"`
}

type elementGraph struct {
	Nodes   []graphNode
	Edges   []graphEdge
	Types   []string // relationship types to suggest: the conventional ones and those in use
	Related int      // elements with relationships, without the missing ones
	Total   int      // all elements
}

// Unrelated is the number of elements without relationships.
func (g elementGraph) Unrelated() int { return g.Total - g.Related }

// buildElementGraph makes a node of every element, in the order given,
// followed by the missing ones. results looks up an element's results, newest
// first.
func buildElementGraph(es []structures.Element, results func(itemid string) []structures.Result) elementGraph {
	g := elementGraph{Nodes: []graphNode{}, Edges: []graphEdge{}, Total: len(es)}

	index := map[string]int{}
	for i, e := range es {
		index[e.ItemID] = i
		search := append([]string{e.Name, e.ElementType, e.Host.Hostname}, e.Tags...)
		g.Nodes = append(g.Nodes, graphNode{ID: e.ItemID, Name: e.Name, Type: e.ElementType, Search: strings.ToLower(strings.Join(search, " ")), Session: graphLatest(results(e.ItemID))})
	}

	related := map[int]bool{}
	types := slices.Clone(structures.RelationshipTypes)
	for from, e := range es {
		for _, r := range e.Relationships {
			to, ok := index[r.ItemID]
			if !ok {
				to = len(g.Nodes)
				index[r.ItemID] = to
				g.Nodes = append(g.Nodes, graphNode{ID: r.ItemID, Name: "(missing)", Search: "(missing) " + strings.ToLower(r.ItemID), Missing: true})
			}
			g.Edges = append(g.Edges, graphEdge{From: from, To: to, Type: r.RelationshipType})
			related[from], related[to] = true, true
			types = append(types, r.RelationshipType)
		}
	}
	for i := range related {
		if !g.Nodes[i].Missing {
			g.Related++
		}
	}
	slices.Sort(types)
	g.Types = slices.Compact(types)

	return g
}

func showElementGraph(c echo.Context) error {
	es, _ := operations.GetElementsAll()
	return c.Render(http.StatusOK, "elementgraph.html", buildElementGraph(es, func(itemid string) []structures.Result {
		rs, _ := operations.GetResultsByElementID(itemid, cardResultsFetched)
		return rs
	}))
}

// processAddRelationship and processRemoveRelationship change one relationship
// of the element, from the graph page. The change itself, with its checks and
// "IM" log entry, is the operation the REST API uses too; one more log entry
// records who made it.
func processAddRelationship(c echo.Context) error {
	return changeRelationship(c, "addrelationship", operations.AddElementRelationship)
}

func processRemoveRelationship(c echo.Context) error {
	return changeRelationship(c, "deleterelationship", operations.DeleteElementRelationship)
}

func changeRelationship(c echo.Context, action string, change func(string, structures.ElementRelationship) error) error {
	id := c.Param("itemid")
	rel := structures.ElementRelationship{
		RelationshipType: strings.TrimSpace(c.FormValue("relationshiptype")),
		ItemID:           c.FormValue("target"),
	}
	if err := change(id, rel); err != nil {
		return echo.NewHTTPError(http.StatusConflict, "Relationship not changed: "+err.Error())
	}
	by := auth.CurrentUser(c)
	if by == "" {
		by = "(auth off)"
	}
	logging.MakeLogEntry("UI", action, id, "element", fmt.Sprintf("%s %s by %s from the Web UI (%s)", rel.RelationshipType, rel.ItemID, by, c.RealIP()))

	return c.Redirect(http.StatusSeeOther, "/elements/graph#"+url.PathEscape(id))
}
