// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jparead

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/classfile"
	"github.com/marcelocantos/jago/internal/spring"
	"github.com/marcelocantos/jago/rt/jpa"
)

type Witness struct {
	Profile     string
	Dialect     string
	ServerMajor int
	Libraries   []string
	OpenInView  bool
	Tables      map[string]string
	SHA256      string
	Routes      map[string]jpa.Route
	Denied      map[string]string
}

type Model struct {
	Profile string
	Reads   map[string]jpa.Read
	Denied  map[string]string
	Digest  string
}

// Load checks artifact identity even for closure-only callers. The same
// resolution drives reporting and generation. A bare jar proves no profile.
func Load(app *appjar.App, jar, filename string) (*Model, error) {
	data, err := os.ReadFile(filename)
	if err != nil {
		return nil, err
	}
	var w Witness
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err := d.Decode(&w); err != nil {
		return nil, err
	}
	if !json.Valid(data) || w.Profile == "" || w.Routes == nil || w.Denied == nil {
		return nil, fmt.Errorf("incomplete JPA witness")
	}
	f, err := os.Open(jar)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return nil, err
	}
	if fmt.Sprintf("%x", h.Sum(nil)) != w.SHA256 {
		return nil, fmt.Errorf("JPA witness belongs to a different jar")
	}
	legacy := slices.Contains(app.Jars, "spring-data-jpa-3.5.13.jar")
	libs := []string{"spring-data-jpa-4.2.0.jar", "spring-data-commons-4.2.0.jar", "spring-jdbc-7.1.0.jar", "hibernate-core-7.4.15.Final.jar", "postgresql-42.7.14.jar"}
	if legacy {
		libs = []string{"spring-data-jpa-3.5.13.jar", "spring-data-commons-3.5.13.jar", "spring-jdbc-6.2.19.jar", "hibernate-core-6.6.53.Final.jar", "postgresql-42.7.15.jar"}
	}
	if w.Dialect != "org.hibernate.dialect.PostgreSQLDialect" || w.ServerMajor != 16 || (w.OpenInView && len(w.Routes) > 0) {
		return nil, fmt.Errorf("unsupported witnessed JPA configuration")
	}
	for _, lib := range libs {
		if !slices.Contains(app.Jars, lib) || !slices.Contains(w.Libraries, strings.TrimSuffix(lib, ".jar")) {
			return nil, fmt.Errorf("unmeasured JPA provider combination, missing %s", lib)
		}
	}
	model := &Model{Profile: w.Profile, Reads: map[string]jpa.Read{}, Denied: w.Denied, Digest: fmt.Sprintf("%x", sha256.Sum256(data))}
	caches := map[string]string{}
	ops := (&spring.Index{App: app}).Operations()
	for path, r := range w.Routes {
		if w.Tables[strings.ReplaceAll(r.Root.ClassName, "/", ".")] != r.Root.Table {
			return nil, fmt.Errorf("%s: root table differs from the repository model", path)
		}
		if app.Classes[r.Root.ClassName] == nil || r.Relation != nil && app.Classes[r.Relation.Child.ClassName] == nil {
			return nil, fmt.Errorf("%s: missing witnessed entity", path)
		}
		if err := match(app, ops, r); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		if _, denied := w.Denied[path]; denied || path != r.Path {
			return nil, fmt.Errorf("conflicting witness for %s", path)
		}
		if r.Cache != "" {
			key := r.Repository + "." + r.Call
			if prior, ok := caches[r.Cache]; ok && prior != key {
				return nil, fmt.Errorf("unsupported cache key collision on %s", r.Cache)
			}
			caches[r.Cache] = key
		}
		read, err := resolve(r)
		if err != nil {
			model.Denied[path] = err.Error()
			continue
		}
		read.Hibernate6 = legacy
		read.Profile = w.Profile
		model.Reads[path] = read
	}
	return model, nil
}

const pageCall = "findAll(Lorg/springframework/data/domain/Pageable;)Lorg/springframework/data/domain/Page;"

var fixedPath = regexp.MustCompile("^/[a-zA-Z0-9_-]+(/[a-zA-Z0-9_-]+)*$")

func fields(e jpa.Entity) ([]string, error) {
	if len(e.Columns) == 0 {
		return nil, fmt.Errorf("missing identifier")
	}
	seen := map[string]bool{e.TransientFlag: true, "": true}
	var cols []string
	for i, c := range e.Columns {
		if c.Property == "" || seen[c.JSON] {
			return nil, fmt.Errorf("missing or duplicate property %q", c.JSON)
		}
		seen[c.JSON] = true
		if i > 0 {
			cols = append(cols, c.SQL)
		}
	}
	return cols, nil
}

func resolve(r jpa.Route) (jpa.Read, error) {
	var empty jpa.Read
	if !fixedPath.MatchString(r.Path) || r.Path == "/_jago/ready" || r.Controller == "" || r.Handler == "" || r.Repository == "" || r.Call == "" {
		return empty, fmt.Errorf("not a fixed GET with a repository receiver")
	}
	cols, err := fields(r.Root)
	if err != nil {
		return empty, err
	}
	m := Mapping{Root: r.Root.Table, RootID: r.Root.Columns[0].SQL, RootAlias: r.Root.Alias, Fields: cols}
	if l := r.Relation; l != nil {
		m.ChildFields, err = fields(l.Child)
		if err != nil {
			return empty, err
		}
		if l.Role == "" || l.Batch < 1 || l.Lazy && (l.JSON != "" || l.Count != "") {
			return empty, fmt.Errorf("unsupported collection fetch")
		}
		if l.JSON != "" && !slices.ContainsFunc(l.Child.Columns[1:], func(c jpa.Column) bool { return c.JSON == l.Sort }) {
			return empty, fmt.Errorf("unsupported child ordering")
		}
		m.Child, m.ChildID, m.RoleAlias = l.Child.Table, l.Child.Columns[0].SQL, l.Alias
		m.Link, m.OwnerKey, m.ElementKey, m.Batch = l.Table, l.OwnerKey, l.ElementKey, l.Batch
	}
	p, err := selectRows(m, r.Relation != nil)
	if err != nil {
		return empty, err
	}
	out := jpa.Read{Route: r, Query: p.Root, One: p.One, Many: p.Many}
	alias := m.RootAlias + "1_0."
	if r.Size && (r.Kind != "id" || r.Relation == nil || !r.Relation.Lazy || !r.Inside && r.Failure == nil) {
		return empty, fmt.Errorf("unmodelled collection access")
	}
	if f := r.Failure; f != nil && (!r.Size || r.Inside || f.Status < 400 || f.Status > 599 || f.TypeKey == "" || f.MessageKey == "" || f.TypeKey == f.MessageKey) {
		return empty, fmt.Errorf("unsupported exception mapping")
	}
	if r.Kind != "all" && (r.Cache != "" || r.Argument == "") {
		return empty, fmt.Errorf("need one uncached argument")
	}
	switch r.Kind {
	case "all":
		if r.Argument != "" || (r.Call != "findAll()Ljava/util/List;" && r.Call != "findAll()Ljava/util/Collection;") {
			return empty, fmt.Errorf("unsupported findAll overload")
		}
	case "page":
		if !r.Required || r.PageSize == "" || r.Argument == r.PageSize || r.Call != pageCall || r.Wrapper != "" || r.Relation != nil && !r.Relation.Lazy {
			return empty, fmt.Errorf("unsupported paginated findAll")
		}
		out.Query += " offset ? rows fetch first ? rows only"
		out.CountQuery = "select count(" + alias + m.RootID + ") from " + m.Root + " " + m.RootAlias + "1_0"
	case "id":
		if !r.Required || r.Call != "findById(Ljava/lang/Object;)Ljava/util/Optional;" || r.Wrapper != "" || r.Relation != nil && !r.Relation.Lazy {
			return empty, fmt.Errorf("unsupported identifier loader")
		}
		out.Query += " where " + alias + m.RootID + "=?"
	case "derived", "jpql":
		if r.Kind == "jpql" && (!r.Required || !strings.HasSuffix(r.Call, "(Ljava/lang/String;)Ljava/util/List;")) {
			return empty, fmt.Errorf("unsupported declared query signature")
		}
		if !strings.HasSuffix(r.Call, "(Ljava/lang/String;)Ljava/util/List;") && !strings.HasSuffix(r.Call, "(Ljava/lang/String;)Ljava/util/Collection;") {
			return empty, fmt.Errorf("unsupported derived signature")
		}
		scalar := func(property string) string {
			for _, c := range r.Root.Columns[1:] {
				if c.Property == property {
					return alias + c.SQL
				}
			}
			return ""
		}
		where := scalar(r.Predicate)
		if where == "" {
			return empty, fmt.Errorf("unknown scalar predicate %q", r.Predicate)
		}
		order := ""
		if r.Order != "" {
			field := scalar(r.Order)
			if field == "" {
				return empty, fmt.Errorf("unknown sort path %q", r.Order)
			}
			order = " order by " + field
			if r.Descending {
				order += " desc"
			}
		}
		out.Query += " where " + where + "=?" + order
		if r.Kind == "derived" {
			out.NullQuery = p.Root + " where " + where + " is null" + order
		}
	default:
		return empty, fmt.Errorf("unsupported dispatch %q", r.Kind)
	}
	return out, nil
}

// Even a correctly hashed archive cannot justify moving a resolution
// between two methods, overloads, repository receivers or HTTP paths.
func match(app *appjar.App, ops []spring.Operation, r jpa.Route) error {
	count := 0
	for _, op := range ops {
		if op.HTTPMethod == "GET" && op.Path == r.Path {
			if op.Class != r.Controller || op.Method != r.Handler || !op.Body {
				return fmt.Errorf("handler mismatch")
			}
			count++
		}
	}
	if count != 1 {
		return fmt.Errorf("expected one mapped GET")
	}
	controller, repo := app.Classes[r.Controller], app.Classes[r.Repository]
	if controller == nil || repo == nil || repo.Class.Access&classfile.AccInterface == 0 {
		return fmt.Errorf("missing controller or repository")
	}
	for _, m := range controller.Class.Methods {
		if m.Name+m.Descriptor != r.Handler || m.Code == nil || m.Code.Err != nil {
			continue
		}
		calls := 0
		for _, ref := range m.Code.Refs {
			if ref.Op != classfile.OpInvokeinterface || ref.Member.Owner != r.Repository {
				continue
			}
			if ref.Member.Name+ref.Member.Descriptor != r.Call {
				return fmt.Errorf("repository descriptor mismatch")
			}
			calls++
		}
		if calls == 1 {
			return nil
		}
	}
	return fmt.Errorf("expected one exact repository invocation")
}
