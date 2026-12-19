// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jpa

import (
	"fmt"
	"log"
	"net/http"
	"slices"

	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/jdbc"
	"github.com/marcelocantos/jago/rt/tx"
	"github.com/marcelocantos/jago/rt/web"
)

// The write lane (🎯T29.4, docs/design/jpa-write.md). A witnessed
// service method is a straight-line program over one Spring Data
// repository and its entity; the runtime reproduces Spring Data JPA 4.2's
// SimpleJpaRepository and Hibernate 7.4's persistence context for it:
//
//   - save on an entity without an identifier persists it, and an IDENTITY
//     key makes Hibernate insert at once, reading the key back through
//     pgjdbc's getGeneratedKeys (RETURNING *);
//   - save on a managed instance returns it, unless it was removed:
//     Spring Data save then merges that instance, and Hibernate throws
//     ObjectDeletedException;
//   - save on a detached state merges it: the managed copy, or a load by
//     identifier; a managed copy that was removed is stale
//     (StaleObjectStateException); a row that is absent is loaded a
//     second time (the transient check's snapshot) and the merge fails
//     as stale;
//   - findById returns the managed instance without a statement;
//   - delete and deleteById follow SimpleJpaRepository: nothing for a new
//     entity or an absent row, remove for a managed one;
//   - at commit the flush updates every managed, dirty, not removed
//     entity in the order it entered the context, with all columns, and
//     then deletes in the order of removal;
//   - a mutation that fails on a UNIQUE constraint is executed once more
//     with the same binds (AbstractMutationExecutor.performNonBatchedMutation)
//     before the first failure propagates; the identity insert is not;
//   - any failure rolls the transaction back and answers with the status
//     of the controller's handler for it.

// WriteValue is what a set step assigns: argument Index, or property
// Property of local Index.
type WriteValue struct {
	Kind, Property string
	Index          int
}

// WriteStep is one step of a witnessed service program. Op is new,
// find, set, save, delete or deleteById; Local is the entity local it
// acts on, Arg the argument it reads, Result the local it defines.
type WriteStep struct {
	Op, Property       string
	Local, Arg, Result int
	Value              *WriteValue
}

type WriteProgram struct {
	Steps  []WriteStep
	Result int
}

// Mutations are Hibernate's own static statements for the entity, as the
// witness found them; the compiler checks its derivation against them.
type Mutations struct{ Insert, Update, Delete string }

// Write is one witnessed write handler and its service program. The
// statements are derived by the compiler from the entity's mapping.
type Write struct {
	Profile     string
	JSONEscapes map[string]string
	JVMDefaults map[string]string

	Method, Path, Controller, Handler string
	Service, ServiceMethod            string
	Repository                        string
	Params                            []Param
	Program                           WriteProgram
	// Failures maps missing, integrity and stale to the status of the
	// controller's exception handler for each.
	Failures      map[string]int
	Entity        Entity
	Mutations     Mutations
	ReturnsEntity bool
	// Roots are the exception handler methods the witness accounted for.
	Roots []string

	Select, Insert, Update, Delete string
}

type failure string

const (
	failMissing   failure = "missing"
	failIntegrity failure = "integrity"
	failStale     failure = "stale"
	failDeleted   failure = "deleted"
)

type instance struct {
	values   []any // by Entity.Columns; values[0] is the identifier
	snapshot []any // the state last loaded or written, while managed
	managed  bool
	removed  bool
}

type writeRoute struct {
	Write
	db   *jdbc.Template
	tm   *tx.Manager
	json *jsonStrings
}

type writeContext struct {
	w        *writeRoute
	th       *java.Thread
	byID     map[int32]*instance
	entries  []*instance // managed instances in the order they entered
	removals []*instance
}

func (w *writeRoute) column(property string) int {
	for i, c := range w.Entity.Columns {
		if c.Property == property {
			return i
		}
	}
	panic("unresolved property " + property)
}

// bind sets a value as Hibernate's basic types do: setNull with the
// column's JDBC type for null.
func bind(ps *jdbc.PreparedStatement, index int32, typ string, v any) {
	if v == nil {
		types := map[string]int32{"java.lang.String": jdbc.TypesVarchar, "java.lang.Integer": jdbc.TypesInteger,
			"java.lang.Long": jdbc.TypesBigint, "java.lang.Boolean": jdbc.TypesBoolean}
		ps.SetNull(index, types[typ])
		return
	}
	switch x := v.(type) {
	case string:
		ps.SetString(index, x)
	case int32:
		ps.SetInt(index, x)
	case int64:
		ps.SetLong(index, x)
	case bool:
		ps.SetBoolean(index, x)
	default:
		panic(fmt.Sprintf("unbindable %T", v))
	}
}

// load runs Hibernate's identifier loader.
func (c *writeContext) load(id int32) *instance {
	w := c.w
	var found *instance
	w.db.QueryHandleSetter(c.th, w.Select, func(_ *java.Thread, ps *jdbc.PreparedStatement) { ps.SetInt(1, id) },
		func(_ *java.Thread, rs *jdbc.ResultSet) {
			_, value := decode(rs, w.Entity, 1)
			values := make([]any, len(w.Entity.Columns))
			for i, col := range w.Entity.Columns {
				values[i] = value[col.JSON]
			}
			found = &instance{values: values}
		})
	return found
}

func (c *writeContext) manage(e *instance) {
	e.managed = true
	e.snapshot = slices.Clone(e.values)
	c.byID[e.values[0].(int32)] = e
	c.entries = append(c.entries, e)
}

// find is EntityManager.find: the context first, a removed entity is
// absent, otherwise the loader.
func (c *writeContext) find(id int32) *instance {
	if e, ok := c.byID[id]; ok {
		if e.removed {
			return nil
		}
		return e
	}
	e := c.load(id)
	if e != nil {
		c.manage(e)
	}
	return e
}

// sqlState runs f and returns the SQL state of an SQLException it raises,
// or "" when it completes. Anything else propagates.
func sqlState(f func()) (state string) {
	defer func() {
		if r := recover(); r != nil {
			if sq, ok := java.Caught(r).(jdbc.SQLThrowable); ok {
				state = sq.GetSQLState()
				if state == "" {
					state = "?"
				}
				return
			}
			panic(r)
		}
	}()
	f()
	return ""
}

func integrity(state string) bool { return len(state) == 5 && state[:2] == "23" }

// mutate executes a flush statement. A UNIQUE violation (23505, which
// Hibernate's PostgreSQL delegate classifies as ConstraintKind.UNIQUE) is
// followed by one more execution of the same statement; the first
// failure is the one that propagates.
func (c *writeContext) mutate(sql string, set func(ps *jdbc.PreparedStatement)) {
	c.w.db.ExecuteConnectionCallback(c.th, func(_ *java.Thread, con *jdbc.Connection) any {
		ps := con.PrepareStatement(sql)
		defer ps.Close()
		set(ps)
		state := sqlState(func() { ps.ExecuteUpdate() })
		if state == "23505" {
			sqlState(func() { ps.ExecuteUpdate() })
		}
		if state != "" {
			panic(writeFailure{state})
		}
		return nil
	})
}

type writeFailure struct{ state string }

// persist inserts at once, as an IDENTITY key requires, and reads the
// generated key back. Hibernate 7.4's coordinateInsert takes the static
// insert here: forceIdentifierBinding is generatedOnExecution && id !=
// null, and IDENTITY persist passes a null id. Null columns stay in the
// statement and are bound as null.
func (c *writeContext) persist(e *instance) {
	w := c.w
	cols := w.Entity.Columns
	c.w.db.ExecuteConnectionCallback(c.th, func(_ *java.Thread, con *jdbc.Connection) any {
		ps := con.PrepareStatementKeys(w.Insert, jdbc.ReturnGeneratedKeys)
		defer ps.Close()
		for i, col := range cols[1:] {
			bind(ps, int32(i+1), col.Type, e.values[i+1])
		}
		if state := sqlState(func() { ps.ExecuteUpdate() }); state != "" {
			panic(writeFailure{state})
		}
		rs := ps.GetGeneratedKeys()
		defer rs.Close()
		if !rs.Next() {
			panic("no generated key")
		}
		e.values[0] = rs.GetInt(rs.FindColumn(cols[0].SQL))
		return nil
	})
	c.manage(e)
}

// merge is EntityManager.merge of a state that is not managed.
func (c *writeContext) merge(e *instance) *instance {
	id := e.values[0].(int32)
	target, ok := c.byID[id]
	if ok && target.removed {
		// Hibernate's merge of a detached copy looks the identifier up
		// with a MERGE fetch. A removed instance is absent, isTransient
		// is false, and entityIsDetached throws StaleObjectStateException.
		// Spring maps that to ObjectOptimisticLockingFailureException.
		panic(failStale)
	}
	if !ok {
		target = c.load(id)
		if target == nil {
			// The detached row is gone: isTransient takes a snapshot,
			// which is the same select, and the merge is stale.
			if c.load(id) != nil {
				panic("row appeared during merge")
			}
			panic(failStale)
		}
		c.manage(target)
	}
	copy(target.values[1:], e.values[1:])
	return target
}

// save is SimpleJpaRepository.save.
func (c *writeContext) save(e *instance) *instance {
	if e.values[0] == nil {
		c.persist(e)
		return e
	}
	if e.managed {
		if e.removed {
			// SimpleJpaRepository.save merges a non-new entity.
			// Hibernate's merge of that same removed instance throws
			// ObjectDeletedException; the controller has no handler.
			panic(failDeleted)
		}
		return e
	}
	return c.merge(e)
}

func (c *writeContext) remove(e *instance) {
	if e.removed {
		return
	}
	e.removed = true
	c.removals = append(c.removals, e)
}

// delete is SimpleJpaRepository.delete.
func (c *writeContext) delete(e *instance) {
	if e.values[0] == nil {
		return
	}
	if e.managed {
		c.remove(e)
		return
	}
	existing := c.find(e.values[0].(int32))
	if existing == nil {
		return
	}
	c.remove(c.merge(e))
}

// flush is Hibernate's flush before completion: updates of dirty managed
// entities in context order, then deletes in removal order.
func (c *writeContext) flush() {
	w := c.w
	cols := w.Entity.Columns
	for _, e := range c.entries {
		if e.removed || slices.Equal(e.values, e.snapshot) {
			continue
		}
		c.mutate(w.Update, func(ps *jdbc.PreparedStatement) {
			for i, col := range cols[1:] {
				bind(ps, int32(i+1), col.Type, e.values[i+1])
			}
			ps.SetInt(int32(len(cols)), e.values[0].(int32))
		})
		e.snapshot = slices.Clone(e.values)
	}
	for _, e := range c.removals {
		c.mutate(w.Delete, func(ps *jdbc.PreparedStatement) { ps.SetInt(1, e.values[0].(int32)) })
	}
}

func (c *writeContext) run(args []any) *instance {
	w := c.w
	locals := map[int]*instance{}
	for _, s := range w.Program.Steps {
		switch s.Op {
		case "new":
			locals[s.Local] = &instance{values: make([]any, len(w.Entity.Columns))}
		case "find":
			e := c.find(args[s.Arg].(int32))
			if e == nil {
				panic(failMissing)
			}
			locals[s.Local] = e
		case "set":
			var v any
			if s.Value.Kind == "arg" {
				v = args[s.Value.Index]
			} else {
				v = locals[s.Value.Index].values[w.column(s.Value.Property)]
			}
			locals[s.Local].values[w.column(s.Property)] = v
		case "save":
			locals[s.Result] = c.save(locals[s.Local])
		case "delete":
			c.delete(locals[s.Local])
		case "deleteById":
			if e := c.find(args[s.Arg].(int32)); e != nil {
				c.remove(e)
			}
		default:
			panic("unknown step " + s.Op)
		}
	}
	if w.Program.Result < 0 {
		return nil
	}
	return locals[w.Program.Result]
}

// execute runs the service method in its read-write REQUIRED transaction.
// The returned failure is "" on commit.
func (w *writeRoute) execute(th *java.Thread, args []any) (result *instance, failed failure) {
	status := w.tm.GetTransaction(th, tx.NewDefinition())
	defer func() {
		if r := recover(); r != nil {
			if !status.IsCompleted() {
				w.tm.Rollback(th, status)
			}
			switch v := r.(type) {
			case failure:
				failed = v
			case writeFailure:
				if !integrity(v.state) {
					panic(fmt.Sprintf("SQL state %s", v.state))
				}
				failed = failIntegrity
			default:
				panic(r)
			}
		}
	}()
	c := &writeContext{w: w, th: th, byID: map[int32]*instance{}}
	result = c.run(args)
	c.flush()
	w.tm.Commit(th, status)
	return result, ""
}

func (w *writeRoute) serve(rw http.ResponseWriter, c *web.Ctx) {
	args := make([]any, len(w.Params))
	for i, p := range w.Params {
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
	var result *instance
	var failed failure
	ok := func() (ok bool) {
		defer func() {
			if problem := recover(); problem != nil {
				log.Printf("%s %s: %v", w.Method, w.Path, problem)
				_, response := c.Servlet()
				response.SendError(http.StatusInternalServerError, "")
			}
		}()
		result, failed = w.execute(java.NewThread(req.Context(), req.Method+" "+req.URL.Path), args)
		return true
	}()
	if !ok {
		return
	}
	if failed != "" {
		status, handled := w.Failures[string(failed)]
		if !handled {
			log.Printf("%s %s: unhandled %s", w.Method, w.Path, failed)
			_, response := c.Servlet()
			response.SendError(http.StatusInternalServerError, "")
			return
		}
		respond(rw, status, nil, nil)
		return
	}
	if result == nil {
		rw.WriteHeader(http.StatusOK)
		return
	}
	// The response is negotiated after the transaction has committed.
	media := c.SelectResponseMedia([]web.MediaType{web.MediaJSON, web.MediaJSONPlus})
	rw.Header().Set("Content-Type", media.String())
	value := object{}
	for i, col := range w.Entity.Columns {
		value[col.JSON] = result.values[i]
	}
	respond(rw, http.StatusOK, value, w.json)
}

// registerWrites installs the witnessed write handlers.
func registerWrites(register func(method, path, handler string, h handler) error, db *jdbc.Template, tm *tx.Manager, writes []Write) error {
	for _, write := range writes {
		js, err := newJSONStrings(write.JSONEscapes)
		if err != nil {
			return err
		}
		w := &writeRoute{Write: write, db: db, tm: tm, json: js}
		if err := register(write.Method, write.Path, write.Handler, w.serve); err != nil {
			return err
		}
	}
	return nil
}
