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
	"github.com/marcelocantos/jago/internal/jpawrite"
	"github.com/marcelocantos/jago/internal/spring"
	"github.com/marcelocantos/jago/rt/jpa"
)

type Witness struct {
	Schema      int
	Profile     string
	Dialect     string
	ServerMajor int
	Libraries   []string
	OpenInView  bool
	Tables      map[string]string
	SHA256      string
	Routes      map[string]jpa.Route
	Denied      map[string]string
	// JSONEscapes is what the app's Jackson mapper writes for every
	// character it does not write as itself.
	JSONEscapes map[string]string
	// JVMDefaults are the witness JVM's default locale, zone and charset.
	JVMDefaults map[string]string
	// Writes and WriteDenied are the write lane's section (🎯T29.4,
	// internal/jpawrite), keyed by HTTP method and path. A witness from
	// before that lane has neither and credits no write.
	Writes      map[string]json.RawMessage
	WriteDenied map[string]string
}

type Model struct {
	Profile string
	Reads   map[string]jpa.Read
	Denied  map[string]string
	// Writes and WriteDenied are keyed by "METHOD /path".
	Writes      map[string]jpa.Write
	WriteDenied map[string]string
	Digest      string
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
	// An old witness can match the jar while omitting newly required
	// discovery of controller callbacks, configuration and serialization.
	if w.Schema != 2 {
		return nil, fmt.Errorf("unsupported JPA witness schema %d: regenerate the witness with this compiler", w.Schema)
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
	if w.Dialect != "org.hibernate.dialect.PostgreSQLDialect" || w.ServerMajor != 16 || (w.OpenInView && len(w.Routes)+len(w.Writes) > 0) {
		return nil, fmt.Errorf("unsupported witnessed JPA configuration")
	}
	for _, lib := range libs {
		if !slices.Contains(app.Jars, lib) || !slices.Contains(w.Libraries, strings.TrimSuffix(lib, ".jar")) {
			return nil, fmt.Errorf("unmeasured JPA provider combination, missing %s", lib)
		}
	}
	if w.JVMDefaults["locale"] == "" || w.JVMDefaults["zone"] == "" || w.JVMDefaults["charset"] == "" || len(w.JVMDefaults) != 3 {
		return nil, fmt.Errorf("unrecorded JVM defaults: regenerate the witness with this compiler")
	}
	if err := jpa.CheckJSONEscapes(w.JSONEscapes); err != nil {
		return nil, err
	}
	model := &Model{Profile: w.Profile, Reads: map[string]jpa.Read{}, Denied: w.Denied, Digest: fmt.Sprintf("%x", sha256.Sum256(data))}
	caches := map[string]string{}
	ops := (&spring.Index{App: app}).Operations()
	for path, r := range w.Routes {
		repositoryRead := r.View == nil || r.PageView != nil
		if repositoryRead && w.Tables[strings.ReplaceAll(r.Root.ClassName, "/", ".")] != r.Root.Table {
			return nil, fmt.Errorf("%s: root table differs from the repository model", path)
		}
		if repositoryRead && (app.Classes[r.Root.ClassName] == nil || r.Relation != nil && app.Classes[r.Relation.Child.ClassName] == nil) {
			return nil, fmt.Errorf("%s: missing witnessed entity", path)
		}
		if g := r.Graph; g != nil {
			if w.Tables[strings.ReplaceAll(g.Root.ClassName, "/", ".")] != g.Root.Table {
				return nil, fmt.Errorf("%s: root table differs from the repository model", path)
			}
			var missing func(n *jpa.GraphNode) bool
			missing = func(n *jpa.GraphNode) bool {
				if app.Classes[n.ClassName] == nil {
					return true
				}
				for _, a := range n.Attrs {
					if a.Join != nil && missing(a.Join) {
						return true
					}
				}
				return n.Plural != nil && missing(&n.Plural.Element)
			}
			if missing(&g.Root) {
				return nil, fmt.Errorf("%s: missing witnessed entity", path)
			}
		}
		if err := match(app, ops, r); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		if _, denied := w.Denied[path]; denied || path != r.Path {
			return nil, fmt.Errorf("conflicting witness for %s", path)
		}
		for _, site := range r.Effects.Roots {
			cls, member, ok := strings.Cut(site, "#")
			if !ok || app.Classes[cls] == nil {
				return nil, fmt.Errorf("invalid witnessed extension %q", site)
			}
			found := false
			for _, method := range app.Classes[cls].Class.Methods {
				if method.Name+method.Descriptor == member {
					found = true
					break
				}
			}
			if !found {
				return nil, fmt.Errorf("missing witnessed extension %q", site)
			}
		}
		if r.Cache != "" {
			// SimpleKeyGenerator keys a call without arguments by
			// SimpleKey.EMPTY and a page view's by its PageRequest. Two
			// methods may share a cache only under keys that never meet.
			key, space := r.Repository+"."+r.Call, r.Cache+" EMPTY"
			if r.PageView != nil {
				space = r.Cache + " PageRequest"
			}
			if prior, ok := caches[space]; ok && prior != key {
				return nil, fmt.Errorf("unsupported cache key collision on %s", r.Cache)
			}
			caches[space] = key
		}
		read, err := resolve(r)
		if err != nil {
			model.Denied[path] = err.Error()
			continue
		}
		read.Hibernate6 = legacy
		read.JSONEscapes = w.JSONEscapes
		read.JVMDefaults = w.JVMDefaults
		read.Profile = w.Profile
		model.Reads[path] = read
	}
	model.WriteDenied = map[string]string{}
	for key, reason := range w.WriteDenied {
		model.WriteDenied[key] = reason
	}
	writes, err := jpawrite.Resolve(app, w.Writes, model.WriteDenied, legacy)
	if err != nil {
		return nil, err
	}
	for key, write := range writes {
		write.JSONEscapes, write.JVMDefaults, write.Profile = w.JSONEscapes, w.JVMDefaults, w.Profile
		writes[key] = write
	}
	model.Writes = writes
	return model, nil
}

const pageCall = "findAll(Lorg/springframework/data/domain/Pageable;)Lorg/springframework/data/domain/Page;"

var variableName = regexp.MustCompile("^[a-zA-Z_][a-zA-Z0-9_]*$")

func routePath(r jpa.Route) bool {
	path := r.Path
	for _, p := range r.Params {
		if !p.Path {
			continue
		}
		token := "{" + p.Name + "}"
		if !p.Required || !variableName.MatchString(p.Name) || strings.Count(path, token) != 1 || !slices.Contains(strings.Split(path, "/"), token) {
			return false
		}
		path = strings.Replace(path, token, "x", 1)
	}
	return fixedPath.MatchString(path) && path != "/_jago/ready"
}

// fixedPath admits literal segments only. A dot is literal to Spring's
// PathPattern (suffix matching is gone since Spring 6), so a segment may
// hold dots between word characters; "." and ".." never pass, because
// Tomcat normalises them away before Spring sees the path.
var fixedPath = regexp.MustCompile(`^(/[a-zA-Z0-9_-]+(\.[a-zA-Z0-9_-]+)*)+$`)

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
		if (i == 0 && c.Type != "java.lang.Integer") || (c.Type != "java.lang.Integer" && c.Type != "java.lang.Long" && c.Type != "java.lang.Boolean" && c.Type != "java.lang.String") {
			return nil, fmt.Errorf("unsupported scalar type %q", c.Type)
		}
		seen[c.JSON] = true
		if i > 0 {
			cols = append(cols, c.SQL)
		}
	}
	return cols, nil
}

// validateView admits value slots only for the given model paths, each
// with a measured escape table.
func validateView(view *jpa.View, values map[string]bool) error {
	if len(view.Parts) == 0 || view.Messages["en"] == nil || view.Messages[""] == nil || view.Messages["*"] == nil {
		return fmt.Errorf("missing view parts or message bundle")
	}
	if err := validateEscapes(view); err != nil {
		return err
	}
	for _, part := range view.Parts {
		if part.Kind != "value" && part.Escape != "" {
			return fmt.Errorf("unexpected escape on %s", part.Kind)
		}
		switch part.Kind {
		case "value":
			if !values[part.Value] || view.Escapes[part.Escape] == nil {
				return fmt.Errorf("unresolved view value %s", part.Value)
			}
		case "text", "link":
		case "message":
			for _, bundle := range view.Messages {
				if _, ok := bundle[part.Value]; !ok {
					return fmt.Errorf("missing message %s", part.Value)
				}
			}
		default:
			return fmt.Errorf("unknown view part %s", part.Kind)
		}
	}
	return nil
}

func resolve(r jpa.Route) (jpa.Read, error) {
	var empty jpa.Read
	if r.ErrorView != nil {
		if r.View != nil || r.ErrorView.Status != 406 || r.Effects.Locale == "" || len(r.Params) != 0 {
			return empty, fmt.Errorf("invalid error view")
		}
		if err := validateView(r.ErrorView, nil); err != nil {
			return empty, err
		}
	}
	if r.Graph != nil {
		return resolveGraph(r)
	}
	if r.PageView != nil {
		if err := validatePageView(r); err != nil {
			return empty, err
		}
	} else if r.View != nil {
		if r.Kind != "view" || len(r.ErrorViews) != 0 || (r.View.Status != 0 && r.View.Status != 500) || (r.Path != "/" && !routePath(r)) || len(r.Params) > 0 || r.Call != "" || r.Repository != "" || r.Service != nil || r.Cache != "" || r.XML != nil || r.Effects.Locale == "" {
			return empty, fmt.Errorf("invalid static view plan")
		}
		return jpa.Read{Route: r}, validateView(r.View, nil)
	}
	if !routePath(r) || r.Controller == "" || r.Handler == "" || r.Repository == "" || r.Call == "" {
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
	if r.Kind != "all" && (r.Cache != "" && r.PageView == nil || len(r.Params) == 0) {
		return empty, fmt.Errorf("need one uncached argument")
	}
	seen := map[string]bool{"": true}
	for _, p := range r.Params {
		if seen[p.Name] {
			return empty, fmt.Errorf("missing or repeated binding %q", p.Name)
		}
		seen[p.Name] = true
	}
	if r.Effects.Caffeine && r.Cache == "" {
		return empty, fmt.Errorf("unbound Caffeine manager")
	}
	if r.XML != nil && (r.Wrapper == "" || r.JSONOnly || r.XML.Items.Property != r.Wrapper || !variableName.MatchString(r.XML.Root)) {
		return empty, fmt.Errorf("unsupported XML response")
	}
	if r.Wrapper != "" {
		if r.Kind != "all" || r.WrapperType == "" || r.WrapperGetter == "" {
			return empty, fmt.Errorf("incomplete wrapper")
		}
	} else if r.WrapperType != "" || r.WrapperGetter != "" {
		return empty, fmt.Errorf("unexpected wrapper mapping")
	}
	if r.Response != "" && (r.Wrapper != "" || r.Size || !(r.Response == "of" && r.Kind == "id" || r.Response == "ok" && (r.Kind == "derived" || r.Kind == "jpql" || r.Kind == "all"))) {
		return empty, fmt.Errorf("unsupported ResponseEntity adaptation")
	}
	multi := false
	if svc := r.Service; svc != nil {
		multi = len(svc.Lookups) > 0
		if svc.ClassName == "" || svc.Method == "" || (multi != (len(svc.Accesses) > 0)) {
			return empty, fmt.Errorf("invalid service delegation")
		}
		if multi {
			if r.Response != "" || svc.MissingStatus < 400 || svc.MissingStatus >= 500 || len(svc.Lookups) < 2 || r.Kind != "id" || r.Size || !r.Inside || r.Relation == nil || !r.Relation.Lazy || r.Relation.Batch != 1 {
				return empty, fmt.Errorf("unsupported service sequence")
			}
			for _, index := range svc.Lookups {
				if index < 0 || index >= len(r.Params) {
					return empty, fmt.Errorf("invalid lookup argument")
				}
			}
			for _, index := range svc.Accesses {
				if index < 0 || index >= len(svc.Lookups) {
					return empty, fmt.Errorf("invalid lazy owner")
				}
			}
		}
	}
	switch r.Kind {
	case "all":
		if len(r.Params) != 0 || (r.Call != "findAll()Ljava/util/List;" && r.Call != "findAll()Ljava/util/Collection;") {
			return empty, fmt.Errorf("unsupported findAll overload")
		}
	case "page":
		if r.PageView == nil && (len(r.Params) != 2 || !r.Params[0].Required || !r.Params[1].Required || r.Params[0].Type != "int" || r.Params[1].Type != "int" || r.Relation != nil && !r.Relation.Lazy) || r.Call != pageCall || r.Wrapper != "" {
			return empty, fmt.Errorf("unsupported paginated findAll")
		}
		out.Query += " offset ? rows fetch first ? rows only"
		out.CountQuery = "select count(" + alias + m.RootID + ") from " + m.Root + " " + m.RootAlias + "1_0"
	case "id":
		if (!multi && len(r.Params) != 1) || slices.ContainsFunc(r.Params, func(p jpa.Param) bool { return p.Type != "java.lang.Integer" || !p.Required }) || r.Call != "findById(Ljava/lang/Object;)Ljava/util/Optional;" || r.Wrapper != "" || r.Relation != nil && !r.Relation.Lazy {
			return empty, fmt.Errorf("unsupported identifier loader")
		}
		out.Query += " where " + alias + m.RootID + "=?"
	case "derived", "jpql":
		if len(r.Params) != 1 {
			return empty, fmt.Errorf("unsupported scalar binding")
		}
		if r.Kind == "jpql" && (!r.Params[0].Required || !strings.HasSuffix(r.Call, "(Ljava/lang/String;)Ljava/util/List;")) {
			return empty, fmt.Errorf("unsupported declared query signature")
		}
		desc := "(L" + strings.ReplaceAll(r.Params[0].Type, ".", "/") + ";)"
		if !strings.HasSuffix(r.Call, desc+"Ljava/util/List;") && !strings.HasSuffix(r.Call, desc+"Ljava/util/Collection;") {
			return empty, fmt.Errorf("unsupported derived signature")
		}
		scalar := func(property string) string {
			for _, c := range r.Root.Columns {
				if c.Property == property && (property != r.Predicate || c.Type == r.Params[0].Type) {
					return alias + c.SQL
				}
			}
			return ""
		}
		where := scalar(r.Predicate)
		if where == "" || r.Root.Columns[0].Property == r.Predicate {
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
			if r.JSONOnly != slices.Equal(op.Produces, []string{"application/json"}) || (!r.JSONOnly && len(op.Produces) > 0) {
				return fmt.Errorf("response media mismatch")
			}
			if op.Class != r.Controller || op.Method != r.Handler || op.Body == (r.View != nil) {
				return fmt.Errorf("handler mismatch")
			}
			count++
		}
	}
	if count != 1 {
		return fmt.Errorf("expected one mapped GET")
	}
	controller, repo := app.Classes[r.Controller], app.Classes[r.Repository]
	if g := r.Graph; g != nil {
		repo = app.Classes[g.Repository]
		if controller == nil || repo == nil || repo.Class.Access&classfile.AccInterface == 0 {
			return fmt.Errorf("missing controller or repository")
		}
	} else if r.View != nil && r.PageView == nil && controller != nil {
		return nil
	}
	if controller == nil || repo == nil || repo.Class.Access&classfile.AccInterface == 0 {
		return fmt.Errorf("missing controller or repository")
	}
	exact := func(class, method, owner, call string, opcode byte, want int) bool {
		target := app.Classes[class]
		if target == nil {
			return false
		}
		for _, m := range target.Class.Methods {
			if m.Name+m.Descriptor != method || m.Code == nil || m.Code.Err != nil {
				continue
			}
			calls := 0
			for _, ref := range m.Code.Refs {
				if ref.Op != opcode || ref.Member.Owner != owner {
					continue
				}
				if ref.Member.Name+ref.Member.Descriptor != call {
					return false
				}
				calls++
			}
			return calls == want
		}
		return false
	}
	if r.Response != "" {
		method := "of(Ljava/util/Optional;)Lorg/springframework/http/ResponseEntity;"
		if r.Response == "ok" {
			method = "ok(Ljava/lang/Object;)Lorg/springframework/http/ResponseEntity;"
		}
		if !exact(r.Controller, r.Handler, "org/springframework/http/ResponseEntity", method, classfile.OpInvokestatic, 1) {
			return fmt.Errorf("response invocation mismatch")
		}
	}
	if g := r.Graph; g != nil {
		if !exact(r.Controller, g.Factory, g.Repository, g.Call, classfile.OpInvokeinterface, 1) {
			return fmt.Errorf("model factory invocation mismatch")
		}
		return nil
	}
	caller, dispatch, want := r.Controller, r.Handler, 1
	if pv := r.PageView; pv != nil {
		// The handler calls the private method that calls the repository,
		// and the one that fills the model, once each.
		var own []string
		for _, m := range controller.Class.Methods {
			if m.Name+m.Descriptor != r.Handler || m.Code == nil || m.Code.Err != nil {
				continue
			}
			for _, ref := range m.Code.Refs {
				if ref.Op == classfile.OpInvokevirtual && ref.Member.Owner == r.Controller {
					own = append(own, ref.Member.Name+ref.Member.Descriptor)
				}
			}
		}
		if !slices.Equal(own, []string{pv.Dispatch, pv.Model}) {
			return fmt.Errorf("page dispatch mismatch")
		}
		dispatch = pv.Dispatch
	}
	if svc := r.Service; svc != nil {
		if !exact(caller, dispatch, svc.ClassName, svc.Method, classfile.OpInvokevirtual, 1) {
			return fmt.Errorf("service invocation mismatch")
		}
		caller, dispatch, want = svc.ClassName, svc.Method, max(1, len(svc.Lookups))
	}
	if !exact(caller, dispatch, r.Repository, r.Call, classfile.OpInvokeinterface, want) {
		return fmt.Errorf("repository invocation mismatch")
	}
	return nil
}
