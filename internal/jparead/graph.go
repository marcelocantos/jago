// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jparead

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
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
	if g.Reload {
		if err := validateGraphView(r.View, g); err != nil {
			return empty, err
		}
		root, one, many, err := graphSQL(g)
		if err != nil {
			return empty, err
		}
		return jpa.Read{Route: r, Query: root, One: one, Many: many}, nil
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

// vtype is what a view expression yields: entity (with its node), list
// (of node), set (a sorted getter's set before sorting), string, int,
// long, bool, ints (a sequence), date, or absent (a name the model never
// holds). rel and elem describe an entity's sorted set; only is the one
// property an element of such a set may read.
type vtype struct {
	kind       string
	node, elem *jpa.GraphNode
	rel        *jpa.Relation
	only       string
}

var redirectTarget = regexp.MustCompile(`^/[a-zA-Z0-9_./-]*\?[a-zA-Z0-9_]+=1$`)

// validatePageView checks a view over one page of a repository's findAll:
// its plan, error views, and every expression over the page model.
func validatePageView(r jpa.Route) error {
	pv := r.PageView
	if r.View == nil || r.View.Status != 0 || r.ErrorView != nil || r.Kind != "page" || r.Effects.Locale == "" || !routePath(r) ||
		len(r.Params) != 1 || r.Params[0].Path || r.Params[0].Required || r.Params[0].Type != "int" || r.Params[0].DefaultValue == nil ||
		r.Service != nil || r.XML != nil || r.Response != "" || r.Size || r.Inside || r.Failure != nil ||
		pv.Size < 1 || !redirectTarget.MatchString(pv.Redirect) || strings.Contains(pv.Redirect, "..") || strings.Contains(pv.Redirect, "//") {
		return fmt.Errorf("invalid page view plan")
	}
	if _, err := strconv.ParseInt(*r.Params[0].DefaultValue, 10, 32); err != nil {
		return fmt.Errorf("invalid page default %q", *r.Params[0].DefaultValue)
	}
	names := []string{pv.Current, pv.Total, pv.Items, pv.List}
	for i, name := range names {
		if !variableName.MatchString(name) || slices.Contains(names[:i], name) {
			return fmt.Errorf("invalid page model name %q", name)
		}
	}
	if !slices.Equal(slices.Sorted(maps.Keys(r.ErrorViews)), []string{"400", "500"}) {
		return fmt.Errorf("missing page view error views")
	}
	for status, view := range r.ErrorViews {
		if fmt.Sprint(view.Status) != status {
			return fmt.Errorf("mismatched error view %s", status)
		}
		if err := validateView(view, nil); err != nil {
			return err
		}
	}
	root, err := pageNode(r.Root)
	if err != nil {
		return err
	}
	list := vtype{kind: "list", node: root}
	if l := r.Relation; l != nil {
		if l.Lazy || l.JSON == "" || l.Sort == "" {
			return fmt.Errorf("unsupported page view collection")
		}
		elem, err := pageNode(l.Child)
		if err != nil {
			return err
		}
		list.rel, list.elem = l, elem
	}
	view := r.View
	if len(view.Parts) == 0 || len(view.Samples) == 0 || view.Messages["en"] == nil || view.Messages[""] == nil || view.Messages["*"] == nil {
		return fmt.Errorf("page view without parts, samples or message bundles")
	}
	if err := validateEscapes(view); err != nil {
		return err
	}
	return checkParts(view, view.Parts, map[string]vtype{
		pv.Current: {kind: "int"}, pv.Total: {kind: "int"}, pv.Items: {kind: "long"}, pv.List: list,
	}, false)
}

// pageNode describes a page entity's columns as a graph node. SpEL reads
// the bean property; the runtime holds Jackson's name, so they must agree.
func pageNode(e jpa.Entity) (*jpa.GraphNode, error) {
	if len(e.Columns) == 0 || e.Columns[0].Property != "id" {
		return nil, fmt.Errorf("page entity without an id property")
	}
	n := &jpa.GraphNode{ClassName: e.ClassName, Table: e.Table, Alias: e.Alias, ID: e.Columns[0].SQL}
	for _, c := range e.Columns {
		if c.Property != c.JSON {
			return nil, fmt.Errorf("renamed property %s", c.Property)
		}
	}
	for _, c := range e.Columns[1:] {
		n.Attrs = append(n.Attrs, jpa.GraphAttr{Property: c.Property, Column: c.SQL, Type: c.Type})
	}
	return n, nil
}

var datePattern = regexp.MustCompile(`^(yyyy|MM|dd)([-/. ](yyyy|MM|dd))*$`)

// validateGraphView checks a view the witness compiled over the whole
// loaded graph: every expression is one the runtime evaluates, over names
// in scope, reading properties the graph maps, with the type each use
// needs, and the runtime has samples to reproduce before it serves.
func validateGraphView(view *jpa.View, g *jpa.Graph) error {
	if len(view.Parts) == 0 || len(view.Samples) == 0 || view.Messages["en"] == nil || view.Messages[""] == nil || view.Messages["*"] == nil {
		return fmt.Errorf("graph view without parts, samples or message bundles")
	}
	if err := validateEscapes(view); err != nil {
		return err
	}
	return checkParts(view, view.Parts, map[string]vtype{g.Model: {kind: "entity", node: &g.Root}}, false)
}

func checkParts(view *jpa.View, parts []jpa.Part, scope map[string]vtype, link bool) error {
	for _, part := range parts {
		if part.Kind != "eval" && part.Escape != "" || part.Kind != "each" && part.Kind != "link" && part.Kind != "if" && len(part.Body) > 0 {
			return fmt.Errorf("malformed %s part", part.Kind)
		}
		if link && part.Kind != "text" && part.Kind != "eval" {
			return fmt.Errorf("%s part in a link", part.Kind)
		}
		switch part.Kind {
		case "text":
		case "message":
			for _, bundle := range view.Messages {
				if _, ok := bundle[part.Value]; !ok {
					return fmt.Errorf("missing message %s", part.Value)
				}
			}
		case "link":
			if (part.Value == "") == (len(part.Body) == 0) {
				return fmt.Errorf("malformed link")
			}
			if err := checkParts(view, part.Body, scope, true); err != nil {
				return err
			}
		case "eval":
			t, err := typeOf(part.Expr, scope)
			if err != nil {
				return err
			}
			switch {
			case t.kind == "string" && !link && view.Escapes[part.Escape] != nil:
			case (t.kind == "int" || t.kind == "long" || t.kind == "absent" && !link) && part.Escape == "":
			default:
				return fmt.Errorf("unwritable %s view value", t.kind)
			}
		case "each":
			t, err := typeOf(part.Expr, scope)
			if err != nil {
				return err
			}
			if _, bound := scope[part.Value]; t.kind != "list" && t.kind != "ints" || bound || !variableName.MatchString(part.Value) {
				return fmt.Errorf("unsupported iteration %s", part.Value)
			}
			inner := maps.Clone(scope)
			inner[part.Value] = vtype{kind: "entity", node: t.node, rel: t.rel, elem: t.elem, only: t.only}
			if t.kind == "ints" {
				inner[part.Value] = vtype{kind: "int"}
			}
			if err := checkParts(view, part.Body, inner, false); err != nil {
				return err
			}
		case "if":
			t, err := typeOf(part.Expr, scope)
			if err != nil {
				return err
			}
			if t.kind != "bool" || part.Value != "if" && part.Value != "unless" {
				return fmt.Errorf("unsupported condition %s on a %s", part.Value, t.kind)
			}
			if err := checkParts(view, part.Body, scope, false); err != nil {
				return err
			}
		default:
			return fmt.Errorf("unknown graph view part %s", part.Kind)
		}
	}
	return nil
}

func typeOf(e *jpa.Expr, scope map[string]vtype) (vtype, error) {
	if e == nil {
		return vtype{}, fmt.Errorf("missing view expression")
	}
	arity := map[string]int{"var": 0, "str": 0, "int": 0, "prop": 1, "date": 1, "concat": 2, "text": 2, "sorted": 1, "seq": 2,
		"add": 2, "sub": 2, "eq": 2, "ne": 2, "gt": 2, "lt": 2, "ge": 2, "le": 2}
	if n, ok := arity[e.Op]; !ok || len(e.Args) != n {
		return vtype{}, fmt.Errorf("unknown view expression %s", e.Op)
	}
	var args []vtype
	for _, a := range e.Args {
		t, err := typeOf(a, scope)
		if err != nil {
			return vtype{}, err
		}
		args = append(args, t)
	}
	scalar := map[string]string{"java.lang.String": "string", "java.lang.Integer": "int", "java.lang.Long": "long", "java.time.LocalDate": "date"}
	switch e.Op {
	case "var":
		if t, ok := scope[e.Value]; ok {
			return t, nil
		}
		if !variableName.MatchString(e.Value) {
			return vtype{}, fmt.Errorf("invalid view variable %q", e.Value)
		}
		return vtype{kind: "absent"}, nil
	case "str":
		return vtype{kind: "string"}, nil
	case "int":
		if _, err := strconv.ParseInt(e.Value, 10, 32); err != nil {
			return vtype{}, fmt.Errorf("invalid view integer %q", e.Value)
		}
		return vtype{kind: "int"}, nil
	case "prop":
		n := args[0].node
		if args[0].kind != "entity" {
			return vtype{}, fmt.Errorf("property %s of a %s", e.Value, args[0].kind)
		}
		if only := args[0].only; only != "" && e.Value != only {
			return vtype{}, fmt.Errorf("property %s of an element ordered only by %s", e.Value, only)
		}
		if l := args[0].rel; l != nil && e.Value == l.JSON {
			return vtype{kind: "set", node: args[0].elem, only: l.Sort}, nil
		}
		if l := args[0].rel; l != nil && l.Count != "" && e.Value == l.Count {
			return vtype{kind: "int"}, nil
		}
		if e.Value == "id" {
			return vtype{kind: "int"}, nil
		}
		for _, a := range n.Attrs {
			if a.Property != e.Value {
				continue
			}
			if a.Join != nil {
				return vtype{kind: "entity", node: a.Join}, nil
			}
			if kind := scalar[a.Type]; kind != "" {
				return vtype{kind: kind}, nil
			}
		}
		if n.Plural != nil && n.Plural.Property == e.Value {
			return vtype{kind: "list", node: &n.Plural.Element}, nil
		}
		return vtype{}, fmt.Errorf("unmapped view property %s of %s", e.Value, n.ClassName)
	case "sorted":
		if args[0].kind != "set" || e.Value != args[0].only {
			return vtype{}, fmt.Errorf("sorted %s by %s", args[0].kind, e.Value)
		}
		return vtype{kind: "list", node: args[0].node, only: args[0].only}, nil
	case "seq", "add", "sub", "eq", "ne", "gt", "lt", "ge", "le":
		if args[0].kind != "int" || args[1].kind != "int" {
			return vtype{}, fmt.Errorf("%s of a %s and a %s", e.Op, args[0].kind, args[1].kind)
		}
		switch e.Op {
		case "seq":
			return vtype{kind: "ints"}, nil
		case "add", "sub":
			return vtype{kind: "int"}, nil
		}
		return vtype{kind: "bool"}, nil
	case "concat":
		for _, a := range args {
			if a.kind != "string" && a.kind != "int" && a.kind != "long" {
				return vtype{}, fmt.Errorf("concatenation of a %s", a.kind)
			}
		}
		return vtype{kind: "string"}, nil
	case "text":
		if args[0].kind != "entity" || args[1].kind != "string" {
			return vtype{}, fmt.Errorf("invalid entity text")
		}
		return vtype{kind: "string"}, nil
	default: // date
		if args[0].kind != "date" || !datePattern.MatchString(e.Value) {
			return vtype{}, fmt.Errorf("invalid date format %q", e.Value)
		}
		return vtype{kind: "string"}, nil
	}
}
