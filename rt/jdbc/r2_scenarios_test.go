// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// The Go twins of the round 2 review's JDBC scenarios
// (docs/reviews/rt-jdbc-round2/jdbcr2/r2_jdbc_test.go), copied, with
// their test function dropped (TestFixtures replays them against the
// fixtures rt/jdbc's recorder made from the same Java, R2Scenarios.java)
// and these changes: helper each is r2each; the Optional properties
// declare their type argument (BeanProperty.Element); the stream
// jdbc/r2-jdbc-client-edges leaves open is closed at its end, as in the
// recorder's copy.

package jdbc_test

import (
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/jdbc"
	"github.com/marcelocantos/jago/rt/jdbc/jdbctest"
	"github.com/marcelocantos/jago/rt/tx/dao"
)

type StatusEnum struct{ java.Enum }

var statusEnumClass *java.Class
var (
	statusOpen    = newStatus("OPEN", 0)
	statusClosed  = newStatus("CLOSED", 1)
	statusPending = newStatus("PENDING", 2)
)

func newStatus(name string, ordinal int32) *StatusEnum {
	e := &StatusEnum{}
	e.SetSelf(e)
	e.InitEnum(name, ordinal)
	return e
}
func (e *StatusEnum) Class_() *java.Class { return statusEnumClass }

func init() {
	statusEnumClass = java.NewEnumClass("jago.recorder.R2Scenarios$Status", "Status", func() []any {
		return []any{statusOpen, statusClosed, statusPending}
	})
}

type AcronymBean struct {
	java.Object
	id         int32
	userID     string
	aProp      string
	activeFlag bool
	status     *StatusEnum
	note       *java.Optional
}

var acronymBeanClass = java.NewClass("jago.recorder.R2Scenarios$AcronymBean", "AcronymBean", java.KindClass)

func (b *AcronymBean) Class_() *java.Class { return acronymBeanClass }
func (b *AcronymBean) ToString() string {
	nStr := "null"
	if b.note != nil {
		nStr = b.note.ToString()
	}
	sStr := "null"
	if b.status != nil {
		sStr = b.status.ToString()
	}
	return "AcronymBean(" + java.IntToString(b.id) + "," + strOrNull(b.userID) + "," + strOrNull(b.aProp) + "," +
		strconv.FormatBool(b.activeFlag) + "," + sStr + "," + nStr + ")"
}

type SimpleBean struct {
	java.Object
	id        int32
	ownerName string
	status    *StatusEnum
	flag      bool
}

var simpleBeanClass = java.NewClass("jago.recorder.R2Scenarios$SimpleBean", "SimpleBean", java.KindClass)

func (b *SimpleBean) Class_() *java.Class { return simpleBeanClass }
func (b *SimpleBean) ToString() string {
	sStr := "null"
	if b.status != nil {
		sStr = b.status.ToString()
	}
	return "SimpleBean(" + java.IntToString(b.id) + "," + strOrNull(b.ownerName) + "," + sStr + "," + strconv.FormatBool(b.flag) + ")"
}

type SimpleRecord struct {
	java.Object
	itemId   int32
	itemName string
	status   *StatusEnum
}

var simpleRecordClass = java.NewClass("jago.recorder.R2Scenarios$SimpleRecord", "SimpleRecord", java.KindClass)

func (r *SimpleRecord) Class_() *java.Class { return simpleRecordClass }
func (r *SimpleRecord) ToString() string {
	sStr := "null"
	if r.status != nil {
		sStr = r.status.ToString()
	}
	return "SimpleRecord[itemId=" + java.IntToString(r.itemId) + ", itemName=" + strOrNull(r.itemName) + ", status=" + sStr + "]"
}

type ItemRecord struct {
	java.Object
	itemId   int32
	itemName string
	status   *StatusEnum
	tag      *java.Optional
}

var itemRecordClass = java.NewClass("jago.recorder.R2Scenarios$ItemRecord", "ItemRecord", java.KindClass)

func (r *ItemRecord) Class_() *java.Class { return itemRecordClass }
func (r *ItemRecord) ToString() string {
	sStr := "null"
	if r.status != nil {
		sStr = r.status.ToString()
	}
	tStr := "null"
	if r.tag != nil {
		tStr = r.tag.ToString()
	}
	return "ItemRecord[itemId=" + java.IntToString(r.itemId) + ", itemName=" + strOrNull(r.itemName) + ", status=" + sStr + ", tag=" + tStr + "]"
}

type NestedInner struct {
	java.Object
	label string
	count *int32
}

var nestedInnerClass = java.NewClass("jago.recorder.R2Scenarios$NestedInner", "NestedInner", java.KindClass)

func (n *NestedInner) Class_() *java.Class { return nestedInnerClass }

type NestedOuter struct {
	java.Object
	id     *int32
	title  string
	when   *java.LocalDate
	amount *java.BigDecimal
	status *StatusEnum
	inner  *NestedInner
}

var nestedOuterClass = java.NewClass("jago.recorder.R2Scenarios$NestedOuter", "NestedOuter", java.KindClass)

func (n *NestedOuter) Class_() *java.Class { return nestedOuterClass }

type ParentNode struct {
	java.Object
	id       int32
	name     string
	children java.List
}

var parentNodeClass = java.NewClass("jago.recorder.R2Scenarios$ParentNode", "ParentNode", java.KindClass)

func (p *ParentNode) Class_() *java.Class { return parentNodeClass }
func (p *ParentNode) ToString() string {
	return java.IntToString(p.id) + ":" + strOrNull(p.name) + ":" + java.ToString(p.children)
}

type ParentChildExtractor struct {
	jdbc.OneToManyResultSetExtractor
}

func newParentChildExtractor(root, child jdbc.RowMapper, exp *jdbc.ExpectedResults) *ParentChildExtractor {
	e := &ParentChildExtractor{}
	e.SetSelf(e)
	e.InitExpected(root, child, exp)
	return e
}
func (e *ParentChildExtractor) MapPrimaryKey(_ *java.Thread, rs *jdbc.ResultSet) any {
	return java.BoxInt(rs.GetIntL("p_id"))
}
func (e *ParentChildExtractor) MapForeignKey(_ *java.Thread, rs *jdbc.ResultSet) any {
	v := rs.GetIntL("c_pid")
	if rs.WasNull() {
		return nil
	}
	return java.BoxInt(v)
}
func (e *ParentChildExtractor) AddChild(_ *java.Thread, root, child any) {
	root.(*ParentNode).children.Add(child)
}

func strOrNull(s string) string {
	if s == java.NullString {
		return "null"
	}
	return s
}

func init() {
	jdbc.RegisterBean(&jdbc.BeanInfo{
		Class: acronymBeanClass,
		New: func() any {
			b := &AcronymBean{userID: java.NullString, aProp: java.NullString}
			b.SetSelf(b)
			return b
		},
		Properties: []jdbc.BeanProperty{
			{Name: "id", Type: java.JDKClass("int"), Get: func(b any) any { return java.BoxInt(b.(*AcronymBean).id) }, Set: func(b any, v any) { b.(*AcronymBean).id = *v.(*int32) }},
			{Name: "userID", Type: java.JDKClass("java.lang.String"), Get: func(b any) any { return java.SAny(b.(*AcronymBean).userID) }, Set: func(b any, v any) { b.(*AcronymBean).userID = toStr(v) }},
			{Name: "aProp", Type: java.JDKClass("java.lang.String"), Get: func(b any) any { return java.SAny(b.(*AcronymBean).aProp) }, Set: func(b any, v any) { b.(*AcronymBean).aProp = toStr(v) }},
			{Name: "activeFlag", Type: java.JDKClass("boolean"), Get: func(b any) any { return java.BoxBool(b.(*AcronymBean).activeFlag) }, Set: func(b any, v any) { b.(*AcronymBean).activeFlag = *v.(*bool) }},
			{Name: "status", Type: statusEnumClass, Get: func(b any) any { return b.(*AcronymBean).status }, Set: func(b any, v any) {
				if v == nil {
					b.(*AcronymBean).status = nil
				} else {
					b.(*AcronymBean).status = v.(*StatusEnum)
				}
			}},
			{Name: "note", Type: java.JDKClass("java.util.Optional"), Element: java.JDKClass("java.lang.String"), Get: func(b any) any { return b.(*AcronymBean).note }, Set: func(b any, v any) {
				if v == nil {
					b.(*AcronymBean).note = nil
				} else {
					b.(*AcronymBean).note = v.(*java.Optional)
				}
			}},
		},
	})
	jdbc.RegisterBean(&jdbc.BeanInfo{
		Class: simpleBeanClass,
		New: func() any {
			b := &SimpleBean{ownerName: java.NullString}
			b.SetSelf(b)
			return b
		},
		Properties: []jdbc.BeanProperty{
			{Name: "id", Type: java.JDKClass("int"), Get: func(b any) any { return java.BoxInt(b.(*SimpleBean).id) }, Set: func(b any, v any) { b.(*SimpleBean).id = *v.(*int32) }},
			{Name: "ownerName", Type: java.JDKClass("java.lang.String"), Get: func(b any) any { return java.SAny(b.(*SimpleBean).ownerName) }, Set: func(b any, v any) { b.(*SimpleBean).ownerName = toStr(v) }},
			{Name: "status", Type: statusEnumClass, Get: func(b any) any { return b.(*SimpleBean).status }, Set: func(b any, v any) {
				if v == nil {
					b.(*SimpleBean).status = nil
				} else {
					b.(*SimpleBean).status = v.(*StatusEnum)
				}
			}},
			{Name: "flag", Type: java.JDKClass("boolean"), Get: func(b any) any { return java.BoxBool(b.(*SimpleBean).flag) }, Set: func(b any, v any) { b.(*SimpleBean).flag = *v.(*bool) }},
		},
	})
	jdbc.RegisterBean(&jdbc.BeanInfo{
		Class: simpleRecordClass,
		Parameters: []jdbc.BeanProperty{
			{Name: "itemId", Type: java.JDKClass("int")},
			{Name: "itemName", Type: java.JDKClass("java.lang.String")},
			{Name: "status", Type: statusEnumClass},
		},
		Construct: func(args []any) any {
			var st *StatusEnum
			if args[2] != nil {
				st = args[2].(*StatusEnum)
			}
			r := &SimpleRecord{itemId: *args[0].(*int32), itemName: toStr(args[1]), status: st}
			r.SetSelf(r)
			return r
		},
		Properties: []jdbc.BeanProperty{
			{Name: "itemId", Type: java.JDKClass("int"), Get: func(b any) any { return java.BoxInt(b.(*SimpleRecord).itemId) }},
			{Name: "itemName", Type: java.JDKClass("java.lang.String"), Get: func(b any) any { return java.SAny(b.(*SimpleRecord).itemName) }},
			{Name: "status", Type: statusEnumClass, Get: func(b any) any { return b.(*SimpleRecord).status }},
		},
	})
	jdbc.RegisterBean(&jdbc.BeanInfo{
		Class: itemRecordClass,
		Parameters: []jdbc.BeanProperty{
			{Name: "itemId", Type: java.JDKClass("int")},
			{Name: "itemName", Type: java.JDKClass("java.lang.String")},
			{Name: "status", Type: statusEnumClass},
			{Name: "tag", Type: java.JDKClass("java.util.Optional"), Element: java.JDKClass("java.lang.String")},
		},
		Construct: func(args []any) any {
			var st *StatusEnum
			if args[2] != nil {
				st = args[2].(*StatusEnum)
			}
			var tag *java.Optional
			if args[3] != nil {
				tag = args[3].(*java.Optional)
			}
			r := &ItemRecord{itemId: *args[0].(*int32), itemName: toStr(args[1]), status: st, tag: tag}
			r.SetSelf(r)
			return r
		},
	})
	jdbc.RegisterBean(&jdbc.BeanInfo{
		Class: nestedInnerClass,
		Properties: []jdbc.BeanProperty{
			{Name: "label", Type: java.JDKClass("java.lang.String"), Get: func(b any) any { return java.SAny(b.(*NestedInner).label) }},
			{Name: "count", Type: java.JDKClass("java.lang.Integer"), Get: func(b any) any { return b.(*NestedInner).count }},
		},
	})
	jdbc.RegisterBean(&jdbc.BeanInfo{
		Class: nestedOuterClass,
		Properties: []jdbc.BeanProperty{
			{Name: "id", Type: java.JDKClass("java.lang.Integer"), Get: func(b any) any {
				if p := b.(*NestedOuter).id; p != nil {
					return p
				}
				return nil
			}},
			{Name: "title", Type: java.JDKClass("java.lang.String"), Get: func(b any) any { return java.SAny(b.(*NestedOuter).title) }},
			{Name: "when", Type: java.JDKClass("java.time.LocalDate"), Get: func(b any) any {
				if p := b.(*NestedOuter).when; p != nil {
					return p
				}
				return nil
			}},
			{Name: "amount", Type: java.JDKClass("java.math.BigDecimal"), Get: func(b any) any {
				if p := b.(*NestedOuter).amount; p != nil {
					return p
				}
				return nil
			}},
			{Name: "status", Type: statusEnumClass, Get: func(b any) any {
				if p := b.(*NestedOuter).status; p != nil {
					return p
				}
				return nil
			}},
			{Name: "inner", Type: nestedInnerClass, Get: func(b any) any {
				if b.(*NestedOuter).inner == nil {
					return nil
				}
				return b.(*NestedOuter).inner
			}},
		},
	})
}

func toStr(v any) string {
	if v == nil {
		return java.NullString
	}
	return v.(string)
}

func makePool(pg *jdbctest.Postgres, urlExtra, name string, maxSize int) *jdbc.DataSource {
	u := pg.JDBCURL()
	if urlExtra != "" {
		if strings.Contains(u, "?") {
			u += "&" + urlExtra
		} else {
			u += "?" + urlExtra
		}
	}
	env := jdbctest.Env{
		"spring.datasource.url":                      u,
		"spring.datasource.username":                 pg.User,
		"spring.datasource.password":                 pg.Password,
		"spring.datasource.hikari.pool-name":         name,
		"spring.datasource.hikari.maximum-pool-size": strconv.Itoa(maxSize),
	}
	zone, _ := time.LoadLocation(jdbctest.Zone)
	ds, err := jdbc.NewDataSourceArgs(&jdbc.DataSourceArgs{Env: env, Zone: zone})
	if err != nil {
		panic(err)
	}
	return ds
}

func r2each(rs *jdbc.ResultSet, getters ...func(*jdbc.ResultSet) any) java.List {
	out := java.NewArrayList()
	for _, g := range getters {
		var val any
		var thrown any
		func() {
			defer func() { thrown = recover() }()
			val = g(rs)
		}()
		if thrown != nil {
			jt := java.Caught(thrown)
			out.Add(jt.Class_().GetName() + ": " + strOrNull(jt.GetMessage()))
			continue
		}
		if val == nil {
			out.Add(nil)
			continue
		}
		switch v := val.(type) {
		case *jdbc.Timestamp, *jdbc.Date, *jdbc.Time, *java.LocalDate, *java.LocalTime, *java.LocalDateTime, *java.OffsetDateTime, *java.Instant:
			cls := java.GetClass(v)
			simple := cls.GetSimpleName()
			out.Add(simple + ":" + java.ToString(v))
		default:
			if cls := java.GetClass(val); cls != nil && strings.HasPrefix(cls.GetName(), "java.time.") {
				out.Add(cls.GetSimpleName() + ":" + java.ToString(val))
			} else {
				out.Add(val)
			}
		}
	}
	return out
}

func catchAll(fn func()) any {
	var r any
	func() {
		defer func() { r = recover() }()
		fn()
	}()
	return r
}

func boxList(items ...any) java.List {
	l := java.NewArrayList()
	for _, x := range items {
		l.Add(x)
	}
	return l
}

func r2JdbcScenarios(pg *jdbctest.Postgres) map[string]jdbctest.Scenario {
	intClass := java.JDKClass("java.lang.Integer")
	longClass := java.JDKClass("java.lang.Long")
	byteClass := java.JDKClass("java.lang.Byte")
	boolClass := java.JDKClass("java.lang.Boolean")
	stringClass := java.JDKClass("java.lang.String")
	bigDecClass := java.JDKClass("java.math.BigDecimal")
	bigIntClass := java.JDKClass("java.math.BigInteger")
	uuidClass := java.JDKClass("java.util.UUID")
	instantClass := java.JDKClass("java.time.Instant")
	ldtClass := java.JDKClass("java.time.LocalDateTime")
	odtClass := java.JDKClass("java.time.OffsetDateTime")
	ldClass := java.JDKClass("java.time.LocalDate")
	ltClass := java.JDKClass("java.time.LocalTime")
	otClass := java.JDKClass("java.time.OffsetTime")
	one := java.NewBigDecimalString("1")

	return map[string]jdbctest.Scenario{
		// 1. jdbc/r2-batch-generated-keys
		"jdbc/r2-batch-generated-keys": func(c *jdbctest.Ctx) {
			c.Step("batch-return-generated-keys", func() any {
				return c.JDBC.ExecuteConnectionCallback(c.Th, func(th *java.Thread, con *jdbc.Connection) any {
					ps := con.PrepareStatementKeys("INSERT INTO audit (what) VALUES (?)", jdbc.ReturnGeneratedKeys)
					defer ps.Close()
					for _, w := range []string{"gk1", "gk2", "gk3"} {
						ps.SetString(1, w)
						ps.AddBatch()
					}
					counts := ps.ExecuteBatch()
					keys := java.NewArrayList()
					rs := ps.GetGeneratedKeys()
					defer rs.Close()
					for rs.Next() {
						keys.Add(java.IntToString(rs.GetIntL("id")) + ":" + rs.GetStringL("what"))
					}
					return boxList(counts, keys)
				})
			})
			c.Step("batch-return-named-columns", func() any {
				return c.JDBC.ExecuteConnectionCallback(c.Th, func(th *java.Thread, con *jdbc.Connection) any {
					ps := con.PrepareStatementColumns("INSERT INTO entry (account_id, amount, memo) VALUES (?, ?, ?)", []string{"id", "memo"})
					defer ps.Close()
					for i := int32(1); i <= 3; i++ {
						ps.SetInt(1, 1)
						ps.SetBigDecimal(2, java.NewBigDecimalString(java.IntToString(i)))
						ps.SetString(3, "bm"+java.IntToString(i))
						ps.AddBatch()
					}
					counts := ps.ExecuteBatch()
					keys := java.NewArrayList()
					rs := ps.GetGeneratedKeys()
					defer rs.Close()
					for rs.Next() {
						keys.Add(java.LongToString(rs.GetLong(1)) + ":" + rs.GetString(2))
					}
					return boxList(counts, keys)
				})
			})
		},

		// 2. jdbc/r2-batch-boundaries-deep
		"jdbc/r2-batch-boundaries-deep": func(c *jdbctest.Ctx) {
			ins := "INSERT INTO account (id, owner, balance) VALUES (?, ?, ?)"
			for _, failAt := range []int{0, 254, 510, 511, 765, 767, 769} {
				rows := java.NewArrayList()
				for i := 0; i < 770; i++ {
					id := int32(10000 + i)
					if i == failAt {
						id = 1
					}
					rows.Add([]any{java.BoxInt(id), "b" + strconv.Itoa(failAt) + "-" + strconv.Itoa(i), one})
				}
				c.Step("ac-770-fail-"+strconv.Itoa(failAt), func() any {
					thrown := catchAll(func() { c.JDBC.BatchUpdateArgs(c.Th, ins, rows) })
					if thrown == nil {
						return "no-failure"
					}
					jt := java.Caught(thrown)
					counts := jt.GetCause().(jdbc.BatchUpdateThrowable).GetUpdateCounts()
					ok, failed, firstFail := 0, 0, -1
					for i, cnt := range counts {
						if cnt == 1 {
							ok++
						} else if cnt == -3 {
							failed++
							if firstFail < 0 {
								firstFail = i
							}
						}
					}
					return jt.Class_().GetSimpleName() + "|len=" + strconv.Itoa(len(counts)) + "|ok=" + strconv.Itoa(ok) + "|fail=" + strconv.Itoa(failed) + "|firstFail=" + strconv.Itoa(firstFail)
				})
				c.Step("ac-770-survivors-"+strconv.Itoa(failAt), func() any {
					return c.JDBC.QueryForObjectType(c.Th, "SELECT count(*) || '/' || coalesce(max(id), 0) FROM account WHERE id >= 10000", stringClass)
				})
				c.JDBC.Update(c.Th, "DELETE FROM account WHERE id >= 10000")
			}
			for _, failAt := range []int{0, 260, 519} {
				rows := java.NewArrayList()
				for i := 0; i < 520; i++ {
					id := int32(20000 + i)
					if i == failAt {
						id = 1
					}
					rows.Add([]any{java.BoxInt(id), "tx" + strconv.Itoa(failAt) + "-" + strconv.Itoa(i), one})
				}
				c.Step("tx-520-fail-"+strconv.Itoa(failAt), func() any {
					var res any
					thrown := catchAll(func() {
						res = c.Tx(jdbctest.Required, func() any { return c.JDBC.BatchUpdateArgs(c.Th, ins, rows) })
					})
					if thrown == nil {
						return res
					}
					jt := java.Caught(thrown)
					counts := jt.GetCause().(jdbc.BatchUpdateThrowable).GetUpdateCounts()
					ok, failed, firstFail := 0, 0, -1
					for i, cnt := range counts {
						if cnt == 1 {
							ok++
						} else if cnt == -3 {
							failed++
							if firstFail < 0 {
								firstFail = i
							}
						}
					}
					return jt.Class_().GetSimpleName() + "|len=" + strconv.Itoa(len(counts)) + "|ok=" + strconv.Itoa(ok) + "|fail=" + strconv.Itoa(failed) + "|firstFail=" + strconv.Itoa(firstFail)
				})
				c.Step("tx-520-survivors-"+strconv.Itoa(failAt), func() any {
					return c.JDBC.QueryForObjectType(c.Th, "SELECT count(*) FROM account WHERE id >= 20000", intClass)
				})
			}
			c.Step("empty-static-batch", func() any {
				return c.JDBC.ExecuteStatementCallback(c.Th, func(th *java.Thread, st *jdbc.Statement) any { return st.ExecuteBatch() })
			})
			c.Step("empty-prepared-batch", func() any {
				return c.JDBC.ExecuteCallback(c.Th, ins, func(th *java.Thread, ps *jdbc.PreparedStatement) any { return ps.ExecuteBatch() })
			})
			c.Step("empty-list-batch", func() any { return c.JDBC.BatchUpdateArgs(c.Th, ins, java.NewArrayList()) })
			c.Step("empty-param-batch", func() any {
				return c.JDBC.BatchUpdateParameterized(c.Th, ins, java.NewArrayList(), 3, func(th *java.Thread, ps *jdbc.PreparedStatement, arg any) {})
			})
			c.Step("exact-multiple-param-batch", func() any {
				ids := boxList(java.BoxInt(30001), java.BoxInt(30002), java.BoxInt(30003), java.BoxInt(30004), java.BoxInt(30005), java.BoxInt(30006))
				return c.JDBC.BatchUpdateParameterized(c.Th, ins, ids, 3, func(th *java.Thread, ps *jdbc.PreparedStatement, arg any) {
					id := *arg.(*int32)
					ps.SetInt(1, id)
					ps.SetString(2, "em"+java.IntToString(id))
					ps.SetBigDecimal(3, one)
				})
			})
		},

		// 3. jdbc/r2-batch-returning-and-multi
		"jdbc/r2-batch-returning-and-multi": func(c *jdbctest.Ctx) {
			c.Step("ps-batch-select-ac", func() any {
				return c.JDBC.BatchUpdateArgs(c.Th, "SELECT id FROM account WHERE id = ?", boxList([]any{java.BoxInt(1)}, []any{java.BoxInt(2)}))
			})
			c.Step("ps-batch-returning-ac", func() any {
				return c.JDBC.BatchUpdateArgs(c.Th, "INSERT INTO audit (what) VALUES (?) RETURNING id", boxList([]any{"ret1"}, []any{"ret2"}))
			})
			c.Step("ps-batch-returning-tx", func() any {
				return c.Tx(jdbctest.Required, func() any {
					return c.JDBC.BatchUpdateArgs(c.Th, "INSERT INTO audit (what) VALUES (?) RETURNING id", boxList([]any{"rettx1"}, []any{"rettx2"}))
				})
			})
			c.Step("static-batch-multi-stmt", func() any {
				return c.JDBC.BatchUpdate(c.Th, []string{
					"INSERT INTO audit (what) VALUES ('ms1'); INSERT INTO audit (what) VALUES ('ms2')",
					"INSERT INTO audit (what) VALUES ('ms3')",
				})
			})
			ds := makePool(pg, "reWriteBatchedInserts=false", "r2-rew-false", 2)
			defer ds.Close()
			jt := jdbc.NewTemplate(ds)
			c.Step("rewrite-false-batch", func() any {
				return jt.BatchUpdateArgs(c.Th, "INSERT INTO audit (what) VALUES (?)", boxList([]any{"rf1"}, []any{"rf2"}))
			})
		},

		// 4. jdbc/r2-binary-threshold-numeric-floats
		"jdbc/r2-binary-threshold-numeric-floats": func(c *jdbctest.Ctx) {
			ds := makePool(pg, "prepareThreshold=5", "r2-bin-num", 1)
			defer ds.Close()
			jt := jdbc.NewTemplate(ds)
			nums := []string{"1.00000000000000000000", "1e-50", "1e50", "NaN", "Infinity", "-Infinity", "-0.0000", "9223372036854775807", "-9223372036854775808"}
			for i, n := range nums {
				sql := "SELECT ?::numeric AS n_" + strconv.Itoa(i)
				var pre, post any
				for iter := 1; iter <= 7; iter++ {
					got := jt.QueryForObjectArgs(c.Th, sql, jdbc.RowMapperFunc(func(_ *java.Thread, rs *jdbc.ResultSet, _ int32) any {
						return r2each(rs,
							func(r *jdbc.ResultSet) any { return java.SAny(r.GetString(1)) },
							func(r *jdbc.ResultSet) any { return java.BoxBool(r.GetBoolean(1)) },
							func(r *jdbc.ResultSet) any { return java.BoxByte(r.GetByte(1)) },
							func(r *jdbc.ResultSet) any { return java.BoxShort(r.GetShort(1)) },
							func(r *jdbc.ResultSet) any { return java.BoxInt(r.GetInt(1)) },
							func(r *jdbc.ResultSet) any { return java.BoxLong(r.GetLong(1)) },
							func(r *jdbc.ResultSet) any { return java.BoxFloat(r.GetFloat(1)) },
							func(r *jdbc.ResultSet) any { return java.BoxDouble(r.GetDouble(1)) },
							func(r *jdbc.ResultSet) any { return r.GetBigDecimal(1) },
							func(r *jdbc.ResultSet) any { return r.GetObject(1) },
						)
					}), []any{n})
					if iter == 1 {
						pre = got
					}
					if iter == 7 {
						post = got
					}
				}
				c.Note("numeric-pre "+n, pre)
				c.Note("numeric-post "+n, post)
			}
			f4s := []string{"NaN", "Infinity", "-Infinity", "-0.0", "1e-40", "3.4028235e38", "0.1", "1e20"}
			for i, f := range f4s {
				sql := "SELECT ?::float4 AS f4_" + strconv.Itoa(i)
				var pre, post any
				for iter := 1; iter <= 7; iter++ {
					got := jt.QueryForObjectArgs(c.Th, sql, jdbc.RowMapperFunc(func(_ *java.Thread, rs *jdbc.ResultSet, _ int32) any {
						return r2each(rs,
							func(r *jdbc.ResultSet) any { return java.SAny(r.GetString(1)) },
							func(r *jdbc.ResultSet) any { return java.BoxBool(r.GetBoolean(1)) },
							func(r *jdbc.ResultSet) any { return java.BoxInt(r.GetInt(1)) },
							func(r *jdbc.ResultSet) any { return java.BoxLong(r.GetLong(1)) },
							func(r *jdbc.ResultSet) any { return java.BoxFloat(r.GetFloat(1)) },
							func(r *jdbc.ResultSet) any { return java.BoxDouble(r.GetDouble(1)) },
							func(r *jdbc.ResultSet) any { return r.GetBigDecimal(1) },
							func(r *jdbc.ResultSet) any { return r.GetObject(1) },
						)
					}), []any{f})
					if iter == 1 {
						pre = got
					}
					if iter == 7 {
						post = got
					}
				}
				c.Note("float4-pre "+f, pre)
				c.Note("float4-post "+f, post)
			}
			f8s := []string{"NaN", "Infinity", "-Infinity", "-0.0", "1e-320", "1.7976931348623157e308", "0.1", "1e20"}
			for i, f := range f8s {
				sql := "SELECT ?::float8 AS f8_" + strconv.Itoa(i)
				var pre, post any
				for iter := 1; iter <= 7; iter++ {
					got := jt.QueryForObjectArgs(c.Th, sql, jdbc.RowMapperFunc(func(_ *java.Thread, rs *jdbc.ResultSet, _ int32) any {
						return r2each(rs,
							func(r *jdbc.ResultSet) any { return java.SAny(r.GetString(1)) },
							func(r *jdbc.ResultSet) any { return java.BoxBool(r.GetBoolean(1)) },
							func(r *jdbc.ResultSet) any { return java.BoxInt(r.GetInt(1)) },
							func(r *jdbc.ResultSet) any { return java.BoxLong(r.GetLong(1)) },
							func(r *jdbc.ResultSet) any { return java.BoxFloat(r.GetFloat(1)) },
							func(r *jdbc.ResultSet) any { return java.BoxDouble(r.GetDouble(1)) },
							func(r *jdbc.ResultSet) any { return r.GetBigDecimal(1) },
							func(r *jdbc.ResultSet) any { return r.GetObject(1) },
						)
					}), []any{f})
					if iter == 1 {
						pre = got
					}
					if iter == 7 {
						post = got
					}
				}
				c.Note("float8-pre "+f, pre)
				c.Note("float8-post "+f, post)
			}
			ints := [][3]string{
				{"int2-min", "int2", "-32768"}, {"int2-max", "int2", "32767"}, {"int2-one", "int2", "1"},
				{"int4-min", "int4", "-2147483648"}, {"int4-max", "int4", "2147483647"}, {"int4-zero", "int4", "0"},
				{"int8-min", "int8", "-9223372036854775808"}, {"int8-max", "int8", "9223372036854775807"},
			}
			for i, row := range ints {
				sql := "SELECT ?::" + row[1] + " AS i_" + strconv.Itoa(i)
				var pre, post any
				for iter := 1; iter <= 7; iter++ {
					got := jt.QueryForObjectArgs(c.Th, sql, jdbc.RowMapperFunc(func(_ *java.Thread, rs *jdbc.ResultSet, _ int32) any {
						return r2each(rs,
							func(r *jdbc.ResultSet) any { return java.SAny(r.GetString(1)) },
							func(r *jdbc.ResultSet) any { return java.BoxBool(r.GetBoolean(1)) },
							func(r *jdbc.ResultSet) any { return java.BoxByte(r.GetByte(1)) },
							func(r *jdbc.ResultSet) any { return java.BoxShort(r.GetShort(1)) },
							func(r *jdbc.ResultSet) any { return java.BoxInt(r.GetInt(1)) },
							func(r *jdbc.ResultSet) any { return java.BoxLong(r.GetLong(1)) },
							func(r *jdbc.ResultSet) any { return java.BoxFloat(r.GetFloat(1)) },
							func(r *jdbc.ResultSet) any { return java.BoxDouble(r.GetDouble(1)) },
							func(r *jdbc.ResultSet) any { return r.GetBigDecimal(1) },
							func(r *jdbc.ResultSet) any { return r.GetObject(1) },
						)
					}), []any{row[2]})
					if iter == 1 {
						pre = got
					}
					if iter == 7 {
						post = got
					}
				}
				c.Note(row[0]+"-pre", pre)
				c.Note(row[0]+"-post", post)
			}
		},

		// 5. jdbc/r2-binary-threshold-temporal
		"jdbc/r2-binary-threshold-temporal": func(c *jdbctest.Ctx) {
			ds := makePool(pg, "prepareThreshold=5", "r2-bin-time", 1)
			defer ds.Close()
			jt := jdbc.NewTemplate(ds)
			tsVals := []string{"2024-03-10 02:30:00", "2024-11-03 01:30:00", "1969-12-31 23:59:59.123456",
				"1883-11-18 12:00:00", "0044-03-15 12:00:00 BC", "infinity", "-infinity", "12345-06-07 08:09:10.123456"}
			for i, v := range tsVals {
				sql := "SELECT ?::timestamp AS ts_" + strconv.Itoa(i)
				var pre, post any
				for iter := 1; iter <= 7; iter++ {
					got := jt.QueryForObjectArgs(c.Th, sql, jdbc.RowMapperFunc(func(_ *java.Thread, rs *jdbc.ResultSet, _ int32) any {
						return r2each(rs,
							func(r *jdbc.ResultSet) any { return java.SAny(r.GetString(1)) },
							func(r *jdbc.ResultSet) any { return r.GetTimestamp(1) },
							func(r *jdbc.ResultSet) any { return java.BoxLong(r.GetTimestamp(1).GetTime()) },
							func(r *jdbc.ResultSet) any { return r.GetDate(1) },
							func(r *jdbc.ResultSet) any { return r.GetTime(1) },
							func(r *jdbc.ResultSet) any { return r.GetObjectClass(1, ldtClass) },
						)
					}), []any{v})
					if iter == 1 {
						pre = got
					}
					if iter == 7 {
						post = got
					}
				}
				c.Note("ts-pre "+v, pre)
				c.Note("ts-post "+v, post)
			}
			tstzVals := []string{"2024-03-10 06:30:00+00", "2024-11-03 05:30:00+00", "2024-11-03 06:30:00+00",
				"1969-12-31 23:59:59.123456+00", "0044-03-15 12:00:00+00 BC", "infinity", "-infinity"}
			for i, v := range tstzVals {
				sql := "SELECT ?::timestamptz AS tz_" + strconv.Itoa(i)
				var pre, post any
				for iter := 1; iter <= 7; iter++ {
					got := jt.QueryForObjectArgs(c.Th, sql, jdbc.RowMapperFunc(func(_ *java.Thread, rs *jdbc.ResultSet, _ int32) any {
						return r2each(rs,
							func(r *jdbc.ResultSet) any { return java.SAny(r.GetString(1)) },
							func(r *jdbc.ResultSet) any { return r.GetTimestamp(1) },
							func(r *jdbc.ResultSet) any { return java.BoxLong(r.GetTimestamp(1).GetTime()) },
							func(r *jdbc.ResultSet) any { return r.GetDate(1) },
							func(r *jdbc.ResultSet) any { return r.GetTime(1) },
							func(r *jdbc.ResultSet) any { return r.GetObjectClass(1, odtClass) },
						)
					}), []any{v})
					if iter == 1 {
						pre = got
					}
					if iter == 7 {
						post = got
					}
				}
				c.Note("tstz-pre "+v, pre)
				c.Note("tstz-post "+v, post)
			}
			dateVals := []string{"infinity", "-infinity", "0044-03-15 BC", "1582-10-04", "1582-10-15", "1969-12-31", "1970-01-01", "12345-06-07"}
			for i, v := range dateVals {
				sql := "SELECT ?::date AS d_" + strconv.Itoa(i)
				var pre, post any
				for iter := 1; iter <= 7; iter++ {
					got := jt.QueryForObjectArgs(c.Th, sql, jdbc.RowMapperFunc(func(_ *java.Thread, rs *jdbc.ResultSet, _ int32) any {
						return r2each(rs,
							func(r *jdbc.ResultSet) any { return java.SAny(r.GetString(1)) },
							func(r *jdbc.ResultSet) any { return r.GetDate(1) },
							func(r *jdbc.ResultSet) any { return java.BoxLong(r.GetDate(1).GetTime()) },
							func(r *jdbc.ResultSet) any { return r.GetTimestamp(1) },
							func(r *jdbc.ResultSet) any { return r.GetObjectClass(1, ldClass) },
						)
					}), []any{v})
					if iter == 1 {
						pre = got
					}
					if iter == 7 {
						post = got
					}
				}
				c.Note("date-pre "+v, pre)
				c.Note("date-post "+v, post)
			}
			timeVals := []string{"00:00:00", "12:34:56.789123", "23:59:59.999999", "24:00:00"}
			for i, v := range timeVals {
				sql := "SELECT ?::time AS tm_" + strconv.Itoa(i)
				var pre, post any
				for iter := 1; iter <= 7; iter++ {
					got := jt.QueryForObjectArgs(c.Th, sql, jdbc.RowMapperFunc(func(_ *java.Thread, rs *jdbc.ResultSet, _ int32) any {
						return r2each(rs,
							func(r *jdbc.ResultSet) any { return java.SAny(r.GetString(1)) },
							func(r *jdbc.ResultSet) any { return r.GetTime(1) },
							func(r *jdbc.ResultSet) any { return java.BoxLong(r.GetTime(1).GetTime()) },
							func(r *jdbc.ResultSet) any { return r.GetTimestamp(1) },
							func(r *jdbc.ResultSet) any { return r.GetObjectClass(1, ltClass) },
						)
					}), []any{v})
					if iter == 1 {
						pre = got
					}
					if iter == 7 {
						post = got
					}
				}
				c.Note("time-pre "+v, pre)
				c.Note("time-post "+v, post)
			}
			timetzVals := []string{"13:45:10.5+02", "00:00:00-05", "24:00:00+00", "12:00:00+05:30:15"}
			for i, v := range timetzVals {
				sql := "SELECT ?::timetz AS ttz_" + strconv.Itoa(i)
				var pre, post any
				for iter := 1; iter <= 7; iter++ {
					got := jt.QueryForObjectArgs(c.Th, sql, jdbc.RowMapperFunc(func(_ *java.Thread, rs *jdbc.ResultSet, _ int32) any {
						return r2each(rs,
							func(r *jdbc.ResultSet) any { return java.SAny(r.GetString(1)) },
							func(r *jdbc.ResultSet) any { return r.GetTime(1) },
							func(r *jdbc.ResultSet) any { return java.BoxLong(r.GetTime(1).GetTime()) },
							func(r *jdbc.ResultSet) any { return r.GetObjectClass(1, otClass) },
						)
					}), []any{v})
					if iter == 1 {
						pre = got
					}
					if iter == 7 {
						post = got
					}
				}
				c.Note("timetz-pre "+v, pre)
				c.Note("timetz-post "+v, post)
			}
		},

		// 6. jdbc/r2-binary-threshold-bytea-uuid-arrays-bool
		"jdbc/r2-binary-threshold-bytea-uuid-arrays-bool": func(c *jdbctest.Ctx) {
			ds := makePool(pg, "prepareThreshold=5", "r2-bin-misc", 1)
			defer ds.Close()
			jt := jdbc.NewTemplate(ds)
			for i, v := range []string{`\x`, `\x00017f80ff`, `\x68656c6c6f`} {
				sql := "SELECT ?::bytea AS b_" + strconv.Itoa(i)
				var pre, post any
				for iter := 1; iter <= 7; iter++ {
					got := jt.QueryForObjectArgs(c.Th, sql, jdbc.RowMapperFunc(func(_ *java.Thread, rs *jdbc.ResultSet, _ int32) any {
						return r2each(rs,
							func(r *jdbc.ResultSet) any { return r.GetBytes(1) },
							func(r *jdbc.ResultSet) any { return java.SAny(r.GetString(1)) },
							func(r *jdbc.ResultSet) any { return r.GetObject(1) },
						)
					}), []any{v})
					if iter == 1 {
						pre = got
					}
					if iter == 7 {
						post = got
					}
				}
				c.Note("bytea-pre "+strconv.Itoa(i), pre)
				c.Note("bytea-post "+strconv.Itoa(i), post)
			}
			for i, v := range []string{"00000000-0000-0000-0000-000000000000", "a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11"} {
				sql := "SELECT ?::uuid AS u_" + strconv.Itoa(i)
				var pre, post any
				for iter := 1; iter <= 7; iter++ {
					got := jt.QueryForObjectArgs(c.Th, sql, jdbc.RowMapperFunc(func(_ *java.Thread, rs *jdbc.ResultSet, _ int32) any {
						return r2each(rs,
							func(r *jdbc.ResultSet) any { return java.SAny(r.GetString(1)) },
							func(r *jdbc.ResultSet) any { return r.GetObject(1) },
							func(r *jdbc.ResultSet) any { return r.GetObjectClass(1, uuidClass) },
						)
					}), []any{v})
					if iter == 1 {
						pre = got
					}
					if iter == 7 {
						post = got
					}
				}
				c.Note("uuid-pre "+strconv.Itoa(i), pre)
				c.Note("uuid-post "+strconv.Itoa(i), post)
			}
			for i := 0; i < 2; i++ {
				b := i == 0
				sql := "SELECT ?::bool AS bo_" + strconv.Itoa(i)
				var pre, post any
				for iter := 1; iter <= 7; iter++ {
					got := jt.QueryForObjectArgs(c.Th, sql, jdbc.RowMapperFunc(func(_ *java.Thread, rs *jdbc.ResultSet, _ int32) any {
						return r2each(rs,
							func(r *jdbc.ResultSet) any { return java.SAny(r.GetString(1)) },
							func(r *jdbc.ResultSet) any { return java.BoxBool(r.GetBoolean(1)) },
							func(r *jdbc.ResultSet) any { return java.BoxInt(r.GetInt(1)) },
							func(r *jdbc.ResultSet) any { return java.BoxByte(r.GetByte(1)) },
							func(r *jdbc.ResultSet) any { return r.GetObject(1) },
						)
					}), []any{java.BoxBool(b)})
					if iter == 1 {
						pre = got
					}
					if iter == 7 {
						post = got
					}
				}
				c.Note("bool-pre "+strconv.FormatBool(b), pre)
				c.Note("bool-post "+strconv.FormatBool(b), post)
			}
			arrays := [][2]string{
				{"int2[]", "{-32768,0,32767,NULL}"}, {"int4[]", "{-2147483648,1,NULL}"},
				{"int8[]", "{9223372036854775807,NULL}"}, {"float4[]", "{0.1,NaN,Infinity,NULL}"},
				{"float8[]", "{0.1,1e20,NaN,NULL}"}, {"text[]", `{a,"b,c",NULL,""}`},
				{"bool[]", "{true,false,NULL}"}, {"numeric[]", "{1.50,NaN,NULL}"},
				{"bytea[]", `{"\\x00ff",NULL}`}, {"int4[]-empty", "{}"},
			}
			for i, a := range arrays {
				pgType := strings.ReplaceAll(a[0], "-empty", "")
				sql := "SELECT ?::" + pgType + " AS arr_" + strconv.Itoa(i)
				var pre, post any
				for iter := 1; iter <= 7; iter++ {
					got := jt.QueryForObjectArgs(c.Th, sql, jdbc.RowMapperFunc(func(_ *java.Thread, rs *jdbc.ResultSet, _ int32) any {
						return r2each(rs,
							func(r *jdbc.ResultSet) any { return java.SAny(r.GetString(1)) },
							func(r *jdbc.ResultSet) any { return java.Str(r.GetObject(1)) },
						)
					}), []any{a[1]})
					if iter == 1 {
						pre = got
					}
					if iter == 7 {
						post = got
					}
				}
				c.Note("arr-pre "+a[0], pre)
				c.Note("arr-post "+a[0], post)
			}
			// Dedicated pools
			func() {
				d := makePool(pg, "prepareThreshold=1", "r2-pt1", 1)
				defer d.Close()
				t := jdbc.NewTemplate(d)
				out := java.NewArrayList()
				for i := 1; i <= 3; i++ {
					out.Add(t.QueryForObjectArgs(c.Th, "SELECT ?::float8", jdbc.RowMapperFunc(func(_ *java.Thread, rs *jdbc.ResultSet, _ int32) any {
						return rs.GetString(1)
					}), []any{"1e20"}))
				}
				c.Note("pt1-float8", out)
			}()
			func() {
				d := makePool(pg, "prepareThreshold=0", "r2-pt0", 1)
				defer d.Close()
				t := jdbc.NewTemplate(d)
				out := java.NewArrayList()
				for i := 1; i <= 7; i++ {
					out.Add(t.QueryForObjectArgs(c.Th, "SELECT ?::float8", jdbc.RowMapperFunc(func(_ *java.Thread, rs *jdbc.ResultSet, _ int32) any {
						return rs.GetString(1)
					}), []any{"1e20"}))
				}
				c.Note("pt0-float8", out)
			}()
			func() {
				d := makePool(pg, "binaryTransfer=false&prepareThreshold=1", "r2-btf", 1)
				defer d.Close()
				t := jdbc.NewTemplate(d)
				out := java.NewArrayList()
				for i := 1; i <= 4; i++ {
					out.Add(t.QueryForObjectArgs(c.Th, "SELECT ?::float8", jdbc.RowMapperFunc(func(_ *java.Thread, rs *jdbc.ResultSet, _ int32) any {
						return rs.GetString(1)
					}), []any{"1e20"}))
				}
				c.Note("btfalse-float8", out)
			}()
			func() {
				d := makePool(pg, "prepareThreshold=2&preparedStatementCacheQueries=2", "r2-lru", 1)
				defer d.Close()
				t := jdbc.NewTemplate(d)
				q1 := "SELECT ?::float8 AS q1"
				mStr := jdbc.RowMapperFunc(func(_ *java.Thread, rs *jdbc.ResultSet, _ int32) any { return rs.GetString(1) })
				mInt := jdbc.RowMapperFunc(func(_ *java.Thread, rs *jdbc.ResultSet, _ int32) any { return java.BoxInt(rs.GetInt(1)) })
				t.QueryForObjectArgs(c.Th, q1, mStr, []any{"1e20"})
				t.QueryForObjectArgs(c.Th, q1, mStr, []any{"1e20"})
				q1Warm := t.QueryForObjectArgs(c.Th, q1, mStr, []any{"1e20"})
				t.QueryForObjectArgs(c.Th, "SELECT ?::int AS q2", mInt, []any{java.BoxInt(1)})
				t.QueryForObjectArgs(c.Th, "SELECT ?::int AS q3", mInt, []any{java.BoxInt(2)})
				q1After := t.QueryForObjectArgs(c.Th, q1, mStr, []any{"1e20"})
				c.Note("lru-eviction", boxList(q1Warm, q1After))
			}()
		},

		// 7. jdbc/r2-pool-session-state-and-thread-bag
		"jdbc/r2-pool-session-state-and-thread-bag": func(c *jdbctest.Ctx) {
			ds := makePool(pg, "", "r2-bag", 2)
			defer ds.Close()
			c1 := ds.GetConnection(c.Th)
			c2 := ds.GetConnection(c.Th)
			c1.Close()
			c2.Close()

			c.Step("threadA-set-state", func() any {
				con := ds.GetConnection(c.Th)
				defer con.Close()
				st := con.CreateStatement()
				defer st.Close()
				st.Execute("SET work_mem = '16MB'")
				st.Execute("CREATE TEMP TABLE r2_tmp (v int)")
				st.Execute("INSERT INTO r2_tmp VALUES (77)")
				st.Execute("SELECT pg_advisory_lock(99911)")
				return "set"
			})
			c.Step("threadB-check", func() any {
				var res any
				c.OnNewThread(func(th *java.Thread) {
					con := ds.GetConnection(th)
					defer con.Close()
					st := con.CreateStatement()
					defer st.Close()
					rs1 := st.ExecuteQuery("SHOW work_mem")
					rs1.Next()
					wm := rs1.GetString(1)
					rs1.Close()
					rs2 := st.ExecuteQuery("SELECT pg_try_advisory_lock(99911)")
					rs2.Next()
					tryLock := rs2.GetBoolean(1)
					rs2.Close()
					if tryLock {
						st.Execute("SELECT pg_advisory_unlock(99911)")
					}
					res = wm + "|tryLock=" + strconv.FormatBool(tryLock)
				})
				return res
			})
			c.Step("threadA-reborrow", func() any {
				con := ds.GetConnection(c.Th)
				defer con.Close()
				st := con.CreateStatement()
				defer st.Close()
				rs1 := st.ExecuteQuery("SHOW work_mem")
				rs1.Next()
				wm := rs1.GetString(1)
				rs1.Close()
				rs2 := st.ExecuteQuery("SELECT v FROM r2_tmp")
				rs2.Next()
				tmpVal := rs2.GetInt(1)
				rs2.Close()
				rs3 := st.ExecuteQuery("SELECT pg_advisory_unlock(99911)")
				rs3.Next()
				unlocked := rs3.GetBoolean(1)
				rs3.Close()
				st.Execute("DROP TABLE r2_tmp")
				st.Execute("RESET work_mem")
				return wm + "|tmp=" + java.IntToString(tmpVal) + "|unlocked=" + strconv.FormatBool(unlocked)
			})

			ds1 := makePool(pg, "", "r2-dirty", 1)
			defer ds1.Close()
			c.Step("dirty-uncommitted", func() any {
				func() {
					con := ds1.GetConnection(c.Th)
					defer con.Close()
					con.SetAutoCommit(false)
					st := con.CreateStatement()
					defer st.Close()
					st.ExecuteUpdate("INSERT INTO audit (what) VALUES ('dirty-uncommitted')")
				}()
				con := ds1.GetConnection(c.Th)
				defer con.Close()
				return "ac=" + strconv.FormatBool(con.GetAutoCommit())
			})
			c.Step("dirty-aborted-tx", func() any {
				func() {
					con := ds1.GetConnection(c.Th)
					defer con.Close()
					con.SetAutoCommit(false)
					st := con.CreateStatement()
					defer st.Close()
					catchAll(func() { st.ExecuteUpdate("INSERT INTO account (id, owner, balance) VALUES (1, 'dup', 1)") })
				}()
				con := ds1.GetConnection(c.Th)
				defer con.Close()
				st := con.CreateStatement()
				defer st.Close()
				rs := st.ExecuteQuery("SELECT 42")
				defer rs.Close()
				rs.Next()
				return "ac=" + strconv.FormatBool(con.GetAutoCommit()) + "|val=" + java.IntToString(rs.GetInt(1))
			})
			c.Step("dirty-readonly-midtx", func() any {
				con := ds1.GetConnection(c.Th)
				defer con.Close()
				con.SetAutoCommit(false)
				st := con.CreateStatement()
				defer st.Close()
				st.ExecuteUpdate("INSERT INTO audit (what) VALUES ('ro-mid')")
				con.SetReadOnly(true)
				return "no-err"
			})
			c.Step("dirty-readonly-restore", func() any {
				func() {
					con := ds1.GetConnection(c.Th)
					defer con.Close()
					con.SetReadOnly(true)
					con.SetAutoCommit(false)
					st := con.CreateStatement()
					defer st.Close()
					rs := st.ExecuteQuery("SELECT 1")
					rs.Next()
					rs.Close()
				}()
				con := ds1.GetConnection(c.Th)
				defer con.Close()
				st := con.CreateStatement()
				defer st.Close()
				ro := con.IsReadOnly()
				n := st.ExecuteUpdate("INSERT INTO audit (what) VALUES ('after-ro-restore')")
				return "ro=" + strconv.FormatBool(ro) + "|ins=" + java.IntToString(n)
			})
			c.Step("dirty-isolation-restore", func() any {
				func() {
					con := ds1.GetConnection(c.Th)
					defer con.Close()
					con.SetTransactionIsolation(8)
				}()
				con := ds1.GetConnection(c.Th)
				defer con.Close()
				return java.BoxInt(con.GetTransactionIsolation())
			})
			c.Step("dirty-readonly-toggle-uncommitted", func() any {
				con := ds1.GetConnection(c.Th)
				defer con.Close()
				con.SetAutoCommit(false)
				con.SetReadOnly(true)
				con.SetReadOnly(false)
				st := con.CreateStatement()
				defer st.Close()
				st.ExecuteUpdate("INSERT INTO audit (what) VALUES ('ro-toggle-rollback')")
				return "closed"
			})
			c.Step("dirty-raw-begin-autocommit", func() any {
				func() {
					con := ds1.GetConnection(c.Th)
					defer con.Close()
					st := con.CreateStatement()
					defer st.Close()
					st.Execute("BEGIN")
					st.ExecuteUpdate("INSERT INTO audit (what) VALUES ('raw-begin')")
				}()
				con := ds1.GetConnection(c.Th)
				defer con.Close()
				st := con.CreateStatement()
				defer st.Close()
				st.Execute("ROLLBACK")
				return "after-raw-begin"
			})
			c.Peer("peer-audit", "SELECT what FROM audit ORDER BY id")
		},

		// 13. jdbc/r2-exception-translation-exhaustive
		"jdbc/r2-exception-translation-exhaustive": func(c *jdbctest.Ctx) {
			type tc struct {
				name string
				fn   func()
			}
			cases := []tc{
				{"23505-dup", func() { c.JDBC.Update(c.Th, "INSERT INTO account (id, owner, balance) VALUES (1, 'dup', 1)") }},
				{"23503-fk", func() { c.JDBC.Update(c.Th, "INSERT INTO entry (account_id, amount) VALUES (999, 1)") }},
				{"23502-notnull", func() { c.JDBC.Update(c.Th, "INSERT INTO account (id, owner, balance) VALUES (99, NULL, 1)") }},
				{"23514-check", func() { c.JDBC.Update(c.Th, "INSERT INTO account (id, owner, balance) VALUES (99, 'neg', -5)") }},
				{"22001-trunc", func() {
					c.JDBC.Update(c.Th, "INSERT INTO entry (account_id, amount, memo) VALUES (1, 1, '123456789012345678901')")
				}},
				{"22003-range", func() { c.JDBC.Update(c.Th, "UPDATE typed SET c_int2 = 40000 WHERE id = 1") }},
				{"22012-div0", func() { c.JDBC.QueryForObjectType(c.Th, "SELECT 1 / 0", intClass) }},
				{"22P02-syntax", func() { c.JDBC.QueryForObjectType(c.Th, "SELECT 'abc'::int", intClass) }},
				{"42601-grammar", func() { c.JDBC.QueryForList(c.Th, "SELECT FROM WHERE") }},
				{"42P01-table", func() { c.JDBC.QueryForList(c.Th, "SELECT * FROM no_such_table_r2") }},
				{"42703-column", func() { c.JDBC.QueryForList(c.Th, "SELECT no_such_col FROM account") }},
				{"42883-func", func() { c.JDBC.QueryForList(c.Th, "SELECT no_such_func_r2(1)") }},
				{"42501-priv", func() {
					c.JDBC.Execute(c.Th, "DO $$ BEGIN RAISE EXCEPTION 'permission denied' USING ERRCODE = '42501'; END $$")
				}},
				{"40001-ser", func() {
					c.JDBC.Execute(c.Th, "DO $$ BEGIN RAISE EXCEPTION 'could not serialize' USING ERRCODE = '40001'; END $$")
				}},
				{"40P01-deadlock", func() {
					c.JDBC.Execute(c.Th, "DO $$ BEGIN RAISE EXCEPTION 'deadlock detected' USING ERRCODE = '40P01'; END $$")
				}},
				{"57014-cancel", func() {
					c.JDBC.Execute(c.Th, "DO $$ BEGIN RAISE EXCEPTION 'canceling statement' USING ERRCODE = '57014'; END $$")
				}},
				{"P0001-custom", func() {
					c.JDBC.Execute(c.Th, "DO $$ BEGIN RAISE EXCEPTION 'my custom error' USING ERRCODE = 'P0001'; END $$")
				}},
				{"25006-readonly", func() {
					c.Tx(jdbctest.ReadOnly, func() any {
						c.JDBC.Update(c.Th, "INSERT INTO audit (what) VALUES ('ro')")
						return nil
					})
				}},
				{"53300-res", func() {
					c.JDBC.Execute(c.Th, "DO $$ BEGIN RAISE EXCEPTION 'too many connections' USING ERRCODE = '53300'; END $$")
				}},
				{"54000-limit", func() {
					c.JDBC.Execute(c.Th, "DO $$ BEGIN RAISE EXCEPTION 'program limit exceeded' USING ERRCODE = '54000'; END $$")
				}},
			}
			for _, x := range cases {
				c.Step(x.name, func() any {
					thrown := catchAll(x.fn)
					if thrown == nil {
						return "no-error"
					}
					ex := java.Caught(thrown).(interface {
						java.Throwable
						GetMostSpecificCause() java.Throwable
					})
					info := java.NewArrayList()
					info.Add(ex.Class_().GetName())
					info.Add(java.SAny(ex.GetMessage()))
					msc := ex.GetMostSpecificCause()
					info.Add(msc.Class_().GetName())
					info.Add(java.SAny(msc.GetMessage()))
					if sq, ok := ex.GetCause().(jdbc.SQLThrowable); ok {
						info.Add("state=" + strOrNull(sq.GetSQLState()) + ",code=" + java.IntToString(sq.GetErrorCode()))
					}
					if b, ok := ex.(jdbc.BadSqlGrammarThrowable); ok {
						info.Add("sql=" + strOrNull(b.GetSql()))
					} else if u, ok := ex.(jdbc.UncategorizedSQLThrowable); ok {
						info.Add("sql=" + strOrNull(u.GetSql()))
					}
					return info
				})
			}
			c.Step("55P03-nowait", func() any {
				locked := make(chan struct{})
				release := make(chan struct{})
				var wg sync.WaitGroup
				wg.Add(1)
				go func() {
					defer wg.Done()
					th2 := java.NewThread(c.Th.Context(), "holder")
					catchAll(func() {
						c2 := *c
						c2.Th = th2
						c2.Tx(jdbctest.Required, func() any {
							c2.JDBC.QueryForObjectType(th2, "SELECT id FROM account WHERE id = 1 FOR UPDATE", intClass)
							close(locked)
							<-release
							return nil
						})
					})
				}()
				<-locked
				defer func() { close(release); wg.Wait() }()
				return c.Tx(jdbctest.Required, func() any {
					return c.JDBC.QueryForObjectType(c.Th, "SELECT id FROM account WHERE id = 1 FOR UPDATE NOWAIT", intClass)
				})
			})
		},

		// 14. jdbc/r2-bean-property-row-mapper-edges
		"jdbc/r2-bean-property-row-mapper-edges": func(c *jdbctest.Ctx) {
			c.Step("bprm-acronym-underscore", func() any {
				return c.JDBC.QueryForObject(c.Th, "SELECT 1 AS id, 'u1' AS user_i_d, 'p1' AS a_prop, true AS active_flag, 'OPEN' AS status",
					jdbc.BeanPropertyRowMapper(acronymBeanClass))
			})
			c.Step("bprm-acronym-flat", func() any {
				return c.JDBC.QueryForObject(c.Th, `SELECT 2 AS ID, 'u2' AS USERID, 'p2' AS "a prop", false AS activeflag, 1 AS status`,
					jdbc.BeanPropertyRowMapper(acronymBeanClass))
			})
			c.Step("bprm-optional-present", func() any {
				return c.JDBC.QueryForObject(c.Th, "SELECT 3 AS id, 'hello' AS note",
					jdbc.BeanPropertyRowMapper(acronymBeanClass))
			})
			c.Step("bprm-optional-null", func() any {
				return c.JDBC.QueryForObject(c.Th, "SELECT 4 AS id, NULL::text AS note",
					jdbc.BeanPropertyRowMapper(acronymBeanClass))
			})
			c.Step("bprm-prim-null-default", func() any {
				return c.JDBC.QueryForObject(c.Th, "SELECT NULL::int AS id, 'x' AS owner_name",
					jdbc.BeanPropertyRowMapper(simpleBeanClass))
			})
			defaulted := jdbc.NewBeanPropertyMapperClass(simpleBeanClass)
			defaulted.SetPrimitivesDefaultedForNullValue(true)
			c.Step("bprm-prim-null-defaulted", func() any {
				return c.JDBC.QueryForObject(c.Th, "SELECT NULL::int AS id, 'x' AS owner_name, NULL::bool AS flag", defaulted)
			})
			c.Step("bprm-fully-populated-missing", func() any {
				return c.JDBC.QueryForObject(c.Th, "SELECT 5 AS id, 'ok' AS owner_name",
					jdbc.BeanPropertyRowMapperChecked(simpleBeanClass, true))
			})
			c.Step("bprm-fully-populated-ok", func() any {
				return c.JDBC.QueryForObject(c.Th, "SELECT 5 AS id, 'ok' AS owner_name, 'PENDING' AS status, true AS flag",
					jdbc.BeanPropertyRowMapperChecked(simpleBeanClass, true))
			})
			c.Step("bprm-enum-whitespace", func() any {
				return c.JDBC.QueryForObject(c.Th, "SELECT 1 AS id, ' CLOSED ' AS status", jdbc.BeanPropertyRowMapper(simpleBeanClass))
			})
			c.Step("bprm-enum-empty", func() any {
				return c.JDBC.QueryForObject(c.Th, "SELECT 1 AS id, '' AS status", jdbc.BeanPropertyRowMapper(simpleBeanClass))
			})
			c.Step("bprm-enum-null", func() any {
				return c.JDBC.QueryForObject(c.Th, "SELECT 1 AS id, NULL::text AS status", jdbc.BeanPropertyRowMapper(simpleBeanClass))
			})
			c.Step("bprm-enum-invalid", func() any {
				return c.JDBC.QueryForObject(c.Th, "SELECT 1 AS id, 'NOPE' AS status", jdbc.BeanPropertyRowMapper(simpleBeanClass))
			})
			c.Step("bprm-enum-ordinal-ok", func() any {
				return c.JDBC.QueryForObject(c.Th, "SELECT 1 AS id, 2 AS status", jdbc.BeanPropertyRowMapper(simpleBeanClass))
			})
			c.Step("bprm-enum-ordinal-neg", func() any {
				return c.JDBC.QueryForObject(c.Th, "SELECT 1 AS id, -1 AS status", jdbc.BeanPropertyRowMapper(simpleBeanClass))
			})
			c.Step("bprm-enum-ordinal-oob", func() any {
				return c.JDBC.QueryForObject(c.Th, "SELECT 1 AS id, 9 AS status", jdbc.BeanPropertyRowMapper(simpleBeanClass))
			})
			c.Step("sprm-record-underscore", func() any {
				return c.JDBC.QueryForObject(c.Th, "SELECT 10 AS item_id, 'widget' AS item_name, 'OPEN' AS status",
					jdbc.SimplePropertyRowMapper(simpleRecordClass))
			})
			c.Step("sprm-record-camel", func() any {
				return c.JDBC.QueryForObject(c.Th, "SELECT 11 AS itemId, 'gadget' AS itemName, 'CLOSED' AS status",
					jdbc.SimplePropertyRowMapper(simpleRecordClass))
			})
			c.Step("sprm-record-prim-null", func() any {
				return c.JDBC.QueryForObject(c.Th, "SELECT NULL::int AS item_id, 'x' AS item_name, 'OPEN' AS status",
					jdbc.SimplePropertyRowMapper(simpleRecordClass))
			})
			c.Step("sprm-record-optional", func() any {
				return c.JDBC.QueryForObject(c.Th, "SELECT 12 AS item_id, 'opt' AS item_name, 'PENDING' AS status, 't1' AS tag",
					jdbc.SimplePropertyRowMapper(itemRecordClass))
			})
			c.Step("sprm-record-optional-null", func() any {
				return c.JDBC.QueryForObject(c.Th, "SELECT 13 AS item_id, 'opt2' AS item_name, 'OPEN' AS status, NULL::text AS tag",
					jdbc.SimplePropertyRowMapper(itemRecordClass))
			})
		},

		// 15. jdbc/r2-single-column-and-query-for-map-edges
		"jdbc/r2-single-column-and-query-for-map-edges": func(c *jdbctest.Ctx) {
			c.Step("sc-int-to-long", func() any { return c.JDBC.QueryForObject(c.Th, "SELECT 42", jdbc.SingleColumnRowMapper(longClass)) })
			c.Step("sc-int-to-byte-ok", func() any { return c.JDBC.QueryForObject(c.Th, "SELECT 127", jdbc.SingleColumnRowMapper(byteClass)) })
			c.Step("sc-int-to-byte-overflow", func() any { return c.JDBC.QueryForObject(c.Th, "SELECT 128", jdbc.SingleColumnRowMapper(byteClass)) })
			c.Step("sc-int-to-bigdec", func() any { return c.JDBC.QueryForObject(c.Th, "SELECT 42", jdbc.SingleColumnRowMapper(bigDecClass)) })
			c.Step("sc-int-to-bigint", func() any { return c.JDBC.QueryForObject(c.Th, "SELECT 42", jdbc.SingleColumnRowMapper(bigIntClass)) })
			c.Step("sc-text-to-uuid", func() any {
				return c.JDBC.QueryForObject(c.Th, "SELECT 'a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11'::text", jdbc.SingleColumnRowMapper(uuidClass))
			})
			c.Step("sc-text-to-enum", func() any {
				return c.JDBC.QueryForObject(c.Th, "SELECT 'CLOSED'::text", jdbc.SingleColumnRowMapper(statusEnumClass))
			})
			c.Step("sc-date-to-instant", func() any {
				return c.JDBC.QueryForObject(c.Th, "SELECT '2024-03-01'::date", jdbc.SingleColumnRowMapper(instantClass))
			})
			c.Step("sc-time-to-instant", func() any {
				return c.JDBC.QueryForObject(c.Th, "SELECT '10:00:00'::time", jdbc.SingleColumnRowMapper(instantClass))
			})
			c.Step("sc-ts-to-instant", func() any {
				return c.JDBC.QueryForObject(c.Th, "SELECT '2024-03-01 10:00:00'::timestamp", jdbc.SingleColumnRowMapper(instantClass))
			})
			c.Step("sc-bytea-to-string", func() any {
				return c.JDBC.QueryForObject(c.Th, `SELECT '\x6162'::bytea`, jdbc.SingleColumnRowMapper(stringClass))
			})

			c.Step("qfo-0-rows", func() any { return c.JDBC.QueryForObjectType(c.Th, "SELECT id FROM account WHERE id = 999", intClass) })
			c.Step("qfo-1-null", func() any {
				return c.JDBC.QueryForObjectType(c.Th, "SELECT note FROM account WHERE id = 1", stringClass)
			})
			c.Step("qfo-2-rows", func() any {
				return c.JDBC.QueryForObjectType(c.Th, "SELECT id FROM account WHERE id IN (1, 2)", intClass)
			})
			c.Step("qfo-2-cols", func() any {
				return c.JDBC.QueryForObjectType(c.Th, "SELECT id, owner FROM account WHERE id = 1", intClass)
			})

			m1 := c.JDBC.QueryForMap(c.Th, `SELECT id AS "AcctId", owner AS acct_owner FROM account WHERE id = 1`)
			c.Note("qfm-keys", java.NewArrayListOf(m1.KeySet()))
			c.Note("qfm-lookups", boxList(m1.Get("AcctId"), m1.Get("acctid"), m1.Get("ACCTID"), java.BoxBool(m1.ContainsKey("ACCT_OWNER"))))
			c.Step("qfm-dup-same", func() any { return c.JDBC.QueryForMap(c.Th, "SELECT 1 AS dup, 2 AS dup") })
			c.Step("qfm-dup-case", func() any { return c.JDBC.QueryForMap(c.Th, `SELECT 1 AS a, 2 AS "A"`) })
			c.Step("rsmd-label-vs-name", func() any {
				return c.JDBC.QueryExtract(c.Th, `SELECT id AS acct_id, owner AS "OwnerName" FROM account WHERE id = 1`,
					jdbc.ResultSetExtractorFunc(func(_ *java.Thread, rs *jdbc.ResultSet) any {
						md := rs.GetMetaData()
						return boxList(md.GetColumnLabel(1), md.GetColumnName(1), md.GetColumnLabel(2), md.GetColumnName(2))
					}))
			})
		},

		// 16. jdbc/r2-named-params-parsing-and-expansion
		"jdbc/r2-named-params-parsing-and-expansion": func(c *jdbctest.Ctx) {
			base := java.NewLinkedHashMap()
			base.Put("a", java.BoxInt(10))
			base.Put("b", "hi")
			c.Step("quotes-and-comments", func() any {
				return c.Named.QueryForObjectTypeMap(c.Th, "SELECT ':a' || ''' :a ''' || /* :a */ :b -- :a\n || :a::text", base, stringClass)
			})
			c.Step("double-quoted-ident", func() any {
				return c.Named.QueryForObjectTypeMap(c.Th, `SELECT :a AS ":b"`, base, intClass)
			})
			c.Step("dollar-quote", func() any {
				return c.Named.QueryForObjectTypeMap(c.Th, "SELECT $$:a$$ || :b", base, stringClass)
			})
			c.Step("dollar-tag-quote", func() any {
				return c.Named.QueryForObjectTypeMap(c.Th, "SELECT $tag$:a$tag$ || :b", base, stringClass)
			})
			c.Step("casts-and-braced", func() any {
				return c.Named.QueryForObjectTypeMap(c.Th, "SELECT (:a)::int + :{a}::numeric(10,2)", base, bigDecClass)
			})
			c.Step("escaped-colon", func() any {
				return c.Named.QueryForObjectTypeMap(c.Th, `SELECT '\:a' || :b`, base, stringClass)
			})
			c.Step("escaped-colon-unquoted", func() any {
				return c.Named.QueryForObjectTypeMap(c.Th, "SELECT :a + 1 /* end */", base, intClass)
			})
			c.Step("jsonb-ops-with-named", func() any {
				return c.Named.QueryForObjectTypeMap(c.Th,
					`SELECT ('{"k":1}'::jsonb ?? 'k')::text || '|' || ('{"k":1}'::jsonb ?| ARRAY['k'])::text || '|' || ('{"k":1}'::jsonb ?& ARRAY['k'])::text || '|' || :b`,
					base, stringClass)
			})
			c.Step("ampersand-param", func() any { return c.Named.QueryForObjectTypeMap(c.Th, "SELECT &a + 5", base, intClass) })
			c.Step("invalid-braced-colon", func() any { return c.Named.QueryForObjectTypeMap(c.Th, "SELECT :{a:b}", base, intClass) })
			c.Step("unterminated-braced", func() any { return c.Named.QueryForObjectTypeMap(c.Th, "SELECT :{a", base, intClass) })

			oneMap := func(k string, v any) java.Map {
				m := java.NewLinkedHashMap()
				m.Put(k, v)
				return m
			}
			c.Step("in-list", func() any {
				return c.Named.QueryForListTypeMap(c.Th, "SELECT id FROM account WHERE id IN (:ids) ORDER BY id",
					oneMap("ids", boxList(java.BoxInt(1), java.BoxInt(3))), intClass)
			})
			idSet := java.NewLinkedHashSet()
			idSet.Add(java.BoxInt(2))
			idSet.Add(java.BoxInt(3))
			c.Step("in-set", func() any {
				return c.Named.QueryForListTypeMap(c.Th, "SELECT id FROM account WHERE id IN (:ids) ORDER BY id",
					oneMap("ids", idSet), intClass)
			})
			c.Step("in-empty", func() any {
				return c.Named.QueryForListTypeMap(c.Th, "SELECT id FROM account WHERE id IN (:ids)",
					oneMap("ids", java.NewArrayList()), intClass)
			})
			c.Step("in-tuples-array", func() any {
				return c.Named.QueryForListTypeMap(c.Th, "SELECT id FROM account WHERE (id, owner) IN (:pairs) ORDER BY id",
					oneMap("pairs", boxList([]any{java.BoxInt(1), "alice"}, []any{java.BoxInt(3), "carol"})), intClass)
			})
			c.Step("in-nested-lists", func() any {
				return c.Named.QueryForListTypeMap(c.Th, "SELECT id FROM account WHERE (id, owner) IN (:pairs) ORDER BY id",
					oneMap("pairs", java.ListOf([]any{java.ListOf([]any{java.BoxInt(1), "alice"}), java.ListOf([]any{java.BoxInt(2), "bob"})})), intClass)
			})

			typedNulls := jdbc.NewMapSqlParameterSource().
				AddValueType("ni", nil, jdbc.TypesInteger).
				AddValueType("nd", nil, jdbc.TypesDate).
				AddValueType("nv", nil, jdbc.TypesVarchar).
				AddValueType("nb", nil, jdbc.TypesBinary).
				AddValueType("nn", nil, jdbc.TypesNumeric).
				AddValueType("no", nil, jdbc.TypesOther)
			c.Step("typed-nulls-source", func() any {
				return c.Named.QueryForObjectType(c.Th,
					"SELECT pg_typeof(:ni)::text || '|' || pg_typeof(:nd)::text || '|' || pg_typeof(:nv)::text || '|' || pg_typeof(:nb)::text || '|' || pg_typeof(:nn)::text || '|' || coalesce(:no::text, 'NULL')",
					typedNulls, stringClass)
			})
			c.Step("spv-in-map", func() any {
				return c.Named.QueryForObjectTypeMap(c.Th,
					"SELECT pg_typeof(:x)::text || '|' || coalesce(:x::text, 'NULL')",
					oneMap("x", jdbc.NewSqlParameterValue(jdbc.TypesNumeric, nil)), stringClass)
			})

			inner := &NestedInner{label: "sub", count: java.BoxInt(3)}
			inner.SetSelf(inner)
			fullBean := &NestedOuter{
				id: java.BoxInt(7), title: "ok", when: java.LocalDateOf(2024, 5, 1),
				amount: java.NewBigDecimalString("9.50"), status: statusOpen, inner: inner,
			}
			fullBean.SetSelf(fullBean)
			c.Step("bean-nested-full", func() any {
				return c.Named.QueryForObjectType(c.Th,
					"SELECT :id || '|' || :title || '|' || :when::text || '|' || :amount::text || '|' || :inner.label || '|' || :inner.count",
					jdbc.NewBeanPropertySqlParameterSource(fullBean), stringClass)
			})
			nullBean := &NestedOuter{title: java.NullString}
			nullBean.SetSelf(nullBean)
			c.Step("bean-null-props", func() any {
				return c.Named.QueryForObjectType(c.Th,
					"SELECT pg_typeof(:id)::text || '|' || pg_typeof(:title)::text || '|' || pg_typeof(:when)::text || '|' || pg_typeof(:amount)::text",
					jdbc.NewBeanPropertySqlParameterSource(nullBean), stringClass)
			})
			c.Step("bean-null-intermediate", func() any {
				return c.Named.QueryForObjectType(c.Th, "SELECT coalesce(:inner.label, 'none')",
					jdbc.NewBeanPropertySqlParameterSource(nullBean), stringClass)
			})
		},

		// 17. jdbc/r2-simple-jdbc-insert-edges
		"jdbc/r2-simple-jdbc-insert-edges": func(c *jdbctest.Ctx) {
			oneMap := func(k string, v any) java.Map {
				m := java.NewLinkedHashMap()
				m.Put(k, v)
				return m
			}
			noMeta := jdbc.NewSimpleJdbcInsert(c.DS).
				WithTableName("audit").
				WithoutTableColumnMetaDataAccess().
				UsingColumns([]string{"what"}).
				UsingGeneratedKeyColumns([]string{"id"})
			c.Step("sji-no-meta-key", func() any { return noMeta.ExecuteAndReturnKey(c.Th, oneMap("what", "nm1")) })
			c.Step("sji-no-meta-holder", func() any { return noMeta.ExecuteAndReturnKeyHolder(c.Th, oneMap("what", "nm2")).GetKeys() })

			sideIns := jdbc.NewSimpleJdbcInsert(c.DS).
				WithSchemaName("side").
				WithTableName("only_here").
				UsingColumns([]string{"label"}).
				UsingGeneratedKeyColumns([]string{"id"}).
				UsingQuotedIdentifiers()
			c.Step("sji-side-key", func() any { return sideIns.ExecuteAndReturnKey(c.Th, oneMap("label", "s1")) })
			c.Step("sji-side-batch-maps", func() any {
				return sideIns.ExecuteBatch(c.Th, []java.Map{oneMap("label", "sb1"), oneMap("label", "sb2")})
			})

			gadgetIns := jdbc.NewSimpleJdbcInsert(c.DS).
				WithTableName("gadget").
				UsingGeneratedKeyColumns([]string{"id"})
			gRow := java.NewLinkedHashMap()
			gRow.Put("NAME", "gizmo")
			gRow.Put("extra_ignored_col", "ignored")
			c.Step("sji-gadget-mixed-case", func() any { return gadgetIns.ExecuteAndReturnKey(c.Th, gRow) })

			auditBatch := jdbc.NewSimpleJdbcInsert(c.DS).
				WithTableName("audit").
				UsingGeneratedKeyColumns([]string{"id"})
			srcs := []jdbc.SqlParameterSource{
				jdbc.NewMapSqlParameterSourceValue("what", "bs1"),
				jdbc.NewMapSqlParameterSourceValue("what", "bs2"),
			}
			c.Step("sji-batch-sources", func() any { return auditBatch.ExecuteBatchSources(c.Th, srcs) })

			c.Step("sji-mutate-after-compile", func() any { auditBatch.SetTableName("other"); return "no-err" })
			c.Step("sji-no-table", func() any { jdbc.NewSimpleJdbcInsert(c.DS).Compile(c.Th); return "no-err" })
			c.Step("sji-key-in-columns", func() any {
				return jdbc.NewSimpleJdbcInsert(c.DS).
					WithTableName("audit").
					UsingColumns([]string{"id", "what"}).
					UsingGeneratedKeyColumns([]string{"id"}).
					ExecuteAndReturnKey(c.Th, oneMap("what", "kic"))
			})
		},

		// 18. jdbc/r2-jdbc-client-edges
		"jdbc/r2-jdbc-client-edges": func(c *jdbctest.Ctx) {
			c.Step("jc-param-out-of-order", func() any {
				return c.Client.Sql("SELECT ?::int || ':' || ?::text").ParamIndex(2, "two").ParamIndex(1, java.BoxInt(1)).QueryClass(stringClass).Single(c.Th)
			})
			c.Step("jc-param-sparse", func() any {
				return c.Client.Sql("SELECT coalesce(?::text, 'N1') || ':' || coalesce(?::text, 'N2') || ':' || ?::text").ParamIndex(3, "three").QueryClass(stringClass).Single(c.Th)
			})
			c.Step("jc-param-index-type", func() any {
				return c.Client.Sql("SELECT pg_typeof(?)::text || ':' || coalesce(?::text, 'NULL')").
					ParamIndexType(1, nil, jdbc.TypesInteger).ParamIndexType(2, nil, jdbc.TypesVarchar).QueryClass(stringClass).Single(c.Th)
			})
			c.Step("jc-params-list", func() any {
				return c.Client.Sql("SELECT ?::int + ?::int").ParamsList(boxList(java.BoxInt(10), java.BoxInt(20))).QueryClass(intClass).Single(c.Th)
			})
			c.Step("jc-param-name-type", func() any {
				return c.Client.Sql("SELECT pg_typeof(:v)::text").ParamNameType("v", nil, jdbc.TypesDate).QueryClass(stringClass).Single(c.Th)
			})
			sr := &SimpleRecord{itemId: 9, itemName: "rec", status: statusOpen}
			sr.SetSelf(sr)
			c.Step("jc-param-source-bean", func() any {
				return c.Client.Sql("SELECT :itemId || ':' || :itemName").ParamSourceObject(sr).QueryClass(stringClass).Single(c.Th)
			})
			c.Step("jc-listOfRows", func() any {
				return c.Client.Sql("SELECT id, owner FROM account WHERE id <= 2 ORDER BY id").Query().ListOfRows(c.Th)
			})
			c.Step("jc-singleRow-ok", func() any { return c.Client.Sql("SELECT id, owner FROM account WHERE id = 1").Query().SingleRow(c.Th) })
			c.Step("jc-singleRow-0", func() any { return c.Client.Sql("SELECT id FROM account WHERE id = 99").Query().SingleRow(c.Th) })
			c.Step("jc-singleRow-2", func() any { return c.Client.Sql("SELECT id FROM account WHERE id <= 2").Query().SingleRow(c.Th) })
			c.Step("jc-singleColumn", func() any { return c.Client.Sql("SELECT owner FROM account ORDER BY id").Query().SingleColumn(c.Th) })
			c.Step("jc-singleValue-null", func() any { return c.Client.Sql("SELECT note FROM account WHERE id = 1").Query().SingleValue(c.Th) })
			c.Step("jc-optionalValue-null", func() any { return c.Client.Sql("SELECT note FROM account WHERE id = 1").Query().OptionalValue(c.Th) })
			c.Step("jc-optionalValue-0", func() any { return c.Client.Sql("SELECT id FROM account WHERE id = 99").Query().OptionalValue(c.Th) })
			c.Step("jc-optionalValue-2", func() any { return c.Client.Sql("SELECT id FROM account WHERE id <= 2").Query().OptionalValue(c.Th) })
			c.Step("jc-mapped-set", func() any {
				return c.Client.Sql("SELECT active FROM account ORDER BY id").QueryClass(boolClass).Set(c.Th)
			})
			var leaked *java.Stream
			c.Step("jc-mapped-stream", func() any {
				leaked = c.Client.Sql("SELECT owner FROM account ORDER BY id").QueryClass(stringClass).Stream(c.Th)
				return leaked.ToList()
			})
			defer func() {
				if leaked != nil {
					leaked.Close()
				}
			}()
			c.Step("jc-mapped-record", func() any {
				return c.Client.Sql("SELECT 5 AS item_id, 'x' AS item_name, 'CLOSED' AS status").QueryClass(simpleRecordClass).Single(c.Th)
			})
			kh1 := jdbc.NewKeyHolder()
			c.Step("jc-update-pos-keys", func() any {
				n := c.Client.Sql("INSERT INTO audit (what) VALUES (?)").Param("jcp").UpdateKeysColumns(c.Th, kh1, []string{"id"})
				return boxList(java.BoxInt(n), kh1.GetKey())
			})
			kh2 := jdbc.NewKeyHolder()
			c.Step("jc-update-named-keys", func() any {
				n := c.Client.Sql("INSERT INTO audit (what) VALUES (:w)").ParamName("w", "jcn").UpdateKeysColumns(c.Th, kh2, []string{"id"})
				return boxList(java.BoxInt(n), kh2.GetKey())
			})
			c.Step("jc-blank-sql", func() any { return c.Client.Sql("   ").Query().ListOfRows(c.Th) })
			c.Step("jc-mix-pos-named", func() any {
				return c.Client.Sql("SELECT :a").Param(java.BoxInt(1)).ParamName("a", java.BoxInt(2)).Query().ListOfRows(c.Th)
			})
			m := java.NewLinkedHashMap()
			m.Put("a", java.BoxInt(2))
			c.Step("jc-mix-named-source", func() any {
				return c.Client.Sql("SELECT :a").ParamName("a", java.BoxInt(1)).ParamSourceObject(m).Query().ListOfRows(c.Th)
			})
			c.Step("jc-pos-iterable", func() any {
				return c.Client.Sql("SELECT ?").Param(java.ListOf([]any{java.BoxInt(1), java.BoxInt(2)})).Query().ListOfRows(c.Th)
			})
		},

		// 19. jdbc/r2-one-to-many-extractor-edges
		"jdbc/r2-one-to-many-extractor-edges": func(c *jdbctest.Ctx) {
			rootMapper := jdbc.RowMapperFunc(func(_ *java.Thread, rs *jdbc.ResultSet, _ int32) any {
				p := &ParentNode{id: rs.GetIntL("p_id"), name: rs.GetStringL("p_name"), children: java.NewArrayList()}
				p.SetSelf(p)
				return p
			})
			childMapper := jdbc.RowMapperFunc(func(_ *java.Thread, rs *jdbc.ResultSet, _ int32) any {
				return java.SAny(rs.GetStringL("c_val"))
			})
			multiSql := "SELECT a.id AS p_id, a.owner AS p_name, e.account_id AS c_pid, e.memo AS c_val " +
				"FROM account a LEFT JOIN entry e ON e.account_id = a.id ORDER BY a.id, e.id"
			oneSql := "SELECT a.id AS p_id, a.owner AS p_name, e.account_id AS c_pid, e.memo AS c_val " +
				"FROM account a LEFT JOIN entry e ON e.account_id = a.id WHERE a.id = 1 ORDER BY a.id, e.id"
			zeroSql := "SELECT a.id AS p_id, a.owner AS p_name, e.account_id AS c_pid, e.memo AS c_val " +
				"FROM account a LEFT JOIN entry e ON e.account_id = a.id WHERE a.id = 999 ORDER BY a.id, e.id"

			for _, exp := range jdbc.ExpectedResultsValues() {
				c.Step("o2m-"+exp.ToString()+"-multi", func() any {
					return c.JDBC.QueryExtract(c.Th, multiSql, newParentChildExtractor(rootMapper, childMapper, exp))
				})
				c.Step("o2m-"+exp.ToString()+"-one", func() any {
					return c.JDBC.QueryExtract(c.Th, oneSql, newParentChildExtractor(rootMapper, childMapper, exp))
				})
				c.Step("o2m-"+exp.ToString()+"-zero", func() any {
					return c.JDBC.QueryExtract(c.Th, zeroSql, newParentChildExtractor(rootMapper, childMapper, exp))
				})
			}
			c.Step("o2m-null-root", func() any { return newParentChildExtractor(nil, childMapper, jdbc.ExpectedResultsAny) })
			c.Step("o2m-null-child", func() any { return newParentChildExtractor(rootMapper, nil, jdbc.ExpectedResultsAny) })
		},

		// 20. jdbc/r2-statement-fetchsize-maxrows-cursors
		"jdbc/r2-statement-fetchsize-maxrows-cursors": func(c *jdbctest.Ctx) {
			fiveSql := "SELECT g FROM generate_series(1, 5) g"
			c.Step("cursor-fetch2-in-tx", func() any {
				return c.Tx(jdbctest.Required, func() any {
					return c.JDBC.ExecuteStatementCallback(c.Th, func(th *java.Thread, st *jdbc.Statement) any {
						st.SetFetchSize(2)
						out := java.NewArrayList()
						rs := st.ExecuteQuery(fiveSql)
						defer rs.Close()
						for rs.Next() {
							out.Add(java.BoxInt(rs.GetInt(1)))
						}
						return out
					})
				})
			})
			c.Step("cursor-early-close", func() any {
				return c.Tx(jdbctest.Required, func() any {
					return c.JDBC.ExecuteConnectionCallback(c.Th, func(th *java.Thread, con *jdbc.Connection) any {
						out := java.NewArrayList()
						st := con.CreateStatement()
						defer st.Close()
						st.SetFetchSize(2)
						rs := st.ExecuteQuery(fiveSql)
						if rs.Next() {
							out.Add(java.BoxInt(rs.GetInt(1)))
						}
						rs.Close()
						rs2 := st.ExecuteQuery("SELECT 99")
						if rs2.Next() {
							out.Add(java.BoxInt(rs2.GetInt(1)))
						}
						rs2.Close()
						return out
					})
				})
			})
			c.Step("cursor-fetch2-max3", func() any {
				return c.Tx(jdbctest.Required, func() any {
					return c.JDBC.ExecuteStatementCallback(c.Th, func(th *java.Thread, st *jdbc.Statement) any {
						st.SetFetchSize(2)
						st.SetMaxRows(3)
						out := java.NewArrayList()
						rs := st.ExecuteQuery(fiveSql)
						defer rs.Close()
						for rs.Next() {
							out.Add(java.BoxInt(rs.GetInt(1)))
						}
						return out
					})
				})
			})
			c.Step("cursor-fetch5-max2", func() any {
				return c.Tx(jdbctest.Required, func() any {
					return c.JDBC.ExecuteStatementCallback(c.Th, func(th *java.Thread, st *jdbc.Statement) any {
						st.SetFetchSize(5)
						st.SetMaxRows(2)
						out := java.NewArrayList()
						rs := st.ExecuteQuery(fiveSql)
						defer rs.Close()
						for rs.Next() {
							out.Add(java.BoxInt(rs.GetInt(1)))
						}
						return out
					})
				})
			})
			c.Step("fetch2-autocommit", func() any {
				return c.JDBC.ExecuteStatementCallback(c.Th, func(th *java.Thread, st *jdbc.Statement) any {
					st.SetFetchSize(2)
					out := java.NewArrayList()
					rs := st.ExecuteQuery(fiveSql)
					defer rs.Close()
					for rs.Next() {
						out.Add(java.BoxInt(rs.GetInt(1)))
					}
					return out
				})
			})
			c.Step("max2-autocommit", func() any {
				return c.JDBC.ExecuteStatementCallback(c.Th, func(th *java.Thread, st *jdbc.Statement) any {
					st.SetMaxRows(2)
					out := java.NewArrayList()
					rs := st.ExecuteQuery(fiveSql)
					defer rs.Close()
					for rs.Next() {
						out.Add(java.BoxInt(rs.GetInt(1)))
					}
					return out
				})
			})
			c.Step("neg-fetchsize", func() any {
				return c.JDBC.ExecuteStatementCallback(c.Th, func(th *java.Thread, st *jdbc.Statement) any { st.SetFetchSize(-1); return java.BoxInt(0) })
			})
			c.Step("neg-maxrows", func() any {
				return c.JDBC.ExecuteStatementCallback(c.Th, func(th *java.Thread, st *jdbc.Statement) any { st.SetMaxRows(-1); return java.BoxInt(0) })
			})
			limited := jdbc.NewTemplate(c.DS)
			limited.SetFetchSize(2)
			limited.SetMaxRows(3)
			c.Step("template-settings-in-conn-cb", func() any {
				return c.Tx(jdbctest.Required, func() any {
					return limited.ExecuteConnectionCallback(c.Th, func(th *java.Thread, con *jdbc.Connection) any {
						st := con.CreateStatement()
						defer st.Close()
						rs := st.ExecuteQuery(fiveSql)
						defer rs.Close()
						out := java.NewArrayList()
						for rs.Next() {
							out.Add(java.BoxInt(rs.GetInt(1)))
						}
						return out
					})
				})
			})
		},

		// 21. jdbc/r2-multi-statement-and-callbacks
		"jdbc/r2-multi-statement-and-callbacks": func(c *jdbctest.Ctx) {
			c.Step("multi-stmt-execute", func() any {
				return c.JDBC.ExecuteStatementCallback(c.Th, func(th *java.Thread, st *jdbc.Statement) any {
					hasRs := st.Execute("INSERT INTO audit (what) VALUES ('m1'); INSERT INTO audit (what) VALUES ('m2')")
					return boxList(java.BoxBool(hasRs), java.BoxInt(st.GetUpdateCount()))
				})
			})
			c.Step("multi-stmt-prepared", func() any {
				return c.JDBC.ExecuteCallback(c.Th, "INSERT INTO audit (what) VALUES (?); INSERT INTO audit (what) VALUES (?)",
					func(th *java.Thread, ps *jdbc.PreparedStatement) any {
						ps.SetString(1, "mp1")
						ps.SetString(2, "mp2")
						hasRs := ps.Execute()
						return boxList(java.BoxBool(hasRs), java.BoxInt(ps.GetUpdateCount()))
					})
			})
			c.Step("multi-stmt-second-fails-ac", func() any {
				return c.JDBC.ExecuteStatementCallback(c.Th, func(th *java.Thread, st *jdbc.Statement) any {
					return java.BoxBool(st.Execute("INSERT INTO audit (what) VALUES ('m-rollback'); INSERT INTO account (id, owner, balance) VALUES (1, 'dup', 1)"))
				})
			})
			c.Step("conn-cb-close-suppressed", func() any {
				return c.JDBC.ExecuteConnectionCallback(c.Th, func(th *java.Thread, con *jdbc.Connection) any {
					con.Close()
					closed := con.IsClosed()
					st := con.CreateStatement()
					defer st.Close()
					rs := st.ExecuteQuery("SELECT 7")
					defer rs.Close()
					rs.Next()
					return boxList(java.BoxBool(closed), java.BoxInt(rs.GetInt(1)))
				})
			})
			c.Step("ps-execute-query-vs-update", func() any {
				return c.JDBC.ExecuteCallback(c.Th, "SELECT ?", func(th *java.Thread, ps *jdbc.PreparedStatement) any {
					ps.SetInt(1, 55)
					hasRs := ps.Execute()
					uc := ps.GetUpdateCount()
					val := int32(-1)
					if rs := ps.GetResultSet(); rs != nil {
						defer rs.Close()
						if rs.Next() {
							val = rs.GetInt(1)
						}
					}
					return boxList(java.BoxBool(hasRs), java.BoxInt(uc), java.BoxInt(val))
				})
			})
			c.Step("empty-sql", func() any {
				return c.JDBC.ExecuteStatementCallback(c.Th, func(th *java.Thread, st *jdbc.Statement) any {
					hasRs := st.Execute("")
					return boxList(java.BoxBool(hasRs), java.BoxInt(st.GetUpdateCount()))
				})
			})
			c.Step("comment-only-sql", func() any {
				return c.JDBC.ExecuteStatementCallback(c.Th, func(th *java.Thread, st *jdbc.Statement) any {
					hasRs := st.Execute("-- just a comment")
					return boxList(java.BoxBool(hasRs), java.BoxInt(st.GetUpdateCount()))
				})
			})
			c.Peer("peer-end", "SELECT what FROM audit ORDER BY id")
		},

		// 22. jdbc/r2-pgobject-interval-money-arrays-enums
		"jdbc/r2-pgobject-interval-money-arrays-enums": func(c *jdbctest.Ctx) {
			pairs := [][2]string{
				{"json", `{"a":1}`}, {"jsonb", `{"b":2}`}, {"uuid", "a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11"},
				{"xml", "<x>1</x>"}, {"bit", "101"}, {"varbit", "1100"},
				{"interval", "1 day 02:03:04"}, {"money", "$12.34"}, {"jsonb", java.NullString},
			}
			for _, pair := range pairs {
				pgo := jdbc.NewPGobject()
				pgo.SetType(pair[0])
				pgo.SetValue(pair[1])
				label := pair[1]
				if label == java.NullString {
					label = "null"
				}
				c.Step("pgobj-bind-"+pair[0]+"-"+label, func() any {
					return c.JDBC.QueryForObjectTypeArgs(c.Th,
						"SELECT pg_typeof(v)::text || '|' || coalesce(v::text, 'NULL') FROM (SELECT ? AS v) t",
						stringClass, []any{pgo})
				})
			}
			a := jdbc.NewPGobject()
			a.SetType("jsonb")
			a.SetValue(`{"a":1}`)
			b := jdbc.NewPGobject()
			b.SetType("jsonb")
			b.SetValue(`{"a":1}`)
			d := jdbc.NewPGobject()
			d.SetType("json")
			d.SetValue(`{"a":1}`)
			c.Note("pgobj-eq", boxList(java.BoxBool(a.Equals(b)), java.BoxBool(a.Equals(d)), java.BoxBool(a.HashCode() == b.HashCode()), a.ToString()))

			for _, iv := range []string{
				"0", "1 year 2 mons 3 days 04:05:06.789", "-1 year -2 mons -3 days -04:05:06.5",
				"1 mon -1 day", "00:00:00.000001", "-00:00:00.5", "100:30:00",
			} {
				c.Step("interval "+iv, func() any {
					return c.JDBC.QueryForObjectArgs(c.Th, "SELECT ?::interval", jdbc.RowMapperFunc(func(_ *java.Thread, rs *jdbc.ResultSet, _ int32) any {
						return r2each(rs, func(r *jdbc.ResultSet) any { return java.SAny(r.GetString(1)) }, func(r *jdbc.ResultSet) any { return r.GetObject(1) })
					}), []any{iv})
				})
			}
			for _, mon := range []string{"0.00", "12.34", "-12.34", "1234567.89", "-1234567.89"} {
				c.Step("money "+mon, func() any {
					return c.JDBC.QueryForObjectArgs(c.Th, "SELECT ?::money", jdbc.RowMapperFunc(func(_ *java.Thread, rs *jdbc.ResultSet, _ int32) any {
						return r2each(rs,
							func(r *jdbc.ResultSet) any { return java.SAny(r.GetString(1)) },
							func(r *jdbc.ResultSet) any { return java.BoxDouble(r.GetDouble(1)) },
							func(r *jdbc.ResultSet) any { return r.GetBigDecimal(1) },
							func(r *jdbc.ResultSet) any { return r.GetObject(1) },
						)
					}), []any{mon})
				})
			}
			c.Step("enum-mood", func() any {
				return c.JDBC.QueryForObject(c.Th, "SELECT mood FROM person WHERE id = 1", jdbc.RowMapperFunc(func(_ *java.Thread, rs *jdbc.ResultSet, _ int32) any {
					return r2each(rs,
						func(r *jdbc.ResultSet) any { return java.SAny(r.GetString(1)) },
						func(r *jdbc.ResultSet) any { return r.GetObject(1) },
						func(r *jdbc.ResultSet) any { return java.BoxInt(r.GetMetaData().GetColumnType(1)) },
						func(r *jdbc.ResultSet) any { return java.SAny(r.GetMetaData().GetColumnTypeName(1)) },
						func(r *jdbc.ResultSet) any { return java.SAny(r.GetMetaData().GetColumnClassName(1)) },
					)
				}))
			})
			c.Step("rsmd-types", func() any {
				return c.JDBC.QueryExtract(c.Th,
					"SELECT a.id AS serial_id, e.id AS bigserial_id, t.c_uuid, t.c_jsonb, t.c_ints, t.c_numeric, t.c_tstz "+
						"FROM audit a RIGHT JOIN entry e ON false RIGHT JOIN typed t ON t.id = 1 LIMIT 1",
					jdbc.ResultSetExtractorFunc(func(_ *java.Thread, rs *jdbc.ResultSet) any {
						md := rs.GetMetaData()
						cols := java.NewArrayList()
						for i := int32(1); i <= md.GetColumnCount(); i++ {
							cols.Add(md.GetColumnLabel(i) + "|" + java.IntToString(md.GetColumnType(i)) + "|" +
								md.GetColumnTypeName(i) + "|" + md.GetColumnClassName(i))
						}
						return cols
					}))
			})
		},
	}
}

var _ = dao.New[dao.DataAccessException]
