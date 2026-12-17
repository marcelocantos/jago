// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jpa

import (
	"fmt"
	"log"
	"maps"
	"net/http"
	"slices"
	"sync/atomic"

	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/jdbc"
	"github.com/marcelocantos/jago/rt/tx"
	"github.com/marcelocantos/jago/rt/web"
)

// The generator resolves physical and JSON names independently. The
// first column is the integer identifier. Other slots are nullable scalars.
type Column struct{ Property, SQL, JSON, Type string }
type Entity struct {
	ClassName, Table, Alias string
	Columns                 []Column
	TransientFlag           string
}
type Relation struct {
	Role, Table, Alias, OwnerKey, ElementKey string
	Batch                                    int
	Lazy                                     bool
	Child                                    Entity
	JSON, Count, Sort                        string
}
type Failure struct {
	Status              int
	TypeKey, MessageKey string
}
type Service struct {
	ClassName, Method string
	Lookups, Accesses []int
	MissingStatus     int
}

type Param struct {
	Name, Type     string
	Required, Path bool
	// DefaultValue is the annotation's defaultValue; nil without one.
	DefaultValue *string
}

// PageView renders one page of a repository's findAll (the witness's
// PageView). Dispatch calls the repository with PageRequest.of(max(page,
// 1) - 1, Size). A page number below one or beyond the last page (at least
// one) redirects to Redirect; otherwise Model adds the page number, the
// total pages, the total elements and the content as Current, Total,
// Items and List, and View renders them.
type PageView struct {
	Dispatch, Model                   string
	Size                              int32
	Current, Total, Items, List, View string
	Redirect                          string
}

type XMLField struct {
	Name, Property, Getter string
	Children               []XMLField
}

type XML struct {
	Root  string
	Items XMLField
	First bool
}

type Effects struct {
	Locale   string
	Caffeine bool
	Roots    []string
}

// GraphAttr is a scalar column or, with Join, an optional many-to-one
// whose target columns Hibernate selects in the attribute's position.
type GraphAttr struct {
	Property, Column, Type string
	Join                   *GraphNode
}

// GraphPlural is an eager one-to-many collection keyed by Key on the
// element table and ordered by the element column Order.
type GraphPlural struct {
	Property, Key, Order string
	Batch                int
	Element              GraphNode
}

type GraphNode struct {
	ClassName, Table, Alias, ID string
	Attrs                       []GraphAttr
	Plural                      *GraphPlural
}

// Graph is a model attribute loaded by identifier through a controller's
// model factory. A missing row raises an unhandled exception.
// With Reload, the handler loads the entity again and the view renders
// that load, over the whole graph.
type Graph struct {
	Model, Param, Factory, Repository, Call string
	Root                                    GraphNode
	Reload                                  bool
}

type Route struct {
	ErrorView                                   *View
	View                                        *View
	ErrorViews                                  map[string]*View
	Graph                                       *Graph
	XML                                         *XML
	Effects                                     Effects
	Path, Controller, Handler, Repository, Call string
	Kind, Response                              string
	Params                                      []Param
	Service                                     *Service
	Predicate, Order                            string
	Descending                                  bool
	Wrapper, WrapperType, WrapperGetter         string
	JSONOnly                                    bool
	Size, Inside                                bool
	Failure                                     *Failure
	Cache                                       string
	Root                                        Entity
	Relation                                    *Relation
	PageView                                    *PageView
}

// Read is one fully selected repository method and its handler projection.
// SQL is supplied by the generator. Only values enter from the request.
type Read struct {
	Profile    string
	Hibernate6 bool
	// JSONEscapes is the witnessed Jackson string escape table.
	JSONEscapes map[string]string
	// JVMDefaults are the reference JVM's default locale, zone and charset,
	// under which the witness measured and the oracle recorded.
	JVMDefaults map[string]string
	Route
	Query, NullQuery, One, Many, CountQuery string
}

type object map[string]any
type row struct {
	value    object
	children []object // nil until initialized, non-nil even for an empty set
}

func decode(rs *jdbc.ResultSet, e Entity, offset int32) (int32, object) {
	id := rs.GetInt(offset)
	value := object{e.Columns[0].JSON: id}
	if e.TransientFlag != "" {
		value[e.TransientFlag] = false
	}
	for i, c := range e.Columns[1:] {
		index := offset + 1 + int32(i)
		var scalar any
		switch c.Type {
		case "java.lang.String":
			scalar = rs.GetString(index)
		case "java.lang.Integer":
			scalar = rs.GetInt(index)
		case "java.lang.Long":
			scalar = rs.GetLong(index)
		case "java.lang.Boolean":
			scalar = rs.GetBoolean(index)
		default:
			panic("unresolved column type")
		}
		if rs.WasNull() {
			value[c.JSON] = nil
		} else {
			value[c.JSON] = scalar
		}
	}
	return id, value
}

type repository struct {
	media []web.MediaType
	Read
	db *jdbc.Template
	tm *tx.Manager
	// SimpleKey.EMPTY. Only detached immutable values escape.
	cached *atomic.Pointer[[]object]
	json   *jsonStrings
	// deferSort leaves a sorted getter's set unsorted: a view sorts it
	// when it reads it, as the getter does.
	deferSort bool
}

type session struct {
	repo     *repository
	th       *java.Thread
	status   *tx.Status
	roots    map[int32]*row
	children map[int32]object
}

type noSuchElement struct{}

type lazyInitializationException struct {
	role string
	key  int32
}

func (e lazyInitializationException) Error() string {
	return fmt.Sprintf("Cannot lazily initialize collection of role '%s' with key '%d' (no session)", e.role, e.key)
}

// load is shared by eager and lazy initialization. A detached initialized
// collection remains readable. An uninitialized one cannot acquire a new
// connection after its transaction has closed.
func (s *session) load(ids []int32) {
	r := s.repo
	link := r.Relation
	if len(ids) == 1 && s.roots[ids[0]].children != nil {
		return
	}
	if s.status.IsCompleted() {
		panic(lazyInitializationException{link.Role, ids[0]})
	}
	for _, id := range ids {
		s.roots[id].children = []object{}
	}
	query := r.Many
	if len(ids) == 1 {
		query = r.One
	}
	r.db.QueryHandleSetter(s.th, query, func(_ *java.Thread, ps *jdbc.PreparedStatement) {
		if len(ids) == 1 {
			ps.SetInt(1, ids[0])
		} else {
			ps.SetIntArray(1, ids)
		}
	}, func(_ *java.Thread, rs *jdbc.ResultSet) {
		owner := s.roots[rs.GetInt(1)]
		id := rs.GetInt(2)
		child := s.children[id]
		if child == nil {
			_, child = decode(rs, link.Child, 2)
			s.children[id] = child
		}
		owner.children = append(owner.children, child)
	})
}

// A service invocation has one persistence context. Resolve all lookups
// before projecting any collection, including when the same ID occurs twice.
func (s *session) sequence(args []any) int32 {
	r := s.repo
	ids := make([]int32, len(r.Service.Lookups))
	for i, index := range r.Service.Lookups {
		ids[i] = args[index].(int32)
		id := ids[i]
		if s.roots[id] == nil {
			r.db.QueryHandleSetter(s.th, r.Query, func(_ *java.Thread, ps *jdbc.PreparedStatement) { ps.SetInt(1, id) }, func(_ *java.Thread, rs *jdbc.ResultSet) {
				key, value := decode(rs, r.Root, 1)
				s.roots[key] = &row{value: value}
			})
			if _, found := s.roots[id]; !found {
				panic(noSuchElement{})
			}
		}
	}
	var total int32
	for _, local := range r.Service.Accesses {
		id := ids[local]
		s.load([]int32{id})
		total += int32(len(s.roots[id].children))
	}
	return total
}

func (r *repository) execute(th *java.Thread, args []any, page pageRequest) any {
	if r.cached != nil {
		if hit := r.cached.Load(); hit != nil {
			return *hit
		}
	}
	def := tx.NewDefinition()
	def.SetReadOnly(true)
	status := r.tm.GetTransaction(th, def)
	defer func() {
		if !status.IsCompleted() {
			r.tm.Rollback(th, status)
		}
	}()
	s := session{r, th, status, map[int32]*row{}, map[int32]object{}}
	if r.Service != nil && len(r.Service.Lookups) > 0 {
		total := s.sequence(args)
		r.tm.Commit(th, status)
		return total
	}
	var id int32
	sql := r.Query
	var bind jdbc.PreparedStatementSetter
	switch r.Kind {
	case "page":
		bind = func(_ *java.Thread, ps *jdbc.PreparedStatement) {
			ps.SetInt(1, page.offset())
			ps.SetInt(2, page.size)
		}
	case "id":
		id = args[0].(int32)
		bind = func(_ *java.Thread, ps *jdbc.PreparedStatement) { ps.SetInt(1, id) }
	case "jpql":
		bind = func(_ *java.Thread, ps *jdbc.PreparedStatement) { ps.SetString(1, args[0].(string)) }
	case "derived":
		if args[0] == nil {
			sql = r.NullQuery
		} else {
			bind = func(_ *java.Thread, ps *jdbc.PreparedStatement) {
				switch value := args[0].(type) {
				case string:
					ps.SetString(1, value)
				case int32:
					ps.SetInt(1, value)
				case int64:
					ps.SetLong(1, value)
				case bool:
					ps.SetBoolean(1, value)
				default:
					panic("unresolved predicate type")
				}
			}
		}
	}
	var keys []int32
	values := []object{}
	r.db.QueryHandleSetter(th, sql, bind, func(_ *java.Thread, rs *jdbc.ResultSet) {
		key, value := decode(rs, r.Root, 1)
		s.roots[key] = &row{value: value}
		keys = append(keys, key)
		values = append(values, value)
	})
	link := r.Relation
	if link != nil && !link.Lazy {
		for batch := range EagerBatches(keys, link.Batch) {
			s.load(batch)
		}
	}
	var total int64
	if r.Kind == "page" {
		total = int64(page.offset()) + int64(len(values))
		if page.needsCount(len(values)) {
			r.db.QueryHandleSetter(th, r.CountQuery, nil, func(_ *java.Thread, rs *jdbc.ResultSet) { total = rs.GetLong(1) })
		}
	}
	// With a read-only controller the repository participates in its
	// enclosing REQUIRED transaction. Otherwise it detaches on return.
	if !r.Inside {
		r.tm.Commit(th, status)
	}
	if r.Size {
		if len(keys) == 0 {
			panic("java.util.NoSuchElementException")
		}
		s.load(keys)
	}
	if r.Inside {
		r.tm.Commit(th, status)
	}
	if r.Size {
		return len(s.roots[id].children)
	}
	if link != nil && !link.Lazy {
		for _, record := range s.roots {
			if link.Count != "" {
				record.value[link.Count] = len(record.children)
			}
			if link.JSON != "" {
				if !r.deferSort {
					slices.SortStableFunc(record.children, func(a, b object) int {
						return int(java.StringCompareTo(a[link.Sort].(string), b[link.Sort].(string)))
					})
				}
				record.value[link.JSON] = record.children
			}
		}
	}
	if r.Kind == "page" {
		return page.response(values, total)
	}
	if r.Kind == "id" {
		if len(values) == 0 {
			return nil
		}
		return values[0]
	}
	if r.cached != nil {
		r.cached.Store(&values)
	}
	return values
}

func respond(w http.ResponseWriter, status int, result any, js *jsonStrings) {
	if result == nil {
		w.WriteHeader(status)
		return
	}
	body := js.appendValue(nil, result)
	if w.Header().Get("Content-Type") == "" {
		w.Header().Set("Content-Type", "application/json")
	}
	w.WriteHeader(status)
	if _, err := w.Write(body); err != nil {
		log.Print(err)
	}
}

var converters = map[string]*web.Converter{
	"java.lang.String": web.String, "java.lang.Integer": web.IntBox,
	"java.lang.Long": web.LongBox, "java.lang.Boolean": web.BoolBox, "int": web.Int,
}

func (r *repository) serve(w http.ResponseWriter, c *web.Ctx) {
	if r.Effects.Locale != "" && !changeLocale(c, r.Effects.Locale) {
		_, response := c.Servlet()
		response.SendError(http.StatusInternalServerError, "")
		return
	}
	errorView := r.ErrorView
	if r.View != nil && r.View.Status != 0 {
		errorView = r.View
	}
	if errorView != nil {
		c.ErrorHTML = func(status int) (string, string, bool) {
			if status != errorView.Status {
				return "", "", false
			}
			body, language := errorView.content(c, nil)
			return body, language, true
		}
	}
	if r.View != nil {
		if r.View.Status != 0 {
			_, response := c.Servlet()
			response.SendError(int32(r.View.Status), "")
			return
		}
		r.View.render(w, c, nil)
		return
	}
	// Let MVC handle binding exceptions before entering a transaction.
	args := make([]any, len(r.Params))
	for i, p := range r.Params {
		param := web.Param{Name: p.Name, Type: p.Type, Required: p.Required}
		conv := converters[p.Type]
		var arg any
		if p.Path {
			arg = web.PathVariable(c, &param, conv)
		} else {
			arg = web.RequestParam(c, &param, conv)
		}
		switch v := arg.(type) {
		case *int32:
			arg = *v
		case *int64:
			arg = *v
		case *bool:
			arg = *v
		}
		args[i] = arg
	}
	req := c.Request
	var value any
	success := false
	func() {
		defer func() {
			if problem := recover(); problem != nil {
				if _, ok := problem.(noSuchElement); ok && r.Service != nil && r.Service.MissingStatus != 0 {
					respond(w, r.Service.MissingStatus, nil, nil)
					return
				}
				if ex, ok := problem.(lazyInitializationException); ok && r.Failure != nil {
					f := r.Failure
					message := ex.Error()
					if r.Hibernate6 {
						message = "failed to lazily initialize a collection of role: " + ex.role + ": could not initialize proxy - no Session"
					}
					media := c.SelectResponseMedia([]web.MediaType{web.MediaJSON, web.MediaJSONPlus})
					w.Header().Set("Content-Type", media.String())
					respond(w, f.Status, object{f.TypeKey: "org.hibernate.LazyInitializationException", f.MessageKey: message}, r.json)
					return
				}
				log.Printf("%s.%s: %T", r.Repository, r.Call, problem)
				_, response := c.Servlet()
				response.SendError(http.StatusInternalServerError, "")
			}
		}()
		var page pageRequest
		if r.Kind == "page" {
			page = pageRequest{args[0].(int32), args[1].(int32)}
			if !page.valid() {
				_, response := c.Servlet()
				response.SendError(http.StatusInternalServerError, "")
				return
			}
		}
		value = r.execute(java.NewThread(req.Context(), req.Method+" "+req.URL.Path), args, page)
		success = true
	}()
	if !success {
		return
	}
	if r.Response == "of" && value == nil {
		respond(w, http.StatusNotFound, nil, nil)
		return
	}
	if value != nil {
		media := c.SelectResponseMedia(r.media)
		w.Header().Set("Content-Type", media.String())
		if r.XML != nil && isXML(media) {
			writeXML(w, r.XML, value.([]object))
			return
		}
	}
	if r.Wrapper != "" {
		value = object{r.Wrapper: value}
	}
	respond(w, 200, value, r.json)
}

type handler func(http.ResponseWriter, *web.Ctx)

// registerReads installs only fully resolved reads. Calls of the same no-argument
// repository method share one cache across its HTTP handlers.
func registerReads(register func(string, string, []string, handler) error, db *jdbc.Template, tm *tx.Manager, reads []Read) error {
	caches := map[string]*atomic.Pointer[[]object]{}
	pageCaches := map[string]*pageCache{}
	for _, read := range reads {
		for _, view := range append([]*View{read.View, read.ErrorView}, slices.Collect(maps.Values(read.ErrorViews))...) {
			if view != nil {
				view.compile()
			}
		}
		if read.PageView != nil {
			p := &pageView{repository: &repository{Read: read, db: db, tm: tm, deferSort: true}, pages: pageCaches[read.Cache]}
			if read.Cache != "" && p.pages == nil {
				p.pages = &pageCache{pages: map[int32]object{}}
				pageCaches[read.Cache] = p.pages
			}
			if err := register(read.Path, read.Handler, nil, p.serve); err != nil {
				return err
			}
			continue
		}
		if read.Graph != nil {
			g := &graphRead{Read: read, db: db, tm: tm}
			if err := register(read.Path, read.Handler, nil, g.serve); err != nil {
				return err
			}
			continue
		}
		js, err := newJSONStrings(read.JSONEscapes)
		if err != nil {
			return err
		}
		repo := &repository{Read: read, db: db, tm: tm, media: []web.MediaType{web.MediaJSON, web.MediaJSONPlus}, json: js}
		if read.XML != nil {
			if read.XML.First {
				repo.media = slices.Concat(xmlMedia, repo.media)
			} else {
				repo.media = slices.Concat(repo.media, xmlMedia)
			}
		}
		if read.Cache != "" {
			if caches[read.Cache] == nil {
				caches[read.Cache] = new(atomic.Pointer[[]object])
			}
			repo.cached = caches[read.Cache]
		}
		var produces []string
		if read.JSONOnly {
			produces = []string{"application/json"}
		}
		if err := register(read.Path, read.Handler, produces, repo.serve); err != nil {
			return err
		}
	}
	return nil
}
