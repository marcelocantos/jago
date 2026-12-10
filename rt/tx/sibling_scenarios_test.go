// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package tx_test

import (
	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/jdbc"
	"github.com/marcelocantos/jago/rt/jdbc/jdbctest"
	"github.com/marcelocantos/jago/rt/tx"
	"github.com/marcelocantos/jago/rt/tx/dao"
)

// The Go twins of the transaction scenarios in the recorder's
// MoreScenarios.java, added after the first review: a transaction's
// time to live as each statement's query timeout, savepoints in a
// transaction a failed statement has aborted, and a default timeout of
// zero.

const duplicate = "INSERT INTO account (id, owner, balance) VALUES (1, 'dup', 1)"

// try runs a body and returns the Java throwable it threw, nil when it
// returned.
func try(body func()) (thrown java.Throwable) {
	defer func() {
		if r := recover(); r != nil {
			if thrown = java.Caught(r); thrown == nil {
				panic(r)
			}
		}
	}()
	body()
	return nil
}

// swallow runs a body that is expected to fail with a data access
// exception and notes the exception's class, as the Java scenario's
// catch block does.
func swallow(c *Ctx, note string, body func()) {
	thrown := try(body)
	if thrown == nil {
		return
	}
	if _, ok := thrown.(interface {
		As_DataAccessException() *dao.DataAccessException
	}); !ok {
		jdbctest.Throw(thrown)
	}
	c.Note(note, java.GetClass(thrown).GetName())
}

var siblingScenarios = map[string]jdbctest.Scenario{
	"tx/timeout-cancels-statement": func(c *Ctx) {
		th := c.Th
		slow := func(sql string) any { return c.JDBC.QueryForObjectType(th, sql, integerClass) }
		c.Step("statement-outlives-deadline", func() any {
			return c.Tx(jdbctest.TimeoutOneSecond, func() any {
				audit(c, "before-slow")
				return slow("SELECT 1 FROM pg_sleep(3)")
			})
		})
		c.Step("slow-update-outlives-deadline", func() any {
			return c.Tx(jdbctest.TimeoutOneSecond, func() any {
				return java.BoxInt(c.JDBC.UpdateArgs(th, "UPDATE account SET note = ? FROM pg_sleep(3) WHERE id = 1", []any{"late"}))
			})
		})
		c.Step("caught-then-continue", func() any {
			return c.Tx(jdbctest.TimeoutOneSecond, func() any {
				swallow(c, "caught", func() { slow("SELECT 1 FROM pg_sleep(3)") })
				return auditAny(c, "after-cancel")
			})
		})
		tt := tx.NewTemplate(c.TM)
		tt.SetTimeout(2)
		c.Step("two-statements-share-deadline", func() any {
			return tt.Execute(th, func(_ *java.Thread, _ *tx.Status) any {
				slow("SELECT 1 FROM pg_sleep(1.2)")
				return slow("SELECT 2 FROM pg_sleep(3)")
			})
		})
		c.Step("raw-statement-not-timed", func() any {
			return c.Tx(jdbctest.TimeoutOneSecond, func() any {
				return c.JDBC.ExecuteConnectionCallback(th, func(_ *java.Thread, con *jdbc.Connection) any {
					st := con.CreateStatement()
					defer st.Close()
					rs := st.ExecuteQuery("SELECT 3 FROM pg_sleep(1.5)")
					rs.Next()
					return java.BoxInt(rs.GetInt(1))
				})
			})
		})
		c.Peer("peer-end", whats)
	},

	"tx/savepoint-failures": func(c *Ctx) {
		th := c.Th
		status := func() *tx.Status { return tx.CurrentTransactionStatus(th) }
		dup := func() { c.JDBC.Update(th, duplicate) }
		c.Step("nested-swallows-failure", func() any {
			return c.Tx(jdbctest.Required, func() any {
				audit(c, "outer")
				c.Step("nested", func() any {
					return c.Tx(jdbctest.Nested, func() any {
						swallow(c, "swallowed", dup)
						return "nested-returned"
					})
				})
				return "outer-returned"
			})
		})
		c.Peer("peer-1", whats)
		c.Step("create-in-aborted", func() any {
			return c.Tx(jdbctest.Required, func() any {
				st := status()
				audit(c, "x")
				swallow(c, "swallowed-2", dup)
				c.Step("create", func() any { return java.BoxBool(st.CreateSavepoint(th) != nil) })
				return "done"
			})
		})
		c.Step("rollback-to-released", func() any {
			return c.Tx(jdbctest.Required, func() any {
				st := status()
				audit(c, "y")
				sp := st.CreateSavepoint(th)
				st.ReleaseSavepoint(th, sp)
				c.Run("rollback-released", func() { st.RollbackToSavepoint(th, sp) })
				c.Run("release-again", func() { st.ReleaseSavepoint(th, sp) })
				return "done"
			})
		})
		c.Step("rollback-to-in-aborted", func() any {
			return c.Tx(jdbctest.Required, func() any {
				st := status()
				sp := st.CreateSavepoint(th)
				audit(c, "z")
				swallow(c, "swallowed-3", dup)
				c.Run("rollback-to", func() { st.RollbackToSavepoint(th, sp) })
				c.Run("release-after-rollback", func() { st.ReleaseSavepoint(th, sp) })
				return auditAny(c, "z-after")
			})
		})
		c.Step("nested-in-nested-inner-aborts", func() any {
			return c.Tx(jdbctest.Required, func() any {
				audit(c, "n0")
				c.Step("level-1", func() any {
					return c.Tx(jdbctest.Nested, func() any {
						audit(c, "n1")
						c.Step("level-2", func() any {
							return c.Tx(jdbctest.Nested, func() any {
								swallow(c, "swallowed-4", dup)
								return "l2"
							})
						})
						return "l1"
					})
				})
				return "l0"
			})
		})
		c.Step("raw-connection-savepoints", func() any {
			return c.JDBC.ExecuteConnectionCallback(th, func(_ *java.Thread, con *jdbc.Connection) any {
				con.SetAutoCommit(false)
				defer con.SetAutoCommit(true)
				out := java.NewArrayList()
				describe := func(thrown java.Throwable) {
					sq, ok := thrown.(jdbc.SQLThrowable)
					if !ok {
						jdbctest.Throw(thrown)
					}
					out.Add(java.GetClass(sq).GetName() + "|" + sq.GetSQLState() + "|" + sq.GetMessage())
				}
				st := con.CreateStatement()
				defer st.Close()
				st.ExecuteUpdate("INSERT INTO audit (what) VALUES ('raw-1')")
				sp := con.SetSavepointUnnamed()
				out.Add(java.BoxInt(sp.GetSavepointId()))
				if thrown := try(func() { st.ExecuteUpdate(duplicate) }); thrown != nil {
					sq, ok := thrown.(jdbc.SQLThrowable)
					if !ok {
						jdbctest.Throw(thrown)
					}
					out.Add(sq.GetSQLState())
				}
				if thrown := try(func() { con.ReleaseSavepoint(sp) }); thrown != nil {
					describe(thrown)
				}
				con.RollbackToSavepoint(sp)
				if thrown := try(func() {
					con.RollbackToSavepoint(sp)
					con.ReleaseSavepoint(sp)
					con.ReleaseSavepoint(sp)
				}); thrown != nil {
					describe(thrown)
				}
				st.ExecuteUpdate("INSERT INTO audit (what) VALUES ('raw-2')")
				con.Commit()
				return out
			})
		})
		c.Peer("peer-end", whats)
	},

	"tx/default-timeout-edges": func(c *Ctx) {
		th := c.Th
		manager := func() *tx.Manager {
			m, err := jdbc.NewTransactionManager(c.DS, nil)
			if err != nil {
				panic(err)
			}
			return m
		}
		zero := manager()
		zero.SetDefaultTimeout(0)
		c.Note("zero-default", java.BoxInt(zero.GetDefaultTimeout()))
		zeroTt := tx.NewTemplate(zero)
		c.Step("zero-default-statement", func() any {
			return zeroTt.Execute(th, func(_ *java.Thread, _ *tx.Status) any { return auditAny(c, "zero-1") })
		})
		c.Step("zero-default-no-statement", func() any {
			return zeroTt.Execute(th, func(_ *java.Thread, _ *tx.Status) any { return "nothing run" })
		})
		override := tx.NewTemplate(zero)
		override.SetTimeout(5)
		c.Step("definition-overrides-zero", func() any {
			return override.Execute(th, func(_ *java.Thread, _ *tx.Status) any { return auditAny(c, "zero-2") })
		})
		c.Run("negative-default", func() { manager().SetDefaultTimeout(-2) })
		none := manager()
		none.SetDefaultTimeout(-1)
		c.Step("minus-one-is-none", func() any {
			return tx.NewTemplate(none).Execute(th, func(_ *java.Thread, _ *tx.Status) any { return auditAny(c, "none-1") })
		})
		c.Note("none-default", java.BoxInt(none.GetDefaultTimeout()))
		c.Note("rollback-on-commit-failure-default", java.BoxBool(none.IsRollbackOnCommitFailure()))
		c.Peer("peer-end", whats)
	},
}
