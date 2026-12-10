// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jdbc_test

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"time"

	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/jdbc"
	"github.com/marcelocantos/jago/rt/jdbc/internal/pgwire"
	"github.com/marcelocantos/jago/rt/jdbc/jdbctest"
	"github.com/marcelocantos/jago/rt/tx/dao"
)

// The twins of the recorder's R3Scenarios.java.

var longDigits = regexp.MustCompile(`[0-9]{4,}`)

// outcome is R3Scenarios.outcome.
func outcome(counts []int32, keys []string, failure java.Throwable) java.List {
	out := java.NewArrayList()
	if counts != nil {
		ones, zeros, failed, other, firstFailed := 0, 0, 0, 0, -1
		for i, n := range counts {
			switch {
			case n == 1:
				ones++
			case n == 0:
				zeros++
			case n == -3:
				failed++
				if firstFailed < 0 {
					firstFailed = i
				}
			default:
				other++
			}
		}
		out.Add(fmt.Sprintf("len=%d ones=%d zeros=%d failed=%d other=%d firstFailed=%d", len(counts), ones, zeros, failed, other, firstFailed))
	} else {
		out.Add("no counts")
	}
	k := "keys=" + strconv.Itoa(len(keys))
	if len(keys) > 0 {
		k += " first=" + keys[0] + " last=" + keys[len(keys)-1]
	}
	out.Add(k)
	if failure == nil {
		out.Add("no failure")
	} else {
		out.Add(failure.Class_().GetName() + ": " + longDigits.ReplaceAllString(failure.GetMessage(), "N"))
	}
	return out
}

// caught runs fn and returns the Java throwable it threw, or nil.
func caught(fn func()) (t java.Throwable) {
	defer func() {
		if r := recover(); r != nil {
			if t = java.Caught(r); t == nil {
				panic(r)
			}
		}
	}()
	fn()
	return nil
}

func keyedBatch(con *jdbc.Connection, n, failAt int, keys []string) any {
	var ps *jdbc.PreparedStatement
	if keys == nil {
		ps = con.PrepareStatementKeys("INSERT INTO audit (what) VALUES (?)", jdbc.ReturnGeneratedKeys)
	} else {
		ps = con.PrepareStatementColumns("INSERT INTO audit (what) VALUES (?)", keys)
	}
	defer ps.Close()
	for i := 0; i < n; i++ {
		if i == failAt {
			ps.SetNull(1, jdbc.TypesVarchar)
		} else {
			ps.SetString(1, "k"+strconv.Itoa(i))
		}
		ps.AddBatch()
	}
	var counts []int32
	var failure java.Throwable
	if t := caught(func() { counts = ps.ExecuteBatch() }); t != nil {
		bue, ok := t.(jdbc.BatchUpdateThrowable)
		if !ok {
			panic(java.Throw(t, ""))
		}
		counts, failure = bue.GetUpdateCounts(), t
	}
	var got []string
	rs := ps.GetGeneratedKeys()
	columns := rs.GetMetaData().GetColumnCount()
	for rs.Next() {
		if columns > 1 {
			got = append(got, rs.GetStringL("what"))
		} else {
			got = append(got, "#"+strconv.Itoa(int(rs.GetRow())))
		}
	}
	rs.Close()
	return outcome(counts, got, failure)
}

func countAudit(c *jdbctest.Ctx) any {
	return c.JDBC.QueryForObjectType(c.Th, "SELECT count(*) FROM audit", longClass)
}

// worker is R3Scenarios.Worker: a logical thread that runs tasks one
// at a time.
type worker struct {
	th    *java.Thread
	tasks chan func()
}

func newWorker() *worker {
	w := &worker{th: java.NewThread(context.Background(), "worker"), tasks: make(chan func())}
	go func() {
		for task := range w.tasks {
			task()
		}
	}()
	return w
}

type workerResult struct {
	value   any
	failure any
}

// start runs body on the worker; the channel yields its result.
func (w *worker) start(body func(th *java.Thread) any) chan workerResult {
	done := make(chan workerResult, 1)
	w.tasks <- func() {
		var r workerResult
		func() {
			defer func() { r.failure = recover() }()
			r.value = body(w.th)
		}()
		done <- r
	}
	return done
}

// join is CompletableFuture.join of a started task.
func join(done chan workerResult) any {
	r := <-done
	if r.failure != nil {
		t := java.Caught(r.failure)
		if t == nil {
			panic(r.failure)
		}
		panic(java.Throw(java.New2((*java.CompletionException).InitMC, t.Class_().GetName()+": "+t.GetMessage(), t), ""))
	}
	return r.value
}

// call is Worker.call: run and wait; a failure is wrapped.
func (w *worker) call(body func(th *java.Thread) any) any {
	r := <-w.start(body)
	if r.failure != nil {
		t := java.Caught(r.failure)
		if t == nil {
			panic(r.failure)
		}
		panic(java.Throw(java.New2((*java.IllegalStateException).InitMC, "worker task threw", t), ""))
	}
	return r.value
}

func (w *worker) stop() { close(w.tasks) }

// tag is R3Scenarios.tag.
func tag(con *jdbc.Connection, name string) string {
	st := con.CreateStatement()
	defer st.Close()
	rs := st.ExecuteQuery("SELECT current_setting('jago.tag', true)")
	rs.Next()
	t := rs.GetString(1)
	if t == java.NullString || t == "" {
		st.Execute("SET jago.tag = '" + name + "'")
		return "new:" + name
	}
	return t
}

func borrowTag(ds *jdbc.DataSource, th *java.Thread, name string) any {
	con := ds.GetConnection(th)
	defer con.CloseOn(th)
	return tag(con, name)
}

func awaitWaiting(pool *jdbc.HikariPoolMXBean, n int32) {
	deadline := time.Now().Add(10 * time.Second)
	for pool.GetThreadsAwaitingConnection() < n {
		if time.Now().After(deadline) {
			panic("no waiter")
		}
		time.Sleep(5 * time.Millisecond)
	}
	time.Sleep(50 * time.Millisecond)
}

func poolCounts(mx *jdbc.HikariPoolMXBean, idle bool) any {
	s := strconv.Itoa(int(mx.GetTotalConnections())) + "/" + strconv.Itoa(int(mx.GetActiveConnections()))
	if idle {
		s += "/" + strconv.Itoa(int(mx.GetIdleConnections()))
	}
	return s
}

// Mapping beans.

type holder struct {
	java.Object
	id                int32
	name, amount, day *java.Optional
}

var holderClass = java.NewClass("jago.recorder.R3Scenarios$Holder", "Holder", java.KindClass)

func (h *holder) Class_() *java.Class { return holderClass }
func (h *holder) ToString() string {
	return "Holder(" + java.IntToString(h.id) + "," + optString(h.name) + "," + optString(h.amount) + "," + optString(h.day) + ")"
}

func optString(o *java.Optional) string {
	if o == nil {
		return "null"
	}
	return o.ToString()
}

type holderRecord struct {
	java.Object
	id                int32
	name, amount, day *java.Optional
}

var holderRecordClass = java.NewClass("jago.recorder.R3Scenarios$HolderRecord", "HolderRecord", java.KindClass)

func (h *holderRecord) Class_() *java.Class { return holderRecordClass }
func (h *holderRecord) ToString() string {
	return "HolderRecord[id=" + java.IntToString(h.id) + ", name=" + optString(h.name) + ", amount=" + optString(h.amount) + ", day=" + optString(h.day) + "]"
}

type leaf struct {
	java.Object
	name string
}
type inner struct {
	java.Object
	leaf  *leaf
	label string
}
type outer struct {
	java.Object
	inner *inner
	maybe *java.Optional
}

var (
	leafClass  = java.NewClass("jago.recorder.R3Scenarios$Leaf", "Leaf", java.KindClass)
	innerClass = java.NewClass("jago.recorder.R3Scenarios$Inner", "Inner", java.KindClass)
	outerClass = java.NewClass("jago.recorder.R3Scenarios$Outer", "Outer", java.KindClass)
)

func (l *leaf) Class_() *java.Class  { return leafClass }
func (i *inner) Class_() *java.Class { return innerClass }
func (o *outer) Class_() *java.Class { return outerClass }

func newLeaf(name string) *leaf {
	l := &leaf{name: name}
	l.SetSelf(l)
	return l
}

func newInner(l *leaf, label string) *inner {
	i := &inner{leaf: l, label: label}
	i.SetSelf(i)
	return i
}

func newOuter(i *inner, maybe *java.Optional) *outer {
	o := &outer{inner: i, maybe: maybe}
	o.SetSelf(o)
	return o
}

func init() {
	optional := java.JDKClass("java.util.Optional")
	opt := func(v any) *java.Optional {
		if v == nil {
			return nil
		}
		return v.(*java.Optional)
	}
	jdbc.RegisterBean(&jdbc.BeanInfo{
		Class: holderClass,
		New: func() any {
			h := &holder{}
			h.SetSelf(h)
			return h
		},
		Properties: []jdbc.BeanProperty{
			{Name: "amount", Type: optional, Element: longClass,
				Get: func(b any) any { return nilIfNil(b.(*holder).amount) }, Set: func(b, v any) { b.(*holder).amount = opt(v) }},
			{Name: "day", Type: optional, Element: java.JDKClass("java.time.LocalDate"),
				Get: func(b any) any { return nilIfNil(b.(*holder).day) }, Set: func(b, v any) { b.(*holder).day = opt(v) }},
			{Name: "id", Type: java.JDKClass("int"),
				Get: func(b any) any { return java.BoxInt(b.(*holder).id) }, Set: func(b, v any) { b.(*holder).id = *v.(*int32) }},
			{Name: "name", Type: optional, Element: stringClass,
				Get: func(b any) any { return nilIfNil(b.(*holder).name) }, Set: func(b, v any) { b.(*holder).name = opt(v) }},
		},
	})
	jdbc.RegisterBean(&jdbc.BeanInfo{
		Class: holderRecordClass,
		Parameters: []jdbc.BeanProperty{
			{Name: "id", Type: java.JDKClass("int")},
			{Name: "name", Type: optional, Element: stringClass},
			{Name: "amount", Type: optional, Element: longClass},
			{Name: "day", Type: optional, Element: java.JDKClass("java.time.LocalDate")},
		},
		Construct: func(args []any) any {
			r := &holderRecord{id: *args[0].(*int32), name: opt(args[1]), amount: opt(args[2]), day: opt(args[3])}
			r.SetSelf(r)
			return r
		},
		Properties: []jdbc.BeanProperty{
			{Name: "amount", Type: optional, Element: longClass, Get: func(b any) any { return nilIfNil(b.(*holderRecord).amount) }},
			{Name: "day", Type: optional, Element: java.JDKClass("java.time.LocalDate"), Get: func(b any) any { return nilIfNil(b.(*holderRecord).day) }},
			{Name: "id", Type: java.JDKClass("int"), Get: func(b any) any { return java.BoxInt(b.(*holderRecord).id) }},
			{Name: "name", Type: optional, Element: stringClass, Get: func(b any) any { return nilIfNil(b.(*holderRecord).name) }},
		},
	})
	str := func(s string) any {
		if s == java.NullString {
			return nil
		}
		return s
	}
	jdbc.RegisterBean(&jdbc.BeanInfo{
		Class: leafClass,
		Properties: []jdbc.BeanProperty{
			{Name: "name", Type: stringClass, Get: func(b any) any { return str(b.(*leaf).name) }},
		},
	})
	jdbc.RegisterBean(&jdbc.BeanInfo{
		Class: innerClass,
		Properties: []jdbc.BeanProperty{
			{Name: "label", Type: stringClass, Get: func(b any) any { return str(b.(*inner).label) }},
			{Name: "leaf", Type: leafClass, Get: func(b any) any { return nilIfNil(b.(*inner).leaf) }},
		},
	})
	jdbc.RegisterBean(&jdbc.BeanInfo{
		Class: outerClass,
		Properties: []jdbc.BeanProperty{
			{Name: "inner", Type: innerClass, Get: func(b any) any { return nilIfNil(b.(*outer).inner) }},
			{Name: "maybe", Type: optional, Element: innerClass, Get: func(b any) any { return nilIfNil(b.(*outer).maybe) }},
		},
	})
}

// nullText is "" + s for a String that may be null.
func nullText(s string) string {
	if s == java.NullString {
		return "null"
	}
	return s
}

// makePoolWith is makePool with more configuration keys.
func makePoolWith(pg *jdbctest.Postgres, name string, maxSize int, extra map[string]string) *jdbc.DataSource {
	env := jdbctest.Env{
		"spring.datasource.url":                      pg.JDBCURL(),
		"spring.datasource.username":                 pg.User,
		"spring.datasource.password":                 pg.Password,
		"spring.datasource.hikari.pool-name":         name,
		"spring.datasource.hikari.maximum-pool-size": strconv.Itoa(maxSize),
	}
	for k, v := range extra {
		env[k] = v
	}
	zone, _ := time.LoadLocation(jdbctest.Zone)
	ds, err := jdbc.NewDataSourceArgs(&jdbc.DataSourceArgs{Env: env, Zone: zone})
	if err != nil {
		panic(err)
	}
	return ds
}

func pgObject(typ, value string) *jdbc.PGobject {
	o := jdbc.NewPGobject()
	o.SetType(typ)
	o.SetValue(value)
	return o
}

var r3Scenarios = map[string]jdbctest.Scenario{
	"jdbc/r3-batch-keys-boundaries": func(c *jdbctest.Ctx) {
		conn := func(body func(con *jdbc.Connection) any) func() any {
			return func() any {
				return c.JDBC.ExecuteConnectionCallback(c.Th, func(_ *java.Thread, con *jdbc.Connection) any { return body(con) })
			}
		}
		for _, failAt := range []int{-1, 0, 254, 255, 300, 599} {
			c.Step("keys-all-ac-fail-"+strconv.Itoa(failAt), conn(func(con *jdbc.Connection) any { return keyedBatch(con, 600, failAt, nil) }))
			c.Step("keys-all-ac-rows-"+strconv.Itoa(failAt), func() any { return countAudit(c) })
			c.JDBC.Update(c.Th, "DELETE FROM audit")
			c.Step("keys-id-ac-fail-"+strconv.Itoa(failAt), conn(func(con *jdbc.Connection) any { return keyedBatch(con, 600, failAt, []string{"id"}) }))
			c.Step("keys-id-ac-rows-"+strconv.Itoa(failAt), func() any { return countAudit(c) })
			c.JDBC.Update(c.Th, "DELETE FROM audit")
		}
		for _, failAt := range []int{-1, 300} {
			c.Step("keys-all-tx-fail-"+strconv.Itoa(failAt), func() any {
				return c.Tx(jdbctest.Required, conn(func(con *jdbc.Connection) any { return keyedBatch(con, 600, failAt, nil) }))
			})
			c.Step("keys-all-tx-rows-"+strconv.Itoa(failAt), func() any { return countAudit(c) })
			c.JDBC.Update(c.Th, "DELETE FROM audit")
		}
	},

	"jdbc/r3-batch-returning-no-keys": func(c *jdbctest.Ctx) {
		for _, failAt := range []int{-1, 0, 300} {
			rows := java.NewArrayList()
			for i := 0; i < 600; i++ {
				var v any = "r" + strconv.Itoa(i)
				if i == failAt {
					v = nil
				}
				rows.Add([]any{v})
			}
			c.Step("returning-fail-"+strconv.Itoa(failAt), func() any {
				var counts []int32
				t := caught(func() {
					counts = c.JDBC.BatchUpdateArgs(c.Th, "INSERT INTO audit (what) VALUES (?) RETURNING id", rows)
				})
				if t == nil {
					return outcome(counts, nil, nil)
				}
				if _, ok := t.(interface {
					As_DataAccessException() *dao.DataAccessException
				}); !ok {
					panic(java.Throw(t, ""))
				}
				return outcome(t.GetCause().(jdbc.BatchUpdateThrowable).GetUpdateCounts(), nil, t)
			})
			c.Step("returning-rows-"+strconv.Itoa(failAt), func() any { return countAudit(c) })
			c.JDBC.Update(c.Th, "DELETE FROM audit")
		}
		c.Step("select-batch", func() any {
			return c.JDBC.BatchUpdateArgs(c.Th, "SELECT id FROM account WHERE id > ?", java.ListOf([]any{[]any{java.BoxInt(0)}, []any{java.BoxInt(1000)}, []any{java.BoxInt(1)}}))
		})
		c.Step("static-update-and-select", func() any {
			return c.JDBC.BatchUpdate(c.Th, []string{"UPDATE account SET balance = balance WHERE id <= 2", "SELECT 1", "SELECT id FROM account WHERE id < 0"})
		})
		c.Step("keys-update-zero-rows", func() any {
			return c.JDBC.ExecuteConnectionCallback(c.Th, func(_ *java.Thread, con *jdbc.Connection) any {
				ps := con.PrepareStatementColumns("UPDATE account SET balance = balance WHERE id = ?", []string{"id"})
				defer ps.Close()
				for _, id := range []int32{1, 999, 2} {
					ps.SetInt(1, id)
					ps.AddBatch()
				}
				counts := ps.ExecuteBatch()
				keys := java.NewArrayList()
				rs := ps.GetGeneratedKeys()
				for rs.Next() {
					keys.Add(java.BoxInt(rs.GetInt(1)))
				}
				rs.Close()
				return java.ListOf([]any{counts, keys})
			})
		})
		c.Step("execute-update-select", func() any {
			return c.JDBC.ExecuteStatementCallback(c.Th, func(_ *java.Thread, st *jdbc.Statement) any {
				return java.BoxInt(st.ExecuteUpdate("SELECT nextval('audit_id_seq') FROM generate_series(1, 5)"))
			})
		})
		c.Peer("sequence-after-execute-update", "SELECT last_value FROM audit_id_seq")
		if pgwire.CurrentDriver != pgwire.PgJDBC42_7_14 {
			c.Step("prepared-multi-statement-batch", func() any {
				return c.JDBC.ExecuteConnectionCallback(c.Th, func(_ *java.Thread, con *jdbc.Connection) any {
					ps := con.PrepareStatement("INSERT INTO audit (what) VALUES (?); INSERT INTO audit (what) VALUES (?)")
					defer ps.Close()
					for i := 0; i < 3; i++ {
						ps.SetString(1, "pm"+strconv.Itoa(i)+"a")
						ps.SetString(2, "pm"+strconv.Itoa(i)+"b")
						ps.AddBatch()
					}
					var counts []int32
					if t := caught(func() { counts = ps.ExecuteBatch() }); t != nil {
						bue, ok := t.(jdbc.BatchUpdateThrowable)
						if !ok {
							panic(java.Throw(t, ""))
						}
						next := "null"
						if n := bue.GetNextException(); n != nil {
							next = java.ToString(n)
						}
						return java.ListOf([]any{bue.GetUpdateCounts(), t.GetMessage(), next})
					}
					return counts
				})
			})
			c.Step("prepared-multi-rows", func() any { return countAudit(c) })
		}
		c.Step("static-multi-in-tx", func() any {
			return c.Tx(jdbctest.Required, func() any {
				return c.JDBC.BatchUpdate(c.Th, []string{"INSERT INTO audit (what) VALUES ('t1'); INSERT INTO audit (what) VALUES ('t2')"})
			})
		})
		c.Step("static-multi-in-tx-rows", func() any {
			return c.JDBC.QueryForObjectType(c.Th, "SELECT count(*) FROM audit WHERE what LIKE 't%'", longClass)
		})
	},

	"jdbc/r3-batch-repeated-then-single": func(c *jdbctest.Ctx) {
		sql := "SELECT CAST(? AS numeric) / 3"
		c.Step("batch", func() any {
			return c.JDBC.ExecuteConnectionCallback(c.Th, func(_ *java.Thread, con *jdbc.Connection) any {
				out := java.NewArrayList()
				ps := con.PrepareStatement(sql)
				ps.SetBigDecimal(1, java.NewBigDecimalString("1"))
				ps.AddBatch()
				ps.SetBigDecimal(1, java.NewBigDecimalString("10"))
				ps.AddBatch()
				out.Add(ps.ExecuteBatch())
				ps.Close()
				for i := 0; i < 3; i++ {
					ps := con.PrepareStatement(sql)
					ps.SetBigDecimal(1, java.NewBigDecimalString("1e20"))
					rs := ps.ExecuteQuery()
					rs.Next()
					out.Add(rs.GetString(1) + "|" + java.ToString(rs.GetObject(1)) + "|" + java.ToString(rs.GetBigDecimal(1)))
					rs.Close()
					ps.Close()
				}
				return out
			})
		})
	},

	"jdbc/r3-pool-two-threads": func(c *jdbctest.Ctx) {
		mx := c.DS.GetHikariPoolMXBean()
		b := newWorker()
		defer b.stop()
		c.Step("main-1", func() any { return borrowTag(c.DS, c.Th, "m1") })
		c.Step("b-1", func() any { return b.call(func(th *java.Thread) any { return borrowTag(c.DS, th, "b1") }) })
		c.Step("main-2", func() any { return borrowTag(c.DS, c.Th, "m2") })
		c.Step("main-holds-b-borrows", func() any {
			held := c.DS.GetConnection(c.Th)
			defer held.CloseOn(c.Th)
			h := tag(held, "mh")
			return h + "|" + b.call(func(th *java.Thread) any { return borrowTag(c.DS, th, "b2") }).(string)
		})
		c.Step("b-two-at-once", func() any {
			return b.call(func(th *java.Thread) any {
				x := c.DS.GetConnection(th)
				y := c.DS.GetConnection(th)
				out := tag(x, "bx") + "|" + tag(y, "by")
				// try-with-resources closes in reverse order.
				y.CloseOn(th)
				x.CloseOn(th)
				return out
			})
		})
		c.Step("b-again", func() any { return b.call(func(th *java.Thread) any { return borrowTag(c.DS, th, "b3") }) })
		c.Step("counts", func() any { return poolCounts(mx, true) })
	},

	"jdbc/r3-pool-waiters-fifo": func(c *jdbctest.Ctx) {
		mx := c.DS.GetHikariPoolMXBean()
		w1, w2, w3 := newWorker(), newWorker(), newWorker()
		defer w1.stop()
		defer w2.stop()
		defer w3.stop()
		var held []*jdbc.Connection
		for i := 0; i < 4; i++ {
			con := c.DS.GetConnection(c.Th)
			c.Note("held-"+strconv.Itoa(i), tag(con, "h"+strconv.Itoa(i)))
			held = append(held, con)
		}
		f1 := w1.start(func(th *java.Thread) any { return borrowTag(c.DS, th, "w1") })
		awaitWaiting(mx, 1)
		f2 := w2.start(func(th *java.Thread) any { return borrowTag(c.DS, th, "w2") })
		awaitWaiting(mx, 2)
		c.Note("waiting", java.BoxInt(mx.GetThreadsAwaitingConnection()))
		held[2].CloseOn(c.Th)
		c.Note("w1-got", join(f1))
		held[0].CloseOn(c.Th)
		c.Note("w2-got", join(f2))
		held[1].CloseOn(c.Th)
		c.Step("main-next", func() any { return borrowTag(c.DS, c.Th, "mn") })
		c.Step("w3-next", func() any { return w3.call(func(th *java.Thread) any { return borrowTag(c.DS, th, "w3") }) })
		held[3].CloseOn(c.Th)
		c.Step("counts", func() any { return poolCounts(mx, true) })
	},

	"jdbc/r3-pool-many-threads": func(c *jdbctest.Ctx) {
		var workers []*worker
		for i := 0; i < 6; i++ {
			workers = append(workers, newWorker())
		}
		defer func() {
			for _, w := range workers {
				w.stop()
			}
		}()
		order := []int{0, 1, 2, 0, 3, 4, 5, 1, 3, 0, 5}
		for n, w := range order {
			c.Step("step-"+strconv.Itoa(n)+"-w"+strconv.Itoa(w), func() any {
				return workers[w].call(func(th *java.Thread) any {
					return borrowTag(c.DS, th, "w"+strconv.Itoa(w)+"s"+strconv.Itoa(n))
				})
			})
		}
		c.Step("hold-three", func() any {
			var cons []*jdbc.Connection
			tags := java.NewArrayList()
			for w := 0; w < 3; w++ {
				con := workers[w].call(func(th *java.Thread) any { return c.DS.GetConnection(th) }).(*jdbc.Connection)
				cons = append(cons, con)
				tags.Add(workers[w].call(func(th *java.Thread) any { return tag(con, "hold"+strconv.Itoa(w)) }))
			}
			for w := 2; w >= 0; w-- {
				con := cons[w]
				workers[w].call(func(th *java.Thread) any {
					con.CloseOn(th)
					return nil
				})
			}
			return tags
		})
		c.Step("after-hold", func() any {
			return workers[4].call(func(th *java.Thread) any { return borrowTag(c.DS, th, "after") })
		})
	},

	"jdbc/r3-pool-eviction-replacement": func(c *jdbctest.Ctx) {
		mx := c.DS.GetHikariPoolMXBean()
		b := newWorker()
		defer b.stop()
		holdFour := func(prefix string) any {
			var cons []*jdbc.Connection
			tags := java.NewArrayList()
			for i := 0; i < 4; i++ {
				con := c.DS.GetConnection(c.Th)
				tags.Add(tag(con, prefix+strconv.Itoa(i)))
				cons = append(cons, con)
			}
			for _, con := range cons {
				con.CloseOn(c.Th)
			}
			return tags
		}
		c.Step("tag-all", func() any { return holdFour("t") })
		c.Step("kill-own", func() any {
			con := c.DS.GetConnection(c.Th)
			defer con.CloseOn(c.Th)
			st := con.CreateStatement()
			defer st.Close()
			t := tag(con, "x")
			var result string
			if thrown := caught(func() { st.Execute("SELECT pg_terminate_backend(pg_backend_pid())") }); thrown != nil {
				result = t + "|" + thrown.(jdbc.SQLThrowable).GetSQLState()
			} else {
				result = t + "|survived"
			}
			return result
		})
		c.Step("counts-after-kill", func() any { return poolCounts(mx, false) })
		c.Step("main-after", func() any { return borrowTag(c.DS, c.Th, "ma") })
		c.Step("b-after", func() any { return b.call(func(th *java.Thread) any { return borrowTag(c.DS, th, "ba") }) })
		c.Step("hold-four", func() any { return holdFour("n") })
		c.Step("counts", func() any { return poolCounts(mx, true) })
	},

	"jdbc/r3-pool-size-one": func(c *jdbctest.Ctx) {
		b := newWorker()
		defer b.stop()
		one := makePoolWith(c.Suite.Postgres(), "r3-one", 1, map[string]string{"spring.datasource.hikari.connection-timeout": "1000"})
		defer one.Close()
		c.Step("main", func() any { return borrowTag(one, c.Th, "only") })
		mx := one.GetHikariPoolMXBean()
		held := one.GetConnection(c.Th)
		f := b.start(func(th *java.Thread) any { return borrowTag(one, th, "b") })
		awaitWaiting(mx, 1)
		held.CloseOn(c.Th)
		c.Note("b-got", join(f))
		c.Step("timeout", func() any {
			a := one.GetConnection(c.Th)
			defer a.CloseOn(c.Th)
			x := one.GetConnection(c.Th)
			x.CloseOn(c.Th)
			return "second"
		})
		c.Step("after-timeout", func() any { return borrowTag(one, c.Th, "z") })
	},

	"jdbc/r3-optional-properties": func(c *jdbctest.Ctx) {
		q := "SELECT id, name, amount, day FROM (VALUES " +
			"(1, 'one', 10, DATE '2024-01-02'), (2, NULL, NULL, NULL), (3, '', 0, DATE '1969-12-31')) AS t(id, name, amount, day) ORDER BY id"
		c.Step("bean", func() any { return java.ToString(c.JDBC.Query(c.Th, q, jdbc.BeanPropertyRowMapper(holderClass))) })
		c.Step("record", func() any {
			return java.ToString(c.JDBC.Query(c.Th, q, jdbc.SimplePropertyRowMapper(holderRecordClass)))
		})
		c.Step("client-record", func() any { return java.ToString(c.Client.Sql(q).QueryClass(holderRecordClass).List(c.Th)) })
		c.Step("client-bean", func() any { return java.ToString(c.Client.Sql(q).QueryClass(holderClass).List(c.Th)) })
		c.Step("bean-text-to-long", func() any {
			return java.ToString(c.JDBC.Query(c.Th, "SELECT 4 AS id, 'x' AS amount", jdbc.BeanPropertyRowMapper(holderClass)))
		})
	},

	"jdbc/r3-named-nested-paths": func(c *jdbctest.Ctx) {
		full := newOuter(newInner(newLeaf("leaf"), "lab"), java.OptionalOf(newInner(nil, "maybe-lab")))
		nullLeaf := newOuter(newInner(nil, "lab"), java.OptionalEmpty())
		for _, path := range []string{"inner.label", "inner.leaf.name", "maybe.label", "maybe.leaf.name", "inner.missing", "inner.leaf"} {
			sql := "SELECT CAST(:" + path + " AS text)"
			c.Step("full-"+path, func() any {
				return c.Named.QueryForObjectType(c.Th, sql, jdbc.NewBeanPropertySqlParameterSource(full), stringClass)
			})
			c.Step("null-leaf-"+path, func() any {
				return c.Named.QueryForObjectType(c.Th, sql, jdbc.NewBeanPropertySqlParameterSource(nullLeaf), stringClass)
			})
		}
		c.Step("has-value", func() any {
			src := jdbc.NewBeanPropertySqlParameterSource(nullLeaf)
			return java.ListOf([]any{java.BoxBool(src.HasValue("inner.label")), java.BoxBool(src.HasValue("inner.leaf.name")),
				java.BoxBool(src.HasValue("maybe.label")), java.BoxBool(src.HasValue("inner.missing"))})
		})
		c.Step("client-param-source", func() any {
			return c.Client.Sql("SELECT CAST(:label AS text)").ParamSourceObject(newInner(nil, "x")).QueryClass(stringClass).Single(c.Th)
		})
	},

	"jdbc/r3-client-stream": func(c *jdbctest.Ctx) {
		mx := c.DS.GetHikariPoolMXBean()
		all := "SELECT owner FROM account ORDER BY id"
		active := func() any { return java.BoxInt(mx.GetActiveConnections()) }
		stream := func() *java.Stream { return c.Client.Sql(all).QueryClass(stringClass).Stream(c.Th) }
		c.Step("closed", func() any {
			st := stream()
			defer st.Close()
			return st.ToList()
		})
		c.Step("active-after-closed", active)
		c.Step("close-twice", func() any {
			st := stream()
			out := st.Limit(1).ToList()
			st.Close()
			st.Close()
			return out
		})
		c.Step("not-consumed", func() any {
			st := stream()
			st.Close()
			return active()
		})
		c.Step("open-while-other-query", func() any {
			st := stream()
			defer st.Close()
			other := c.JDBC.QueryForObjectType(c.Th, "SELECT count(*) FROM account", stringClass).(string)
			return other + "|" + java.ToString(active()) + "|" + java.LongToString(st.Count())
		})
		c.Step("mapper-fails", func() any {
			st := c.Client.Sql(all).QueryMapper(jdbc.RowMapperFunc(func(_ *java.Thread, rs *jdbc.ResultSet, n int32) any {
				return java.BoxInt(rs.GetInt(1))
			})).Stream(c.Th)
			defer st.Close()
			return st.ToList()
		})
		c.Step("named-stream", func() any {
			st := c.Client.Sql("SELECT owner FROM account WHERE id > :min ORDER BY id").ParamName("min", java.BoxInt(1)).QueryClass(stringClass).Stream(c.Th)
			defer st.Close()
			return st.ToList()
		})
		c.Step("in-tx", func() any {
			return c.Tx(jdbctest.Required, func() any {
				st := stream()
				defer st.Close()
				c.JDBC.Update(c.Th, "INSERT INTO audit (what) VALUES ('in-tx')")
				return java.ToString(st.ToList()) + "|" + java.ToString(active())
			})
		})
		c.Step("in-tx-closed-after", func() any {
			var kept *java.Stream
			r := c.Tx(jdbctest.Required, func() any {
				kept = stream()
				return kept.Limit(2).ToList()
			})
			before := active()
			kept.Close()
			return java.ToString(r) + "|" + java.ToString(before) + "|" + java.ToString(active())
		})
		var leaked *java.Stream
		c.Step("leak", func() any {
			leaked = stream()
			return java.ToString(leaked.ToList()) + "|" + java.ToString(active())
		})
		c.Step("query-while-leaked", func() any { return c.JDBC.QueryForObjectType(c.Th, "SELECT count(*) FROM account", longClass) })
		c.Step("active-while-leaked", active)
		leaked.Close()
		c.Step("active-after-leak-closed", active)
		c.Step("blank-query", func() any { return c.Client.Sql("   ").Query().ListOfRows(c.Th) })
		c.Step("empty-query", func() any { return c.Client.Sql("").Query().ListOfRows(c.Th) })
		c.Step("blank-update", func() any { return java.BoxInt(c.Client.Sql(" ").Update(c.Th)) })
		c.Step("comment-query", func() any { return c.Client.Sql("-- nothing").Query().ListOfRows(c.Th) })
	},

	"jdbc/r3-pgobject-equality": func(c *jdbctest.Ctx) {
		c.Step("json-jsonb", func() any {
			a := pgObject("json", `{"a":1}`)
			b := pgObject("jsonb", `{"a":1}`)
			return java.ListOf([]any{java.BoxBool(a.Equals(b)), java.BoxBool(b.Equals(a)), java.BoxBool(a.HashCode() == b.HashCode()),
				java.BoxInt(a.HashCode()), java.BoxInt(java.HashCode(`{"a":1}`))})
		})
		c.Step("null-values", func() any {
			a := pgObject("json", java.NullString)
			b := pgObject("text", java.NullString)
			x := pgObject("json", "x")
			return java.ListOf([]any{java.BoxBool(a.Equals(b)), java.BoxBool(a.Equals(x)), java.BoxBool(x.Equals(a)),
				java.BoxInt(a.HashCode()), nullText(a.ToString())})
		})
		c.Step("not-pgobject", func() any {
			return java.ListOf([]any{java.BoxBool(pgObject("text", "x").Equals("x")), java.BoxBool(pgObject("text", "x").Equals(nil))})
		})
		c.Step("intervals", func() any {
			return c.JDBC.QueryForObject(c.Th,
				"SELECT CAST('1 day 02:00:00' AS interval), CAST('26:00:00' AS interval), CAST('1 day 02:00:00' AS interval)",
				jdbc.RowMapperFunc(func(_ *java.Thread, rs *jdbc.ResultSet, n int32) any {
					a := rs.GetObject(1).(*jdbc.PGobject)
					b := rs.GetObject(2).(*jdbc.PGobject)
					a2 := rs.GetObject(3).(*jdbc.PGobject)
					plain := pgObject("interval", a.ToString())
					return java.ListOf([]any{java.GetClass(a).GetName(), java.BoxBool(a.Equals(a2)), java.BoxBool(a.HashCode() == a2.HashCode()),
						java.BoxInt(a.HashCode()), java.BoxBool(a.Equals(b)), java.BoxBool(plain.Equals(a)), java.BoxBool(a.Equals(plain)),
						java.BoxBool(plain.HashCode() == a.HashCode()), a.ToString(), b.ToString()})
				}))
		})
		c.Step("set-value-on-interval", func() any {
			return c.JDBC.QueryForObject(c.Th, "SELECT CAST('1 day' AS interval)", jdbc.RowMapperFunc(func(_ *java.Thread, rs *jdbc.ResultSet, n int32) any {
				a := rs.GetObject(1).(*jdbc.PGobject)
				before := a.HashCode()
				a.SetValue("2 days 00:00:00.5")
				return java.ListOf([]any{java.BoxInt(before), java.BoxInt(a.HashCode()), a.GetValue(), a.GetType()})
			}))
		})
		c.Step("in-hash-set", func() any {
			set := java.NewHashSet()
			set.Add(pgObject("json", "1"))
			set.Add(pgObject("jsonb", "1"))
			set.Add(pgObject("json", "2"))
			return java.BoxInt(set.Size())
		})
	},
}
