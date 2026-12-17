// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package jparead lowers resolved Hibernate mappings to JDBC plans.
// It has no dependency on an oracle recording or on a live database.
package jparead

import (
	"fmt"
	"regexp"
	"strings"
)

// Mapping is the single, owning many-to-many shape. Its caller
// must establish the shape and dialect from the selected witness first.
// Field lists are in hydration order, excluding the identifier.
type Mapping struct {
	Root, RootID, RootAlias               string
	Fields                                []string
	Link, OwnerKey, ElementKey, RoleAlias string
	Child, ChildID                        string
	ChildFields                           []string
	Batch                                 int
}

type Plan struct {
	Root, One, Many string
	Batch           int
}

var identifier = regexp.MustCompile("^[a-z][a-z0-9_]*$")

// FindAll emits the unpaged Hibernate 7.4 PostgreSQL criteria select and
// the two possible secondary selects. Literal case and spacing are part
// of the JVM contract. Bind owner keys separately at execution.
func FindAll(m Mapping) (Plan, error) {
	return selectRows(m, true)
}
func selectRows(m Mapping, hasLink bool) (Plan, error) {
	if hasLink && m.Batch < 1 {
		return Plan{}, fmt.Errorf("findAll: unsupported batch size %d", m.Batch)
	}
	groups := [][]string{{m.Root, m.RootID, m.RootAlias}, m.Fields}
	if hasLink {
		groups = append(groups, []string{m.Link, m.OwnerKey, m.ElementKey, m.RoleAlias, m.Child, m.ChildID}, m.ChildFields)
	}
	for _, names := range groups {
		for _, name := range names {
			if !identifier.MatchString(name) {
				return Plan{}, fmt.Errorf("findAll: unsupported unquoted identifier %q", name)
			}
		}
	}
	columns := func(alias, id string, fields []string) string {
		var b strings.Builder
		b.WriteString(alias + "." + id)
		for _, f := range fields {
			b.WriteString("," + alias + "." + f)
		}
		return b.String()
	}
	root, link, child := m.RootAlias+"1_0", m.RoleAlias+"1_0", m.RoleAlias+"1_1"
	selectRoot := fmt.Sprintf("select %s from %s %s", columns(root, m.RootID, m.Fields), m.Root, root)
	if !hasLink {
		return Plan{Root: selectRoot}, nil
	}
	owner := link + "." + m.OwnerKey
	fetch := fmt.Sprintf("select %s,%s from %s %s join %s %s on %s.%s=%s.%s where %s",
		owner, columns(child, m.ChildID, m.ChildFields), m.Link, link, m.Child, child, child, m.ChildID, link, m.ElementKey, owner)
	return Plan{Root: selectRoot, One: fetch + "=?", Many: fetch + " = any (?)", Batch: m.Batch}, nil
}
