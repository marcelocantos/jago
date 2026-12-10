// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jdbc_test

import (
	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/jdbc"
	"github.com/marcelocantos/jago/rt/jdbc/jdbctest"
)

// Twins of the jdbc/warm-* scenarios in MoreScenarios.java: the getter
// matrices of jdbc/resultset-getters and jdbc/resultset-get-object-class
// on a statement executed past prepareThreshold, and one query read
// after each of its first executions.

// concat is Java's string concatenation of a String that may be null.
func concat(s string) string {
	if s == java.NullString {
		return "null"
	}
	return s
}

var warmScenarios = map[string]jdbctest.Scenario{
	"jdbc/warm-threshold": func(c *Ctx) {
		c.JDBC.Update(c.Th, "UPDATE typed SET c_float8 = 100, c_float4 = 0.1 WHERE id = 1")
		const threshold = "SELECT c_float8, c_float4, c_numeric, c_int4 FROM typed WHERE id = ? /* threshold */"
		for n := int32(1); n <= 8; n++ {
			c.Step("execution-"+java.IntToString(n), func() any {
				return c.JDBC.QueryForObjectArgs(c.Th, threshold, jdbc.RowMapperFunc(func(th *java.Thread, rs *jdbc.ResultSet, row int32) any {
					return concat(rs.GetString(1)) + "|" + concat(rs.GetString(2)) + "|" + java.Str(rs.GetBigDecimal(1)) + "|" +
						java.DoubleToString(rs.GetDouble(2)) + "|" + concat(rs.GetString(3)) + "|" + concat(rs.GetString(4))
				}), args(I(1)))
			})
		}
		for n := int32(1); n <= 7; n++ {
			c.Step("static-"+java.IntToString(n), func() any {
				return c.JDBC.QueryForObject(c.Th, "SELECT c_float8, c_float4 FROM typed WHERE id = 1 /* static */",
					jdbc.RowMapperFunc(func(th *java.Thread, rs *jdbc.ResultSet, row int32) any {
						return concat(rs.GetString(1)) + "|" + concat(rs.GetString(2)) + "|" + java.Str(rs.GetBigDecimal(1))
					}))
			})
		}
		short := jdbc.RowMapperFunc(func(th *java.Thread, rs *jdbc.ResultSet, row int32) any {
			return concat(rs.GetString(1)) + "|" + java.Str(rs.GetBigDecimal(1))
		})
		c.Step("in-transaction", func() any {
			return c.Tx(jdbctest.Required, func() any { return c.JDBC.QueryForObjectArgs(c.Th, threshold, short, args(I(1))) })
		})
		c.Step("requires-new-other-connection", func() any {
			return c.Tx(jdbctest.Required, func() any {
				c.JDBC.UpdateArgs(c.Th, "INSERT INTO audit (what) VALUES (?)", args("hold"))
				return c.Tx(jdbctest.RequiresNew, func() any { return c.JDBC.QueryForObjectArgs(c.Th, threshold, short, args(I(1))) })
			})
		})
		for n := int32(1); n <= 7; n++ {
			var arg any = I(1)
			if n%2 == 0 {
				arg = "1"
			}
			c.Step("alternating-types-"+java.IntToString(n), func() any {
				return c.JDBC.QueryForObjectArgs(c.Th, "SELECT c_float8 FROM typed WHERE id = ?::int /* alternating */",
					jdbc.RowMapperFunc(func(th *java.Thread, rs *jdbc.ResultSet, row int32) any { return rs.GetString(1) }), args(arg))
			})
		}
	},
	"jdbc/warm-getters": func(c *Ctx) {
		const sql = "SELECT * FROM typed WHERE id = ? /* warm getters */"
		for i := 0; i < 6; i++ {
			c.JDBC.QueryForListArgs(c.Th, sql, args(I(1)))
		}
		for id := int32(1); id <= 2; id++ {
			c.JDBC.QueryExtractArgs(c.Th, sql, jdbc.ResultSetExtractorFunc(func(th *java.Thread, rs *jdbc.ResultSet) any {
				rs.Next()
				for _, column := range columns {
					for _, g := range getters {
						c.Step("r"+java.IntToString(id)+"."+column+"."+g.name, func() any {
							v := g.value(rs, column)
							return list(v, java.BoxBool(rs.WasNull()))
						})
					}
				}
				return nil
			}), args(I(id)))
		}
	},
	"jdbc/warm-get-object-class": func(c *Ctx) {
		const sql = "SELECT * FROM typed WHERE id = ? /* warm classes */"
		for i := 0; i < 6; i++ {
			c.JDBC.QueryForListArgs(c.Th, sql, args(I(1)))
		}
		for id := int32(1); id <= 2; id++ {
			c.JDBC.QueryExtractArgs(c.Th, sql, jdbc.ResultSetExtractorFunc(func(th *java.Thread, rs *jdbc.ResultSet) any {
				rs.Next()
				for _, column := range columns {
					for _, k := range classes {
						c.Step("r"+java.IntToString(id)+"."+column+"."+k.name, func() any {
							v := rs.GetObjectClassL(column, k.value)
							return list(v, java.BoxBool(rs.WasNull()))
						})
					}
				}
				return nil
			}), args(I(id)))
		}
	},
}
