// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jparead

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/marcelocantos/jago/rt/jpa"
)

// graphSQL lowers Hibernate 7.4's identifier loader for the witnessed
// graph shape. The root joins its list, ordered by the list's order
// column, and each list element's many-to-one targets inline at the
// attribute's position. The element's own set follows by key. Aliases are
// the attribute stems with Hibernate's 1_0 suffix; they must not repeat.
func graphSQL(g *jpa.Graph) (root, one, many string, err error) {
	seen := map[string]bool{}
	alias := func(n *jpa.GraphNode) (string, error) {
		a := n.Alias + "1_0"
		if seen[a] || !identifier.MatchString(n.Alias) || !identifier.MatchString(n.Table) || !identifier.MatchString(n.ID) {
			return "", fmt.Errorf("unsupported graph alias or table %q", n.Table)
		}
		seen[a] = true
		return a, nil
	}
	var columns func(n *jpa.GraphNode, a string, b *strings.Builder, joins *[]string) error
	columns = func(n *jpa.GraphNode, a string, b *strings.Builder, joins *[]string) error {
		b.WriteString(a + "." + n.ID)
		for _, attr := range n.Attrs {
			if !identifier.MatchString(attr.Column) {
				return fmt.Errorf("unsupported column %q", attr.Column)
			}
			if attr.Join == nil {
				b.WriteString("," + a + "." + attr.Column)
				continue
			}
			target := attr.Join
			if target.Plural != nil || slices.ContainsFunc(target.Attrs, func(x jpa.GraphAttr) bool { return x.Join != nil }) {
				return fmt.Errorf("nested association under %s", attr.Property)
			}
			t, err := alias(target)
			if err != nil {
				return err
			}
			*joins = append(*joins, fmt.Sprintf(" left join %s %s on %s.%s=%s.%s", target.Table, t, t, target.ID, a, attr.Column))
			b.WriteString(",")
			if err := columns(target, t, b, joins); err != nil {
				return err
			}
		}
		return nil
	}
	r := &g.Root
	ra, err := alias(r)
	if err != nil {
		return "", "", "", err
	}
	if slices.ContainsFunc(r.Attrs, func(x jpa.GraphAttr) bool { return x.Join != nil }) {
		return "", "", "", fmt.Errorf("unsupported root association")
	}
	var b strings.Builder
	var joins []string
	b.WriteString("select ")
	if err := columns(r, ra, &b, &joins); err != nil {
		return "", "", "", err
	}
	order := ""
	list := r.Plural
	if list != nil {
		e := &list.Element
		ea, err := alias(e)
		if err != nil {
			return "", "", "", err
		}
		if !identifier.MatchString(list.Key) || !identifier.MatchString(list.Order) {
			return "", "", "", fmt.Errorf("unsupported collection key or order")
		}
		b.WriteString("," + ea + "." + list.Key + ",")
		joins = append([]string{fmt.Sprintf(" left join %s %s on %s.%s=%s.%s", e.Table, ea, ra, r.ID, ea, list.Key)}, joins...)
		if err := columns(e, ea, &b, &joins); err != nil {
			return "", "", "", err
		}
		order = " order by " + ea + "." + list.Order
	}
	root = b.String() + " from " + r.Table + " " + ra + strings.Join(joins, "") + " where " + ra + "." + r.ID + "=?" + order
	if list == nil || list.Element.Plural == nil {
		return root, "", "", nil
	}
	set := list.Element.Plural
	leaf := &set.Element
	if leaf.Plural != nil || slices.ContainsFunc(leaf.Attrs, func(x jpa.GraphAttr) bool { return x.Join != nil }) || set.Batch < 1 {
		return "", "", "", fmt.Errorf("unsupported batched collection element")
	}
	seen = map[string]bool{}
	la, err := alias(leaf)
	if err != nil {
		return "", "", "", err
	}
	if !identifier.MatchString(set.Key) || !identifier.MatchString(set.Order) {
		return "", "", "", fmt.Errorf("unsupported collection key or order")
	}
	b.Reset()
	b.WriteString("select " + la + "." + set.Key + ",")
	if err := columns(leaf, la, &b, &joins); err != nil {
		return "", "", "", err
	}
	fetch := b.String() + " from " + leaf.Table + " " + la + " where " + la + "." + set.Key
	tail := " order by " + la + "." + set.Order
	return root, fetch + "=?" + tail, fetch + " = any (?)" + tail, nil
}

// resolveGraph admits a view whose single model attribute is the root of
// a witnessed graph. Its value slots read the root's text columns only.
func resolveGraph(r jpa.Route) (jpa.Read, error) {
	var empty jpa.Read
	g := r.Graph
	if r.View == nil || r.View.Status != 0 || r.ErrorView != nil || r.Kind != "graph" || r.Effects.Locale == "" || !routePath(r) ||
		len(r.Params) != 1 || r.Params[0].Name != g.Param || !r.Params[0].Path || r.Params[0].Type != "java.lang.Integer" ||
		r.Repository != "" || r.Call != "" || r.Service != nil || r.Cache != "" || r.XML != nil ||
		g.Call != "findById(Ljava/lang/Integer;)Ljava/util/Optional;" && g.Call != "findById(Ljava/lang/Object;)Ljava/util/Optional;" ||
		!variableName.MatchString(g.Model) {
		return empty, fmt.Errorf("invalid graph view plan")
	}
	if !slices.Equal(slices.Sorted(maps.Keys(r.ErrorViews)), []string{"400", "500"}) {
		return empty, fmt.Errorf("missing graph error views")
	}
	for status, view := range r.ErrorViews {
		if fmt.Sprint(view.Status) != status {
			return empty, fmt.Errorf("mismatched error view %s", status)
		}
		if err := validateView(view, nil); err != nil {
			return empty, err
		}
	}
	text := map[string]bool{}
	for _, a := range g.Root.Attrs {
		if a.Join == nil && a.Type == "java.lang.String" {
			text[g.Model+"."+a.Property] = true
		}
	}
	if err := validateView(r.View, text); err != nil {
		return empty, err
	}
	root, one, many, err := graphSQL(g)
	if err != nil {
		return empty, err
	}
	return jpa.Read{Route: r, Query: root, One: one, Many: many}, nil
}

func validateEscapes(view *jpa.View) error {
	for name, table := range view.Escapes {
		if name == "" {
			return fmt.Errorf("unnamed escape table")
		}
		for from, to := range table {
			if utf8.RuneCountInString(from) != 1 || !strings.HasPrefix(to, "&") || !strings.HasSuffix(to, ";") {
				return fmt.Errorf("invalid escape %q", from)
			}
		}
	}
	return nil
}
