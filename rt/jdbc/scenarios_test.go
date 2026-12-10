// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jdbc_test

import (
	"testing"

	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/jdbc"
	"github.com/marcelocantos/jago/rt/jdbc/jdbctest"
)

// The Go twins of the recorder's JDBC scenarios (JdbcScenarios.java,
// NamedScenarios.java, ClientScenarios.java, TypeScenarios.java). Each
// runs the same steps through rt/jdbc; TestFixtures compares what
// happened with what real Spring did.

type Ctx = jdbctest.Ctx

var (
	integerClass    = java.JDKClass("java.lang.Integer")
	longClass       = java.JDKClass("java.lang.Long")
	stringClass     = java.JDKClass("java.lang.String")
	bigDecimalClass = java.JDKClass("java.math.BigDecimal")
	booleanClass    = java.JDKClass("java.lang.Boolean")
	doubleClass     = java.JDKClass("java.lang.Double")
	objectClass     = java.JDKClass("java.lang.Object")
)

// Boxing helpers for arguments.
func I(n int32) any       { return java.BoxInt(n) }
func L(n int64) any       { return java.BoxLong(n) }
func B(b bool) any        { return java.BoxBool(b) }
func BD(s string) any     { return java.NewBigDecimalString(s) }
func args(a ...any) []any { return a }

// text is Java's string conversion of a possibly-null String.
func text(s string) string {
	if s == java.NullString {
		return "null"
	}
	return s
}

func decimalText(d *java.BigDecimal) string {
	if d == nil {
		return "null"
	}
	return d.ToString()
}

func boolText(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

// account is JdbcScenarios.ACCOUNT.
var account jdbc.RowMapper = jdbc.RowMapperFunc(func(th *java.Thread, rs *jdbc.ResultSet, rowNum int32) any {
	return java.IntToString(rowNum) + ":" + java.IntToString(rs.GetIntL("id")) + "|" + text(rs.GetStringL("owner")) + "|" +
		decimalText(rs.GetBigDecimalL("balance")) + "|" + boolText(rs.GetBooleanL("active")) + "|" + text(rs.GetStringL("note"))
})

func list(items ...any) java.List {
	l := java.NewArrayList()
	for _, item := range items {
		l.Add(item)
	}
	return l
}

func box(n int32) any { return java.BoxInt(n) }

var jdbcScenarios = map[string]jdbctest.Scenario{
	"jdbc/update-args": func(c *Ctx) {
		c.Step("insert", func() any {
			return box(c.JDBC.UpdateArgs(c.Th, "INSERT INTO account (id, owner, balance, active, note) VALUES (?, ?, ?, ?, ?)",
				args(I(10), "dave", BD("12.30"), B(true), nil)))
		})
		c.Step("update-two-rows", func() any {
			return box(c.JDBC.UpdateArgs(c.Th, "UPDATE account SET note = ? WHERE id < ?", args("low", I(3))))
		})
		c.Step("update-no-rows", func() any {
			return box(c.JDBC.UpdateArgs(c.Th, "UPDATE account SET note = ? WHERE id = ?", args("x", I(999))))
		})
		c.Step("delete", func() any {
			return box(c.JDBC.UpdateArgs(c.Th, "DELETE FROM entry WHERE account_id = ?", args(I(1))))
		})
		c.Step("long-arg", func() any {
			return box(c.JDBC.UpdateArgs(c.Th, "UPDATE account SET balance = balance + ? WHERE id = ?", args(L(5), I(2))))
		})
	},

	"jdbc/update-static": func(c *Ctx) {
		c.Step("update", func() any { return box(c.JDBC.Update(c.Th, "UPDATE account SET note = 'static' WHERE id = 1")) })
		c.Step("trailing-semicolon", func() any { return box(c.JDBC.Update(c.Th, "UPDATE account SET note = 'semi' WHERE id = 2;")) })
		c.Step("question-mark-in-literal", func() any {
			return box(c.JDBC.UpdateArgs(c.Th, "UPDATE account SET note = 'why?' WHERE id = ?", args(I(3))))
		})
		c.Step("comment-and-quotes", func() any {
			return box(c.JDBC.UpdateArgs(c.Th, "UPDATE account SET note = 'it''s -- not a comment' /* ? */ WHERE id = ? -- trailing ?", args(I(1))))
		})
	},

	"jdbc/execute": func(c *Ctx) {
		countScratch := func() any { return c.JDBC.QueryForObjectType(c.Th, "SELECT count(*) FROM scratch", integerClass) }
		c.Run("ddl", func() { c.JDBC.Execute(c.Th, "CREATE TABLE scratch (id integer PRIMARY KEY, v text)") })
		c.Run("two-statements", func() {
			c.JDBC.Execute(c.Th, "INSERT INTO scratch VALUES (1, 'a'); INSERT INTO scratch VALUES (2, 'b')")
		})
		c.Step("count", countScratch)
		c.Run("second-fails", func() {
			c.JDBC.Execute(c.Th, "INSERT INTO scratch VALUES (3, 'c'); INSERT INTO scratch VALUES (1, 'dup')")
		})
		c.Step("count-after-failure", countScratch)
		c.Step("callback", func() any {
			return c.JDBC.ExecuteCallback(c.Th, "UPDATE scratch SET v = ? WHERE id = ?", func(th *java.Thread, ps *jdbc.PreparedStatement) any {
				ps.SetString(1, "z")
				ps.SetInt(2, 2)
				return box(ps.ExecuteUpdate())
			})
		})
		c.Run("drop", func() { c.JDBC.Execute(c.Th, "DROP TABLE scratch") })
	},

	"jdbc/query-rowmapper": func(c *Ctx) {
		c.Step("all", func() any { return c.JDBC.Query(c.Th, "SELECT * FROM account ORDER BY id", account) })
		c.Step("args", func() any {
			return c.JDBC.QueryArgs(c.Th, "SELECT * FROM account WHERE balance > ? AND active = ? ORDER BY id", account, args(BD("10"), B(true)))
		})
		c.Step("none", func() any { return c.JDBC.QueryArgs(c.Th, "SELECT * FROM account WHERE id = ?", account, args(I(999))) })
		c.Step("mapper-throws-sqlexception", func() any {
			return c.JDBC.Query(c.Th, "SELECT * FROM account ORDER BY id", jdbc.RowMapperFunc(func(th *java.Thread, rs *jdbc.ResultSet, n int32) any {
				return rs.GetStringL("no_such_column")
			}))
		})
		c.Step("mapper-throws-runtime", func() any {
			return c.JDBC.Query(c.Th, "SELECT * FROM account ORDER BY id", jdbc.RowMapperFunc(func(th *java.Thread, rs *jdbc.ResultSet, n int32) any {
				jdbctest.Throw(java.NewIllegalStateException("mapper failed at row " + java.IntToString(n)))
				return nil
			}))
		})
	},

	"jdbc/query-extractor": func(c *Ctx) {
		ex := jdbc.ResultSetExtractorFunc(func(th *java.Thread, rs *jdbc.ResultSet) any {
			s := ""
			for rs.Next() {
				s += text(rs.GetString(2)) + "=" + decimalText(rs.GetBigDecimal(3)) + ";"
			}
			return s
		})
		c.Step("static", func() any { return c.JDBC.QueryExtract(c.Th, "SELECT id, owner, balance FROM account ORDER BY id", ex) })
		c.Step("args", func() any {
			return c.JDBC.QueryExtractArgs(c.Th, "SELECT id, owner, balance FROM account WHERE id >= ? ORDER BY id", ex, args(I(2)))
		})
		c.Step("returns-null", func() any {
			return c.JDBC.QueryExtract(c.Th, "SELECT 1", jdbc.ResultSetExtractorFunc(func(th *java.Thread, rs *jdbc.ResultSet) any { return nil }))
		})
	},

	"jdbc/query-callback-handler": func(c *Ctx) {
		seen := java.NewArrayList()
		c.Run("static", func() {
			c.JDBC.QueryHandle(c.Th, "SELECT owner FROM account ORDER BY id DESC", func(th *java.Thread, rs *jdbc.ResultSet) {
				seen.Add(rs.GetString(1))
			})
		})
		c.Note("seen", seen)
		seen2 := java.NewArrayList()
		c.Run("args", func() {
			c.JDBC.QueryHandleArgs(c.Th, "SELECT owner FROM account WHERE id <> ? ORDER BY id", func(th *java.Thread, rs *jdbc.ResultSet) {
				seen2.Add(rs.GetStringL("owner") + "@" + java.IntToString(rs.GetRow()))
			}, args(I(2)))
		})
		c.Note("seen-args", seen2)
	},

	"jdbc/query-for-object-mapper": func(c *Ctx) {
		c.Step("one", func() any {
			return c.JDBC.QueryForObjectArgs(c.Th, "SELECT * FROM account WHERE id = ?", account, args(I(2)))
		})
		c.Step("zero", func() any {
			return c.JDBC.QueryForObjectArgs(c.Th, "SELECT * FROM account WHERE id = ?", account, args(I(999)))
		})
		c.Step("two", func() any {
			return c.JDBC.QueryForObjectArgs(c.Th, "SELECT * FROM account WHERE id < ? ORDER BY id", account, args(I(3)))
		})
		c.Step("static-one", func() any { return c.JDBC.QueryForObject(c.Th, "SELECT * FROM account WHERE id = 1", account) })
		c.Step("static-zero", func() any { return c.JDBC.QueryForObject(c.Th, "SELECT * FROM account WHERE id = 999", account) })
		c.Step("mapper-returns-null", func() any {
			return c.JDBC.QueryForObject(c.Th, "SELECT * FROM account WHERE id = 1", jdbc.RowMapperFunc(func(th *java.Thread, rs *jdbc.ResultSet, n int32) any {
				return nil
			}))
		})
	},

	"jdbc/query-for-object-type": func(c *Ctx) {
		q := func(name, sql string, class *java.Class, a ...any) {
			c.Step(name, func() any {
				if len(a) == 0 {
					return c.JDBC.QueryForObjectType(c.Th, sql, class)
				}
				return c.JDBC.QueryForObjectTypeArgs(c.Th, sql, class, a)
			})
		}
		q("count-integer", "SELECT count(*) FROM account", integerClass)
		q("count-long", "SELECT count(*) FROM account", longClass)
		q("string", "SELECT owner FROM account WHERE id = ?", stringClass, I(1))
		q("bigdecimal", "SELECT balance FROM account WHERE id = ?", bigDecimalClass, I(2))
		q("boolean", "SELECT active FROM account WHERE id = ?", booleanClass, I(3))
		q("null-column", "SELECT note FROM account WHERE id = ?", stringClass, I(1))
		q("null-integer", "SELECT NULL::integer", integerClass)
		q("sum-numeric-as-long", "SELECT sum(id) FROM account", longClass)
		q("int-as-string", "SELECT id FROM account WHERE id = 1", stringClass)
		q("numeric-as-integer", "SELECT balance FROM account WHERE id = 1", integerClass)
		q("fraction-as-integer", "SELECT balance FROM account WHERE id = 2", integerClass)
		q("int-as-double", "SELECT id FROM account WHERE id = 2", doubleClass)
		q("text-as-integer", "SELECT owner FROM account WHERE id = 1", integerClass)
		q("digits-text-as-integer", "SELECT '42'::text", integerClass)
		q("int-as-boolean", "SELECT 1", booleanClass)
		q("int-as-object", "SELECT 1", objectClass)
		q("zero-rows", "SELECT owner FROM account WHERE id = ?", stringClass, I(999))
		q("two-rows", "SELECT owner FROM account", stringClass)
		q("two-columns", "SELECT id, owner FROM account WHERE id = 1", stringClass)
	},

	"jdbc/query-for-list": func(c *Ctx) {
		c.Step("maps", func() any {
			return c.JDBC.QueryForList(c.Th, "SELECT id, owner, balance, active, note FROM account ORDER BY id")
		})
		c.Step("maps-args", func() any {
			return c.JDBC.QueryForListArgs(c.Th, `SELECT id AS "Id", owner AS name, balance * 2 AS doubled FROM account WHERE id = ?`, args(I(2)))
		})
		c.Step("maps-none", func() any { return c.JDBC.QueryForListArgs(c.Th, "SELECT * FROM account WHERE id = ?", args(I(999))) })
		c.Step("strings", func() any { return c.JDBC.QueryForListType(c.Th, "SELECT owner FROM account ORDER BY id", stringClass) })
		c.Step("longs", func() any {
			return c.JDBC.QueryForListTypeArgs(c.Th, "SELECT id FROM account WHERE id > ? ORDER BY id", longClass, args(I(1)))
		})
		c.Step("with-nulls", func() any { return c.JDBC.QueryForListType(c.Th, "SELECT note FROM account ORDER BY id", stringClass) })
		c.Step("duplicate-labels", func() any { return c.JDBC.QueryForList(c.Th, `SELECT 1 AS a, 2 AS a, 3 AS "A"`) })
		c.Step("unnamed-columns", func() any { return c.JDBC.QueryForList(c.Th, "SELECT 1, 'x', count(*) FROM account") })
	},

	"jdbc/query-for-map": func(c *Ctx) {
		row, _ := c.Step("one", func() any {
			return c.JDBC.QueryForMapArgs(c.Th, "SELECT id, owner, balance FROM account WHERE id = ?", args(I(1)))
		}).(java.Map)
		c.Note("get-upper", row.Get("OWNER"))
		c.Note("get-mixed", row.Get("Balance"))
		c.Note("contains", row.ContainsKey("ID"))
		c.Note("keys", java.NewArrayListOf(row.KeySet()))
		c.Step("zero", func() any { return c.JDBC.QueryForMapArgs(c.Th, "SELECT * FROM account WHERE id = ?", args(I(999))) })
		c.Step("two", func() any { return c.JDBC.QueryForMap(c.Th, "SELECT * FROM account WHERE id < 3") })
	},

	"jdbc/batch-update": func(c *Ctx) {
		rows := list(args(I(20), "u20", BD("1.00")), args(I(21), "u21", BD("2.00")), args(I(22), "u22", nil))
		c.Step("insert-list", func() any {
			return c.JDBC.BatchUpdateArgs(c.Th, "INSERT INTO account (id, owner, balance) VALUES (?, ?, coalesce(?, 0))", rows)
		})
		c.Step("empty-list", func() any {
			return c.JDBC.BatchUpdateArgs(c.Th, "UPDATE account SET note = ? WHERE id = ?", list())
		})
		c.Step("setter", func() any {
			return c.JDBC.BatchUpdateSetter(c.Th, "UPDATE account SET note = ? WHERE id >= ?", &noteBatch{})
		})
		c.Step("static-statements", func() any {
			return c.JDBC.BatchUpdate(c.Th, []string{"UPDATE account SET note = 's1' WHERE id = 1",
				"DELETE FROM account WHERE id = 22", "UPDATE account SET note = 's3' WHERE id = 999"})
		})
		c.Step("single-row", func() any {
			return c.JDBC.BatchUpdateArgs(c.Th, "UPDATE account SET note = ? WHERE id = ?", list(args("single", I(2))))
		})
	},

	"jdbc/batch-update-failure": func(c *Ctx) {
		rows := list(args(I(30), "u30", BD("1.00")), args(I(1), "dup", BD("2.00")), args(I(31), "u31", BD("3.00")))
		c.Step("duplicate-in-middle", func() any {
			return c.JDBC.BatchUpdateArgs(c.Th, "INSERT INTO account (id, owner, balance) VALUES (?, ?, ?)", rows)
		})
		c.Step("count-after", func() any { return c.JDBC.QueryForObjectType(c.Th, "SELECT count(*) FROM account", integerClass) })
		c.Step("static-second-fails", func() any {
			return c.JDBC.BatchUpdate(c.Th, []string{"UPDATE account SET note = 'b1' WHERE id = 1",
				"UPDATE account SET balance = -1 WHERE id = 2", "UPDATE account SET note = 'b3' WHERE id = 3"})
		})
	},

	"jdbc/generated-keys": func(c *Ctx) {
		kh := jdbc.NewKeyHolder()
		c.Step("return-generated-keys", func() any {
			return box(c.JDBC.UpdateCreatorKeys(c.Th, func(th *java.Thread, con *jdbc.Connection) *jdbc.PreparedStatement {
				ps := con.PrepareStatementKeys("INSERT INTO entry (account_id, amount, memo) VALUES (?, ?, ?)", jdbc.ReturnGeneratedKeys)
				ps.SetInt(1, 1)
				ps.SetBigDecimal(2, java.NewBigDecimalString("7.25"))
				ps.SetString(3, "gen")
				return ps
			}, kh))
		})
		c.Step("get-key-many-columns", func() any { return kh.GetKey() })
		c.Step("get-keys", func() any { return kh.GetKeys() })
		c.Step("get-key-list", func() any { return kh.GetKeyList() })

		kh2 := jdbc.NewKeyHolder()
		c.Step("column-names", func() any {
			return box(c.JDBC.UpdateCreatorKeys(c.Th, func(th *java.Thread, con *jdbc.Connection) *jdbc.PreparedStatement {
				ps := con.PrepareStatementColumns("INSERT INTO entry (account_id, amount) VALUES (?, ?)", []string{"id"})
				ps.SetInt(1, 2)
				ps.SetBigDecimal(2, java.NewBigDecimalString("1.00"))
				return ps
			}, kh2))
		})
		c.Step("get-key", func() any { return kh2.GetKey() })
		c.Step("get-key-as-long", func() any { return kh2.GetKeyAs(longClass) })
		c.Step("get-key-as-integer", func() any { return kh2.GetKeyAs(integerClass) })
		c.Step("get-keys-single", func() any { return kh2.GetKeys() })

		kh3 := jdbc.NewKeyHolder()
		c.Step("two-column-names", func() any {
			return box(c.JDBC.UpdateCreatorKeys(c.Th, func(th *java.Thread, con *jdbc.Connection) *jdbc.PreparedStatement {
				ps := con.PrepareStatementColumns("INSERT INTO entry (account_id, amount) VALUES (?, ?)", []string{"id", "created_at"})
				ps.SetInt(1, 2)
				ps.SetBigDecimal(2, java.NewBigDecimalString("2.00"))
				return ps
			}, kh3))
		})
		c.Step("get-keys-two", func() any { return kh3.GetKeys() })

		kh4 := jdbc.NewKeyHolder()
		c.Step("multi-row", func() any {
			return box(c.JDBC.UpdateCreatorKeys(c.Th, func(th *java.Thread, con *jdbc.Connection) *jdbc.PreparedStatement {
				return con.PrepareStatementColumns("INSERT INTO audit (what) VALUES ('a'), ('b')", []string{"id"})
			}, kh4))
		})
		c.Step("get-key-multi-row", func() any { return kh4.GetKey() })
		c.Step("get-keys-multi-row", func() any { return kh4.GetKeys() })
		c.Step("get-key-list-multi-row", func() any { return kh4.GetKeyList() })

		kh5 := jdbc.NewKeyHolder()
		c.Step("no-rows", func() any {
			return box(c.JDBC.UpdateCreatorKeys(c.Th, func(th *java.Thread, con *jdbc.Connection) *jdbc.PreparedStatement {
				ps := con.PrepareStatementKeys("UPDATE audit SET what = 'x' WHERE id = ?", jdbc.ReturnGeneratedKeys)
				ps.SetInt(1, 999)
				return ps
			}, kh5))
		})
		c.Step("get-key-empty", func() any { return kh5.GetKey() })
		c.Step("get-keys-empty", func() any { return kh5.GetKeys() })

		c.Step("plain-creator", func() any {
			return box(c.JDBC.UpdateCreator(c.Th, func(th *java.Thread, con *jdbc.Connection) *jdbc.PreparedStatement {
				ps := con.PrepareStatement("UPDATE account SET note = ? WHERE id = ?")
				ps.SetString(1, "creator")
				ps.SetInt(2, 1)
				return ps
			}))
		})
	},

	"jdbc/callbacks": func(c *Ctx) {
		c.Step("connection-callback", func() any {
			return c.JDBC.ExecuteConnectionCallback(c.Th, func(th *java.Thread, con *jdbc.Connection) any {
				state := boolText(con.GetAutoCommit()) + "/" + boolText(con.IsReadOnly())
				ps := con.PrepareStatement("SELECT owner FROM account WHERE id = ?")
				ps.SetInt(1, 2)
				rs := ps.ExecuteQuery()
				rs.Next()
				return state + "/" + text(rs.GetString(1))
			})
		})
		c.Step("statement-callback", func() any {
			return c.JDBC.ExecuteStatementCallback(c.Th, func(th *java.Thread, st *jdbc.Statement) any {
				return box(st.ExecuteUpdate("UPDATE account SET note = 'st' WHERE id = 1"))
			})
		})
		c.Step("statement-callback-fails", func() any {
			return c.JDBC.ExecuteStatementCallback(c.Th, func(th *java.Thread, st *jdbc.Statement) any {
				return box(st.ExecuteUpdate("UPDATE nowhere SET x = 1"))
			})
		})
		c.Step("connection-callback-in-tx", func() any {
			return c.Tx(jdbctest.Required, func() any {
				return c.JDBC.ExecuteConnectionCallback(c.Th, func(th *java.Thread, con *jdbc.Connection) any {
					auto := con.GetAutoCommit()
					con.CreateStatement().ExecuteUpdate("UPDATE account SET note = 'cc' WHERE id = 2")
					return "autoCommit=" + boolText(auto)
				})
			})
		})
		note := func() any {
			return c.JDBC.QueryForObjectType(c.Th, "SELECT note FROM account WHERE id = 3", stringClass)
		}
		c.Step("data-source-connection-closed-uncommitted", func() any {
			con := c.DS.GetConnection(c.Th)
			con.SetAutoCommit(false)
			con.CreateStatement().ExecuteUpdate("UPDATE account SET note = 'raw' WHERE id = 3")
			con.Close()
			return note()
		})
		c.Step("data-source-connection-committed", func() any {
			con := c.DS.GetConnection(c.Th)
			con.SetAutoCommit(false)
			con.CreateStatement().ExecuteUpdate("UPDATE account SET note = 'raw2' WHERE id = 3")
			con.Commit()
			con.Close()
			return note()
		})
		c.Step("setter-query", func() any {
			return c.JDBC.QuerySetter(c.Th, "SELECT owner FROM account WHERE id > ? ORDER BY id",
				func(th *java.Thread, ps *jdbc.PreparedStatement) { ps.SetInt(1, 1) },
				jdbc.RowMapperFunc(func(th *java.Thread, rs *jdbc.ResultSet, n int32) any { return java.SAny(rs.GetString(1)) }))
		})
		c.Step("setter-update", func() any {
			return box(c.JDBC.UpdateSetter(c.Th, "UPDATE account SET note = ? WHERE id = ?", func(th *java.Thread, ps *jdbc.PreparedStatement) {
				ps.SetString(1, "pss")
				ps.SetInt(2, 1)
			}))
		})
		c.Step("arg-types-query", func() any {
			return c.JDBC.QueryForObjectTypeArgTypes(c.Th, "SELECT owner FROM account WHERE id = ?", args("2"), []int32{jdbc.TypesInteger}, stringClass)
		})
		c.Step("arg-types-mismatch", func() any {
			return box(c.JDBC.UpdateArgTypes(c.Th, "UPDATE account SET note = ? WHERE id = ?", args("x", I(1)), []int32{jdbc.TypesVarchar}))
		})
	},

	"jdbc/errors": func(c *Ctx) {
		upd := func(name, sql string, a ...any) {
			c.Step(name, func() any { return box(c.JDBC.UpdateArgs(c.Th, sql, a)) })
		}
		raise := func(name, body string) {
			c.Run(name, func() { c.JDBC.Execute(c.Th, "DO $$ BEGIN RAISE EXCEPTION "+body+"; END $$") })
		}
		upd("bad-grammar", "UPDATE acount SET note = ? WHERE id = ?", "x", I(1))
		c.Step("bad-grammar-static", func() any { return c.JDBC.QueryForList(c.Th, "SELEC 1") })
		c.Step("undefined-column", func() any { return c.JDBC.QueryForList(c.Th, "SELECT nope FROM account") })
		const insert = "INSERT INTO account (id, owner, balance) VALUES (?, ?, ?)"
		one := java.BigDecimalValueOf(1)
		upd("duplicate-key", insert, I(1), "x", one)
		upd("unique-constraint", insert, I(50), "alice", one)
		upd("not-null", insert, I(51), nil, one)
		upd("check", "UPDATE account SET balance = ? WHERE id = ?", BD("-1"), I(1))
		upd("foreign-key", "INSERT INTO entry (account_id, amount) VALUES (?, ?)", I(999), one)
		upd("value-too-long", "UPDATE entry SET memo = ? WHERE id = 1", "this memo is longer than twenty characters")
		c.Step("division-by-zero", func() any { return c.JDBC.QueryForObjectTypeArgs(c.Th, "SELECT 1 / ?", integerClass, args(I(0))) })
		c.Step("invalid-text", func() any {
			return c.JDBC.QueryForObjectTypeArgs(c.Th, "SELECT ?::integer", integerClass, args("abc"))
		})
		upd("type-mismatch", "UPDATE account SET balance = ? WHERE id = ?", "abc", I(1))
		upd("too-few-args", "UPDATE account SET note = ? WHERE id = ?", "x")
		upd("too-many-args", "UPDATE account SET note = ? WHERE id = ?", "x", I(1), I(2))
		c.Step("static-duplicate", func() any {
			return box(c.JDBC.Update(c.Th, "INSERT INTO account (id, owner, balance) VALUES (1, 'x', 1)"))
		})
		upd("numeric-overflow", "UPDATE account SET balance = ? WHERE id = ?", BD("12345678901234567890"), I(1))
		c.Step("update-returns-rows", func() any { return box(c.JDBC.Update(c.Th, "SELECT 1")) })
		c.Step("query-returns-no-rows", func() any {
			return c.JDBC.QueryForListArgs(c.Th, "UPDATE account SET note = 'q' WHERE id = ?", args(I(1)))
		})
		raise("raise", "'custom failure' USING ERRCODE = 'P0001'")
		raise("serialization-code", "'retry me' USING ERRCODE = '40001'")
		raise("deadlock-code", "'deadlock' USING ERRCODE = '40P01'")
		raise("lock-not-available-code", "'locked' USING ERRCODE = '55P03'")
		raise("query-canceled-code", "'cancelled' USING ERRCODE = '57014'")
		raise("connection-code", "'conn' USING ERRCODE = '08006'")
		raise("insufficient-resources-code", "'res' USING ERRCODE = '53000'")
		raise("read-only-code", "'ro' USING ERRCODE = '25006'")
		raise("with-check-code", "'wc' USING ERRCODE = '44000'")
		raise("detail-and-hint", "'with extras' USING DETAIL = 'the detail', HINT = 'the hint'")
		c.Step("still-usable", func() any { return c.JDBC.QueryForObjectType(c.Th, "SELECT count(*) FROM account", integerClass) })
	},
}

// noteBatch is the BatchPreparedStatementSetter of jdbc/batch-update.
type noteBatch struct{}

func (*noteBatch) SetValues(th *java.Thread, ps *jdbc.PreparedStatement, i int32) {
	ps.SetString(1, "batch"+java.IntToString(i))
	ps.SetInt(2, 20+i)
}
func (*noteBatch) GetBatchSize() int32 { return 3 }

func TestFixtures(t *testing.T) {
	suite := jdbctest.Start(t)
	all := map[string]jdbctest.Scenario{}
	for _, set := range []map[string]jdbctest.Scenario{jdbcScenarios, namedScenarios, clientScenarios, typeScenarios} {
		for name, s := range set {
			all[name] = s
		}
	}
	for name, s := range reviewJdbcScenarios(suite.Postgres()) {
		all[name] = s
	}
	for name, s := range pilotScenarios {
		all[name] = s
	}
	for name, s := range moreScenarios {
		all[name] = s
	}
	for name, s := range r2JdbcScenarios(suite.Postgres()) {
		all[name] = s
	}
	for name, s := range matrixScenarios() {
		all[name] = s
	}
	for name, s := range r3Scenarios {
		all[name] = s
	}
	for name, s := range warmScenarios {
		all[name] = s
	}
	for name, s := range configScenarios {
		all[name] = s
	}
	for name, s := range r4PoolScenarios {
		all[name] = s
	}
	suite.Replay(t, "jdbc", all)
}
