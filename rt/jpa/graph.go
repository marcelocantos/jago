// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jpa

import (
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/jdbc"
	"github.com/marcelocantos/jago/rt/tx"
	"github.com/marcelocantos/jago/rt/web"
)

// graphRead serves a view whose model factory loads one entity graph.
// Query selects the root row joined to its list and that list's
// many-to-one targets. One and Many load the list elements' own
// collection for one or several keys.
type graphRead struct {
	Read
	db *jdbc.Template
	tm *tx.Manager
}

// decodeNode reads the node's identifier and attributes from offset in
// select order: the identifier, then each attribute in mapping order, with
// a joined target's own columns in place of its foreign key. A null joined
// identifier means no target.
func decodeNode(rs *jdbc.ResultSet, n *GraphNode, offset int32, targets map[string]map[int32]object) (int32, object, int32) {
	id := rs.GetInt(offset)
	if rs.WasNull() {
		return 0, nil, offset + width(n)
	}
	value := object{"id": id}
	index := offset + 1
	for _, a := range n.Attrs {
		if a.Join != nil {
			key, target, next := decodeNode(rs, a.Join, index, targets)
			index = next
			if target == nil {
				value[a.Property] = nil
				continue
			}
			// The persistence context interns every entity by identifier.
			pool := targets[a.Join.ClassName]
			if prior := pool[key]; prior != nil {
				target = prior
			} else {
				pool[key] = target
			}
			value[a.Property] = target
			continue
		}
		var scalar any
		switch a.Type {
		case "java.lang.String":
			scalar = rs.GetString(index)
		case "java.lang.Integer":
			scalar = rs.GetInt(index)
		case "java.time.LocalDate":
			// PostgreSQL's ISO text form of a DATE is the LocalDate's ISO form
			// for years 1 to 9999 (others are refused below), except the
			// days the 1582 cutover skipped: Hibernate reads through
			// java.sql.Date, which moves them ten days on. The witness
			// measured that on the attribute's own extractor and refused a
			// zone that skips a midnight (GraphRead.dates).
			text := rs.GetString(index)
			if !rs.WasNull() && (len(text) != 10 || text[4] != '-') {
				panic("jpa: unsupported date " + text)
			}
			if day, err := strconv.Atoi(strings.TrimPrefix(text, "1582-10-")); err == nil && len(text) == 10 && day >= 5 && day <= 14 {
				text = fmt.Sprintf("1582-10-%02d", day+10)
			}
			scalar = text
		default:
			panic("jpa: unresolved column type " + a.Type)
		}
		if rs.WasNull() {
			scalar = nil
		}
		value[a.Property] = scalar
		index++
	}
	return id, value, index
}

func width(n *GraphNode) int32 {
	w := int32(1)
	for _, a := range n.Attrs {
		if a.Join != nil {
			w += width(a.Join)
		} else {
			w++
		}
	}
	return w
}

// load runs Hibernate's identifier loader inside the repository's read-only
// transaction. It returns nil for a missing row.
func (g *graphRead) load(th *java.Thread, id int32) object {
	def := tx.NewDefinition()
	def.SetReadOnly(true)
	status := g.tm.GetTransaction(th, def)
	defer func() {
		if !status.IsCompleted() {
			g.tm.Rollback(th, status)
		}
	}()
	root := &g.Graph.Root
	list := root.Plural
	targets := map[string]map[int32]object{}
	var pool func(n *GraphNode)
	pool = func(n *GraphNode) {
		targets[n.ClassName] = map[int32]object{}
		for _, a := range n.Attrs {
			if a.Join != nil {
				pool(a.Join)
			}
		}
		if n.Plural != nil {
			pool(&n.Plural.Element)
		}
	}
	pool(root)
	var owner object
	var keys []int32
	elements := map[int32]object{}
	g.db.QueryHandleSetter(th, g.Query, func(_ *java.Thread, ps *jdbc.PreparedStatement) { ps.SetInt(1, id) }, func(_ *java.Thread, rs *jdbc.ResultSet) {
		if owner == nil {
			_, owner, _ = decodeNode(rs, root, 1, targets)
			if list != nil {
				owner[list.Property] = []object{}
			}
		}
		if list == nil {
			return
		}
		key, element, _ := decodeNode(rs, &list.Element, width(root)+2, targets)
		if element == nil {
			return
		}
		if prior := elements[key]; prior != nil {
			element = prior
		} else {
			elements[key] = element
			keys = append(keys, key)
		}
		owner[list.Property] = append(owner[list.Property].([]object), element)
	})
	if list != nil && list.Element.Plural != nil {
		set := list.Element.Plural
		for _, key := range keys {
			elements[key][set.Property] = []object{}
		}
		for batch := range EagerBatches(keys, set.Batch) {
			query := g.Many
			if len(batch) == 1 {
				query = g.One
			}
			g.db.QueryHandleSetter(th, query, func(_ *java.Thread, ps *jdbc.PreparedStatement) {
				if len(batch) == 1 {
					ps.SetInt(1, batch[0])
				} else {
					ps.SetIntArray(1, batch)
				}
			}, func(_ *java.Thread, rs *jdbc.ResultSet) {
				parent := elements[rs.GetInt(1)]
				_, child, _ := decodeNode(rs, &set.Element, 2, targets)
				parent[set.Property] = append(parent[set.Property].([]object), child)
			})
		}
	}
	g.tm.Commit(th, status)
	return owner
}

func (g *graphRead) serve(w http.ResponseWriter, c *web.Ctx) {
	if g.Effects.Locale != "" && !changeLocale(c, g.Effects.Locale) {
		_, response := c.Servlet()
		response.SendError(http.StatusInternalServerError, "")
		return
	}
	c.ErrorHTML = func(status int) (string, string, bool) {
		view := g.ErrorViews[strconv.Itoa(status)]
		if view == nil {
			return "", "", false
		}
		body, language := view.content(c, nil)
		return body, language, true
	}
	p := g.Params[0]
	param := web.Param{Name: p.Name, Type: p.Type, Required: p.Required}
	id := *web.PathVariable(c, &param, web.IntBox).(*int32)
	req := c.Request
	th := java.NewThread(req.Context(), req.Method+" "+req.URL.Path)
	model := g.load(th, id)
	if model != nil && g.Graph.Reload {
		// The handler's own lookup, in its own transaction; the view
		// renders this load. A row deleted in between throws as the
		// factory's would.
		model = g.load(th, id)
	}
	if model == nil {
		// orElseThrow's IllegalArgumentException reaches no handler.
		log.Printf("%s: no %s %d", g.Path, g.Graph.Model, id)
		_, response := c.Servlet()
		response.SendError(http.StatusInternalServerError, "")
		return
	}
	g.View.render(w, c, object{g.Graph.Model: model})
}
