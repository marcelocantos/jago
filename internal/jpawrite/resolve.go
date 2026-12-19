// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package jpawrite checks the write section of a JPA witness (🎯T29.4)
// and lowers each witnessed write to a runtime plan. The statements are
// derived from the entity's mapping facts and must equal the ones
// Hibernate itself generated for the same mapping; no recording enters.
package jpawrite

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/rt/jpa"
)

var identifier = regexp.MustCompile("^[a-z][a-z0-9_]*$")

var scalars = map[string]bool{"java.lang.String": true, "java.lang.Integer": true, "java.lang.Long": true, "java.lang.Boolean": true}

var verbs = map[string]bool{"POST": true, "PUT": true, "PATCH": true, "DELETE": true}

// Statements derives Hibernate 7.4's PostgreSQL loader, insert, update
// and delete for a single-table entity with an IDENTITY key. Attribute
// order is the mapping's (Hibernate sorts non-identifier attributes by
// name); the identifier column is first.
func Statements(e jpa.Entity) (sel, insert, update, del string, err error) {
	if len(e.Columns) < 2 || !identifier.MatchString(e.Table) || !identifier.MatchString(e.Alias) {
		return "", "", "", "", fmt.Errorf("unsupported entity table or alias")
	}
	names := make([]string, len(e.Columns))
	for i, c := range e.Columns {
		if !identifier.MatchString(c.SQL) || !scalars[c.Type] || i == 0 && c.Type != "java.lang.Integer" {
			return "", "", "", "", fmt.Errorf("unsupported column %q", c.SQL)
		}
		names[i] = c.SQL
	}
	alias := e.Alias + "1_0"
	qualified := make([]string, len(names))
	for i, n := range names {
		qualified[i] = alias + "." + n
	}
	sel = fmt.Sprintf("select %s from %s %s where %s=?", strings.Join(qualified, ","), e.Table, alias, qualified[0])
	marks := strings.TrimSuffix(strings.Repeat("?,", len(names)-1), ",")
	insert = fmt.Sprintf("insert into %s (%s) values (%s)", e.Table, strings.Join(names[1:], ","), marks)
	sets := make([]string, len(names)-1)
	for i, n := range names[1:] {
		sets[i] = n + "=?"
	}
	update = fmt.Sprintf("update %s set %s where %s=?", e.Table, strings.Join(sets, ","), names[0])
	del = fmt.Sprintf("delete from %s where %s=?", e.Table, names[0])
	return sel, insert, update, del, nil
}

// Resolve checks every witnessed write against the jar and lowers it.
// A write that cannot be lowered moves to denied with the reason.
// legacy reports the Boot 3.5 / Hibernate 6.6 line, which writes are not
// measured on.
func Resolve(app *appjar.App, raw map[string]json.RawMessage, denied map[string]string, legacy bool) (map[string]jpa.Write, error) {
	writes := map[string]jpa.Write{}
	for key, data := range raw {
		verb, path, ok := strings.Cut(key, " ")
		if !ok || !verbs[verb] {
			return nil, fmt.Errorf("invalid write key %q", key)
		}
		if _, dup := denied[key]; dup {
			return nil, fmt.Errorf("conflicting witness for %s", key)
		}
		var w jpa.Write
		d := json.NewDecoder(bytes.NewReader(data))
		d.DisallowUnknownFields()
		if err := d.Decode(&w); err != nil {
			return nil, fmt.Errorf("%s: %w", key, err)
		}
		if w.Method != verb || w.Path != path {
			return nil, fmt.Errorf("conflicting witness for %s", key)
		}
		for _, cls := range []string{w.Controller, w.Service, w.Repository, w.Entity.ClassName} {
			if app.Classes[cls] == nil {
				return nil, fmt.Errorf("%s: missing witnessed class %s", key, cls)
			}
		}
		if !hasMethod(app, w.Controller, w.Handler) || !hasMethod(app, w.Service, w.ServiceMethod) {
			return nil, fmt.Errorf("%s: missing witnessed handler or service method", key)
		}
		for _, site := range w.Roots {
			cls, member, ok := strings.Cut(site, "#")
			if !ok || !hasMethod(app, cls, member) {
				return nil, fmt.Errorf("%s: missing witnessed exception handler %q", key, site)
			}
		}
		if reason := check(&w, legacy); reason != "" {
			denied[key] = reason
			continue
		}
		writes[key] = w
	}
	return writes, nil
}

func hasMethod(app *appjar.App, cls, member string) bool {
	c := app.Classes[cls]
	if c == nil {
		return false
	}
	for _, m := range c.Class.Methods {
		if m.Name+m.Descriptor == member {
			return true
		}
	}
	return false
}

// check validates the program against the entity and derives the
// statements; it returns a refusal reason, or "".
func check(w *jpa.Write, legacy bool) string {
	if legacy {
		return "JPA writes are measured on Hibernate 7.4 only"
	}
	sel, insert, update, del, err := Statements(w.Entity)
	if err != nil {
		return err.Error()
	}
	if insert != w.Mutations.Insert || update != w.Mutations.Update || del != w.Mutations.Delete {
		return "Hibernate's mutation SQL differs from the derivation"
	}
	w.Select, w.Insert, w.Update, w.Delete = sel, insert, update, del
	props := map[string]string{}
	for _, c := range w.Entity.Columns {
		props[c.Property] = c.Type
	}
	if len(w.Params) == 0 && w.Path != "" && strings.Contains(w.Path, "{") {
		return "unbound path variable"
	}
	for _, p := range w.Params {
		if !scalars[p.Type] {
			return "unsupported parameter type " + p.Type
		}
	}
	locals := map[int]bool{}
	arg := func(i int) bool { return i >= 0 && i < len(w.Params) }
	for _, s := range w.Program.Steps {
		switch s.Op {
		case "new":
			if locals[s.Local] {
				return "redefined local"
			}
			locals[s.Local] = true
		case "find", "deleteById":
			if !arg(s.Arg) || w.Params[s.Arg].Type != "java.lang.Integer" || !w.Params[s.Arg].Required {
				return "identifier argument is not a required Integer"
			}
			if s.Op == "find" {
				if locals[s.Local] {
					return "redefined local"
				}
				locals[s.Local] = true
			}
		case "set":
			typ, ok := props[s.Property]
			if !locals[s.Local] || !ok || s.Value == nil {
				return "invalid set step"
			}
			switch s.Value.Kind {
			case "arg":
				if !arg(s.Value.Index) || w.Params[s.Value.Index].Type != typ {
					return "argument type differs from " + s.Property
				}
			case "get":
				if !locals[s.Value.Index] || props[s.Value.Property] != typ || s.Value.Property == w.Entity.Columns[0].Property {
					return "invalid property copy"
				}
			default:
				return "invalid value"
			}
		case "save":
			if !locals[s.Local] || locals[s.Result] {
				return "invalid save step"
			}
			locals[s.Result] = true
		case "delete":
			if !locals[s.Local] {
				return "invalid delete step"
			}
		default:
			return "unknown step " + s.Op
		}
	}
	if w.Program.Result >= 0 && !locals[w.Program.Result] || w.ReturnsEntity != (w.Program.Result >= 0) {
		return "invalid program result"
	}
	if w.Failures["integrity"] == 0 {
		return "unhandled integrity failure"
	}
	raisesMissing, raisesStale := false, false
	identified := map[int]bool{}
	idProp := ""
	if len(w.Entity.Columns) > 0 {
		idProp = w.Entity.Columns[0].Property
	}
	for _, s := range w.Program.Steps {
		if s.Op == "find" {
			raisesMissing = true
		}
		if s.Op == "set" && s.Property == idProp {
			identified[s.Local] = true
		}
	}
	for _, s := range w.Program.Steps {
		if s.Op == "save" && identified[s.Local] {
			raisesStale = true
		}
	}
	if raisesMissing && w.Failures["missing"] == 0 {
		return "unhandled missing failure"
	}
	if raisesStale && w.Failures["stale"] == 0 {
		return "unhandled stale failure"
	}
	for kind, status := range w.Failures {
		if status < 400 || status > 499 || !slices.Contains([]string{"integrity", "missing", "stale"}, kind) {
			return "unsupported failure mapping"
		}
	}
	return ""
}
