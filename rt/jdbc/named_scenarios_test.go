// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jdbc_test

import (
	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/jdbc"
	"github.com/marcelocantos/jago/rt/jdbc/jdbctest"
)

// AccountBean is the recorder's NamedScenarios.AccountBean, as
// translated code would have it, with the property descriptors a
// generator registers for a class used as a bean.
type AccountBean struct {
	java.Object
	id      *int32
	owner   string
	balance *java.BigDecimal
	active  bool
	note    string
}

var accountBeanClass = java.NewClass("jago.recorder.NamedScenarios$AccountBean", "AccountBean", java.KindClass)

func (b *AccountBean) Class_() *java.Class { return accountBeanClass }

func intText(p *int32) string {
	if p == nil {
		return "null"
	}
	return java.IntToString(*p)
}

func (b *AccountBean) ToString() string {
	return "AccountBean(" + intText(b.id) + "," + text(b.owner) + "," + decimalText(b.balance) + "," + boolText(b.active) + "," + text(b.note) + ")"
}

func newAccountBean(id int32, owner string, balance string, active bool, note string) *AccountBean {
	b := &AccountBean{id: java.BoxInt(id), owner: owner, balance: java.NewBigDecimalString(balance), active: active, note: note}
	b.SetSelf(b)
	return b
}

// AccountRecord is the recorder's NamedScenarios.AccountRecord.
type AccountRecord struct {
	java.Object
	id      int32
	owner   string
	balance *java.BigDecimal
	active  bool
	note    string
}

var accountRecordClass = java.NewClass("jago.recorder.NamedScenarios$AccountRecord", "AccountRecord", java.KindRecord)

func (r *AccountRecord) Class_() *java.Class { return accountRecordClass }

func (r *AccountRecord) ToString() string {
	return "AccountRecord[id=" + java.IntToString(r.id) + ", owner=" + text(r.owner) + ", balance=" + decimalText(r.balance) +
		", active=" + boolText(r.active) + ", note=" + text(r.note) + "]"
}

func newAccountRecord(id int32, owner string, balance string, active bool, note string) *AccountRecord {
	r := &AccountRecord{id: id, owner: owner, balance: java.NewBigDecimalString(balance), active: active, note: note}
	r.SetSelf(r)
	return r
}

func decimalAny(d *java.BigDecimal) any {
	if d == nil {
		return nil
	}
	return d
}

func decimalOf(v any) *java.BigDecimal {
	d, _ := v.(*java.BigDecimal)
	return d
}

func init() {
	var (
		integer    = java.JDKClass("java.lang.Integer")
		intType    = java.JDKClass("int")
		str        = java.JDKClass("java.lang.String")
		decimal    = java.JDKClass("java.math.BigDecimal")
		booleanTyp = java.JDKClass("boolean")
	)
	jdbc.RegisterBean(&jdbc.BeanInfo{
		Class: accountBeanClass,
		New: func() any {
			b := &AccountBean{owner: java.NullString, note: java.NullString}
			b.SetSelf(b)
			return b
		},
		Properties: []jdbc.BeanProperty{
			{Name: "id", Type: integer,
				Get: func(b any) any {
					if p := b.(*AccountBean).id; p != nil {
						return p
					}
					return nil
				},
				Set: func(b any, v any) { b.(*AccountBean).id, _ = v.(*int32) }},
			{Name: "owner", Type: str,
				Get: func(b any) any { return java.SAny(b.(*AccountBean).owner) },
				Set: func(b any, v any) { b.(*AccountBean).owner = java.AStr(v) }},
			{Name: "balance", Type: decimal,
				Get: func(b any) any { return decimalAny(b.(*AccountBean).balance) },
				Set: func(b any, v any) { b.(*AccountBean).balance = decimalOf(v) }},
			{Name: "active", Type: booleanTyp,
				Get: func(b any) any { return java.BoxBool(b.(*AccountBean).active) },
				Set: func(b any, v any) { b.(*AccountBean).active = *v.(*bool) }},
			{Name: "note", Type: str,
				Get: func(b any) any { return java.SAny(b.(*AccountBean).note) },
				Set: func(b any, v any) { b.(*AccountBean).note = java.AStr(v) }},
		},
	})
	components := []jdbc.BeanProperty{
		{Name: "id", Type: intType, Get: func(r any) any { return java.BoxInt(r.(*AccountRecord).id) }},
		{Name: "owner", Type: str, Get: func(r any) any { return java.SAny(r.(*AccountRecord).owner) }},
		{Name: "balance", Type: decimal, Get: func(r any) any { return decimalAny(r.(*AccountRecord).balance) }},
		{Name: "active", Type: booleanTyp, Get: func(r any) any { return java.BoxBool(r.(*AccountRecord).active) }},
		{Name: "note", Type: str, Get: func(r any) any { return java.SAny(r.(*AccountRecord).note) }},
	}
	jdbc.RegisterBean(&jdbc.BeanInfo{
		Class:      accountRecordClass,
		Parameters: components,
		Properties: components,
		Construct: func(a []any) any {
			r := &AccountRecord{id: *a[0].(*int32), owner: java.AStr(a[1]), balance: decimalOf(a[2]), active: *a[3].(*bool), note: java.AStr(a[4])}
			r.SetSelf(r)
			return r
		},
	})
}

// mapOf builds a map from alternating keys and values.
func mapOf(kv ...any) java.Map {
	m := java.NewLinkedHashMap()
	for i := 0; i < len(kv); i += 2 {
		m.Put(kv[i], kv[i+1])
	}
	return m
}

func source() *jdbc.MapSqlParameterSource { return jdbc.NewMapSqlParameterSource() }

var namedScenarios = map[string]jdbctest.Scenario{
	"jdbc/named-update": func(c *Ctx) {
		p := source().AddValue("id", I(40)).AddValue("owner", "erin").AddValue("balance", BD("9.99")).AddValue("note", nil)
		c.Step("insert-source", func() any {
			return box(c.Named.Update(c.Th, "INSERT INTO account (id, owner, balance, note) VALUES (:id, :owner, :balance, :note)", p))
		})
		m := java.NewHashMap()
		m.Put("note", "from map")
		m.Put("id", I(40))
		c.Step("update-map", func() any {
			return box(c.Named.UpdateMap(c.Th, "UPDATE account SET note = :note WHERE id = :id", m))
		})
		c.Step("repeated-name", func() any {
			return box(c.Named.Update(c.Th, "UPDATE account SET note = :v, owner = :v WHERE id = :id",
				jdbc.NewMapSqlParameterSourceValue("v", "same").AddValue("id", I(40))))
		})
		c.Step("typed-null", func() any {
			return box(c.Named.Update(c.Th, "UPDATE account SET note = :note WHERE id = :id",
				source().AddValueType("note", nil, jdbc.TypesVarchar).AddValue("id", I(40))))
		})
		c.Step("typed-value", func() any {
			return box(c.Named.Update(c.Th, "UPDATE account SET balance = :b WHERE id = :id",
				source().AddValueType("b", "12.5", jdbc.TypesNumeric).AddValue("id", I(40))))
		})
		c.Step("no-params", func() any {
			return box(c.Named.Update(c.Th, "UPDATE account SET note = 'np' WHERE id = 1", source()))
		})
	},

	"jdbc/named-query": func(c *Ctx) {
		c.Step("list-mapper", func() any {
			return c.Named.Query(c.Th, "SELECT * FROM account WHERE balance >= :min AND active = :active ORDER BY id",
				jdbc.NewMapSqlParameterSourceValue("min", java.BigDecimalValueOf(10)).AddValue("active", B(true)), account)
		})
		c.Step("in-list", func() any {
			return c.Named.QueryMap(c.Th, "SELECT * FROM account WHERE id IN (:ids) ORDER BY id",
				mapOf("ids", list(I(1), I(3), I(99))), account)
		})
		c.Step("in-array-rows", func() any {
			return c.Named.QueryForListTypeMap(c.Th, "SELECT id FROM account WHERE (id, owner) IN (:pairs) ORDER BY id",
				mapOf("pairs", list(args(I(1), "alice"), args(I(2), "nobody"))), integerClass)
		})
		c.Step("for-object-type", func() any {
			return c.Named.QueryForObjectTypeMap(c.Th, "SELECT count(*) FROM account WHERE owner LIKE :pattern", mapOf("pattern", "%o%"), longClass)
		})
		c.Step("for-object-mapper", func() any {
			return c.Named.QueryForObject(c.Th, "SELECT * FROM account WHERE owner = :owner", jdbc.NewMapSqlParameterSourceValue("owner", "bob"), account)
		})
		c.Step("for-object-zero", func() any {
			return c.Named.QueryForObjectTypeMap(c.Th, "SELECT owner FROM account WHERE id = :id", mapOf("id", I(999)), stringClass)
		})
		c.Step("for-map", func() any {
			return c.Named.QueryForMapMap(c.Th, "SELECT id, owner FROM account WHERE id = :id", mapOf("id", I(2)))
		})
		c.Step("for-list-maps", func() any {
			return c.Named.QueryForListMap(c.Th, "SELECT id, note FROM account WHERE id > :id ORDER BY id", mapOf("id", I(1)))
		})
		c.Step("extractor", func() any {
			return c.Named.QueryExtractMap(c.Th, "SELECT owner FROM account WHERE id = :id", mapOf("id", I(3)),
				jdbc.ResultSetExtractorFunc(func(th *java.Thread, rs *jdbc.ResultSet) any {
					if rs.Next() {
						return rs.GetString(1)
					}
					return "none"
				}))
		})
		seen := java.NewArrayList()
		c.Run("callback-handler", func() {
			c.Named.QueryHandleMap(c.Th, "SELECT owner FROM account WHERE id <> :id ORDER BY id", mapOf("id", I(1)),
				func(th *java.Thread, rs *jdbc.ResultSet) { seen.Add(rs.GetString(1)) })
		})
		c.Note("seen", seen)
		c.Step("no-param-map", func() any { return c.Named.QueryNoParams(c.Th, "SELECT * FROM account ORDER BY id", account) })
	},

	"jdbc/named-parsing": func(c *Ctx) {
		p := mapOf("id", I(1), "x", "v")
		q := func(name, sql string) {
			c.Step(name, func() any { return c.Named.QueryForObjectTypeMap(c.Th, sql, p, stringClass) })
		}
		q("cast-and-literal", "SELECT :id::text || ':notaparam' || ' ' || :x")
		q("braces", "SELECT :{x} || 'y'")
		q("ampersand", "SELECT &x || 'z'")
		q("comment", "SELECT :x -- :ignored\n || /* :also */ 'w'")
		q("escaped-colon", `SELECT 'a' || '\:x' || :x`)
		q("double-quoted", `SELECT :x AS ":x"`)
		q("dollar-quoted", "SELECT $q$:x$q$ || :x")
		q("question-mark-mix", "SELECT ? || :x")
		q("missing", "SELECT :nope")
		c.Step("missing-source", func() any {
			return c.Named.QueryForObjectType(c.Th, "SELECT :nope", jdbc.NewMapSqlParameterSourceValue("x", I(1)), stringClass)
		})
		c.Step("empty-in-list", func() any {
			return c.Named.QueryForListTypeMap(c.Th, "SELECT id FROM account WHERE id IN (:ids)", mapOf("ids", list()), integerClass)
		})
		q("jsonb-operator", "SELECT (c_jsonb -> 'k' ->> 0) || :x FROM typed WHERE id = :id")
	},

	"jdbc/named-batch": func(c *Ctx) {
		batch := []jdbc.SqlParameterSource{
			jdbc.NewMapSqlParameterSourceValue("id", I(41)).AddValue("owner", "f41").AddValue("balance", java.BigDecimalValueOf(1)),
			jdbc.NewMapSqlParameterSourceValue("id", I(42)).AddValue("owner", "f42").AddValue("balance", java.BigDecimalValueOf(10)),
		}
		c.Step("sources", func() any {
			return c.Named.BatchUpdate(c.Th, "INSERT INTO account (id, owner, balance) VALUES (:id, :owner, :balance)", batch)
		})
		maps := []java.Map{mapOf("id", I(41), "note", "m41"), mapOf("id", I(42), "note", "m42"), mapOf("id", I(999), "note", "none")}
		c.Step("maps", func() any {
			return c.Named.BatchUpdateMaps(c.Th, "UPDATE account SET note = :note WHERE id = :id", maps)
		})
		c.Step("empty", func() any {
			return c.Named.BatchUpdate(c.Th, "UPDATE account SET note = :note WHERE id = :id", []jdbc.SqlParameterSource{})
		})
	},

	"jdbc/named-keys": func(c *Ctx) {
		kh := jdbc.NewKeyHolder()
		c.Step("insert", func() any {
			return box(c.Named.UpdateKeys(c.Th, "INSERT INTO entry (account_id, amount, memo) VALUES (:a, :amt, :memo)",
				jdbc.NewMapSqlParameterSourceValue("a", I(1)).AddValue("amt", BD("3.00")).AddValue("memo", "k"), kh))
		})
		c.Step("keys", func() any { return kh.GetKeys() })
		kh2 := jdbc.NewKeyHolder()
		c.Step("insert-columns", func() any {
			return box(c.Named.UpdateKeysColumns(c.Th, "INSERT INTO entry (account_id, amount) VALUES (:a, :amt)",
				jdbc.NewMapSqlParameterSourceValue("a", I(2)).AddValue("amt", BD("4.00")), kh2, []string{"id"}))
		})
		c.Step("key", func() any { return kh2.GetKey() })
	},

	"jdbc/named-bean": func(c *Ctx) {
		bean := newAccountBean(45, "gina", "77.10", false, java.NullString)
		c.Step("insert", func() any {
			return box(c.Named.Update(c.Th,
				"INSERT INTO account (id, owner, balance, active, note) VALUES (:id, :owner, :balance, :active, :note)",
				jdbc.NewBeanPropertySqlParameterSource(bean)))
		})
		bean.note = "updated"
		c.Step("update", func() any {
			return box(c.Named.Update(c.Th, "UPDATE account SET note = :note WHERE id = :id", jdbc.NewBeanPropertySqlParameterSource(bean)))
		})
		c.Step("missing-property", func() any {
			return box(c.Named.Update(c.Th, "UPDATE account SET note = :nope WHERE id = :id", jdbc.NewBeanPropertySqlParameterSource(bean)))
		})
		c.Step("batch", func() any {
			return c.Named.BatchUpdate(c.Th, "UPDATE account SET balance = :balance WHERE id = :id", []jdbc.SqlParameterSource{
				jdbc.NewBeanPropertySqlParameterSource(newAccountBean(1, "a", "1.11", true, java.NullString)),
				jdbc.NewBeanPropertySqlParameterSource(newAccountBean(2, "b", "2.22", true, java.NullString))})
		})
		c.Step("names", func() any {
			names := java.NewArrayList()
			for _, n := range jdbc.NewBeanPropertySqlParameterSource(bean).GetReadablePropertyNames() {
				names.Add(n)
			}
			return names
		})
	},
}

var clientScenarios = map[string]jdbctest.Scenario{
	"jdbc/client-update": func(c *Ctx) {
		const note = "UPDATE account SET note = ? WHERE id = ?"
		const named = "UPDATE account SET note = :note WHERE id = :id"
		c.Step("positional", func() any {
			return box(c.Client.Sql("INSERT INTO account (id, owner, balance) VALUES (?, ?, ?)").Param(I(60)).Param("hal").Param(BD("6.00")).Update(c.Th))
		})
		c.Step("positional-indexed", func() any {
			return box(c.Client.Sql(note).ParamIndex(2, I(60)).ParamIndex(1, "indexed").Update(c.Th))
		})
		c.Step("params-varargs", func() any { return box(c.Client.Sql(note).Params(args("varargs", I(60))).Update(c.Th)) })
		c.Step("params-list", func() any { return box(c.Client.Sql(note).ParamsList(list("list", I(60))).Update(c.Th)) })
		c.Step("named", func() any {
			return box(c.Client.Sql(named).ParamName("note", "named").ParamName("id", I(60)).Update(c.Th))
		})
		c.Step("named-map", func() any {
			return box(c.Client.Sql(named).ParamsMap(mapOf("note", "map", "id", I(60))).Update(c.Th))
		})
		c.Step("typed", func() any {
			return box(c.Client.Sql("UPDATE account SET balance = ? WHERE id = ?").ParamIndexType(1, "8.5", jdbc.TypesNumeric).ParamIndex(2, I(60)).Update(c.Th))
		})
		c.Step("null-param", func() any { return box(c.Client.Sql(note).Param(nil).Param(I(60)).Update(c.Th)) })
		c.Step("no-params", func() any { return box(c.Client.Sql("UPDATE account SET note = 'none' WHERE id = 1").Update(c.Th)) })
		c.Step("param-source-bean", func() any {
			return box(c.Client.Sql(named).ParamSourceObject(newAccountBean(60, "x", "1", true, "bean")).Update(c.Th))
		})
		c.Step("param-source-record", func() any {
			return box(c.Client.Sql(named).ParamSourceObject(newAccountRecord(60, "x", "1", true, "record")).Update(c.Th))
		})
		c.Step("mixed-named-then-positional", func() any {
			return box(c.Client.Sql("UPDATE account SET note = :note WHERE id = ?").ParamName("note", "mixed").Param(I(60)).Update(c.Th))
		})
	},

	"jdbc/client-query": func(c *Ctx) {
		const byID = "SELECT * FROM account WHERE id = :id"
		const all = "SELECT * FROM account ORDER BY id"
		c.Step("mapper-list", func() any {
			return c.Client.Sql("SELECT * FROM account WHERE id < ? ORDER BY id").Param(I(3)).QueryMapper(account).List(c.Th)
		})
		c.Step("mapper-single", func() any { return c.Client.Sql(byID).ParamName("id", I(1)).QueryMapper(account).Single(c.Th) })
		c.Step("mapper-optional", func() any { return c.Client.Sql(byID).ParamName("id", I(2)).QueryMapper(account).Optional(c.Th) })
		c.Step("mapper-optional-empty", func() any {
			return c.Client.Sql(byID).ParamName("id", I(999)).QueryMapper(account).Optional(c.Th)
		})
		c.Step("mapper-single-empty", func() any { return c.Client.Sql(byID).ParamName("id", I(999)).QueryMapper(account).Single(c.Th) })
		c.Step("mapper-single-two", func() any { return c.Client.Sql(all).QueryMapper(account).Single(c.Th) })
		c.Step("mapper-optional-two", func() any { return c.Client.Sql(all).QueryMapper(account).Optional(c.Th) })
		c.Step("mapper-set", func() any {
			return c.Client.Sql("SELECT * FROM account ORDER BY id DESC").QueryMapper(account).Set(c.Th)
		})
		c.Step("mapper-stream", func() any {
			// try (var stream = ...stream()) { return stream.filter(...).toList(); }
			stream := c.Client.Sql(all).QueryMapper(account).Stream(c.Th)
			defer stream.Close()
			return stream.Filter(func(x any) bool { return java.StringContains(x.(string), "o") }).ToList()
		})
		c.Step("type-single", func() any { return c.Client.Sql("SELECT count(*) FROM account").QueryClass(longClass).Single(c.Th) })
		c.Step("type-list", func() any {
			return c.Client.Sql("SELECT owner FROM account ORDER BY id").QueryClass(stringClass).List(c.Th)
		})
		c.Step("type-optional-null", func() any {
			return c.Client.Sql("SELECT note FROM account WHERE id = 1").QueryClass(stringClass).Optional(c.Th)
		})
		c.Step("type-single-null", func() any {
			return c.Client.Sql("SELECT note FROM account WHERE id = 1").QueryClass(stringClass).Single(c.Th)
		})
		c.Step("type-integer-from-count", func() any {
			return c.Client.Sql("SELECT count(*) FROM account").QueryClass(integerClass).Single(c.Th)
		})
		c.Step("rows-list", func() any { return c.Client.Sql("SELECT id, owner FROM account ORDER BY id").Query().ListOfRows(c.Th) })
		c.Step("rows-single", func() any {
			return c.Client.Sql("SELECT id, owner FROM account WHERE id = ?").Param(I(1)).Query().SingleRow(c.Th)
		})
		c.Step("rows-single-empty", func() any {
			return c.Client.Sql("SELECT id, owner FROM account WHERE id = ?").Param(I(999)).Query().SingleRow(c.Th)
		})
		c.Step("single-column", func() any {
			return c.Client.Sql("SELECT balance FROM account ORDER BY id").Query().SingleColumn(c.Th)
		})
		c.Step("single-value", func() any { return c.Client.Sql("SELECT max(balance) FROM account").Query().SingleValue(c.Th) })
		c.Step("single-value-empty", func() any {
			return c.Client.Sql("SELECT balance FROM account WHERE id = 999").Query().SingleValue(c.Th)
		})
		c.Step("extractor", func() any {
			return c.Client.Sql("SELECT count(*) FROM account").QueryExtract(c.Th, jdbc.ResultSetExtractorFunc(func(th *java.Thread, rs *jdbc.ResultSet) any {
				rs.Next()
				return box(rs.GetInt(1) * 10)
			}))
		})
		seen := java.NewArrayList()
		c.Run("callback-handler", func() {
			c.Client.Sql("SELECT owner FROM account ORDER BY id").QueryHandle(c.Th, func(th *java.Thread, rs *jdbc.ResultSet) {
				seen.Add(rs.GetString(1))
			})
		})
		c.Note("seen", seen)
	},

	"jdbc/client-mapped-class": func(c *Ctx) {
		c.Step("record-list", func() any {
			return c.Client.Sql("SELECT * FROM account ORDER BY id").QueryClass(accountRecordClass).List(c.Th)
		})
		c.Step("bean-single", func() any {
			return c.Client.Sql("SELECT * FROM account WHERE id = ?").Param(I(2)).QueryClass(accountBeanClass).Single(c.Th)
		})
		c.Step("record-null-into-primitive", func() any {
			return c.Client.Sql("SELECT NULL::integer AS id, owner, balance, active, note FROM account WHERE id = 1").
				QueryClass(accountRecordClass).Single(c.Th)
		})
		c.Step("record-missing-column", func() any {
			return c.Client.Sql("SELECT id, owner FROM account WHERE id = 1").QueryClass(accountRecordClass).Single(c.Th)
		})
	},

	"jdbc/client-keys": func(c *Ctx) {
		kh := jdbc.NewKeyHolder()
		c.Step("insert", func() any {
			return box(c.Client.Sql("INSERT INTO entry (account_id, amount, memo) VALUES (:a, :amt, :m)").
				ParamName("a", I(1)).ParamName("amt", BD("5.00")).ParamName("m", "ck").UpdateKeys(c.Th, kh))
		})
		c.Step("keys", func() any { return kh.GetKeys() })
		kh2 := jdbc.NewKeyHolder()
		c.Step("insert-columns", func() any {
			return box(c.Client.Sql("INSERT INTO entry (account_id, amount) VALUES (?, ?)").Param(I(2)).Param(BD("6.00")).
				UpdateKeysColumns(c.Th, kh2, []string{"id"}))
		})
		c.Step("key", func() any { return kh2.GetKey() })
	},

	"jdbc/client-errors": func(c *Ctx) {
		c.Step("duplicate", func() any {
			return box(c.Client.Sql("INSERT INTO account (id, owner, balance) VALUES (:id, :o, :b)").
				ParamName("id", I(1)).ParamName("o", "x").ParamName("b", java.BigDecimalValueOf(1)).Update(c.Th))
		})
		c.Step("bad-grammar", func() any {
			return c.Client.Sql("SELECT * FROM nowhere WHERE id = ?").Param(I(1)).Query().ListOfRows(c.Th)
		})
		c.Step("missing-named", func() any {
			return c.Client.Sql("SELECT :a || :b").ParamName("a", "x").QueryClass(stringClass).Single(c.Th)
		})
	},
}
