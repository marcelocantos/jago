// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package tx_test

import (
	"time"

	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/jdbc/jdbctest"
	"github.com/marcelocantos/jago/rt/tx"
)

var moreScenarios = map[string]jdbctest.Scenario{
	"tx/template": func(c *Ctx) {
		tt := tx.NewTemplate(c.TM)
		c.Step("commit", func() any {
			return tt.Execute(c.Th, func(th *java.Thread, status *tx.Status) any {
				audit(c, "t1")
				return "new=" + boolText(status.IsNewTransaction())
			})
		})
		c.Step("exception", func() any {
			return tt.Execute(c.Th, func(th *java.Thread, status *tx.Status) any {
				audit(c, "t2")
				boom("template failed")
				return nil
			})
		})
		c.Step("rollback-only", func() any {
			return tt.Execute(c.Th, func(th *java.Thread, status *tx.Status) any {
				audit(c, "t3")
				status.SetRollbackOnly()
				return "marked"
			})
		})
		c.Run("without-result", func() {
			tt.ExecuteWithoutResult(c.Th, func(th *java.Thread, status *tx.Status) { audit(c, "t4") })
		})
		rn := tx.NewTemplate(c.TM)
		rn.SetPropagationBehavior(tx.PropagationRequiresNew)
		c.Step("requires-new-inside", func() any {
			return tt.Execute(c.Th, func(th *java.Thread, status *tx.Status) any {
				audit(c, "t5-outer")
				rn.Execute(c.Th, func(th *java.Thread, inner *tx.Status) any { return auditAny(c, "t5-inner") })
				status.SetRollbackOnly()
				return "outer marked"
			})
		})
		ro := tx.NewTemplate(c.TM)
		ro.SetReadOnly(true)
		ro.SetIsolationLevel(tx.IsolationRepeatableRead)
		ro.SetName("namedTemplate")
		c.Step("read-only-named", func() any {
			return ro.Execute(c.Th, func(th *java.Thread, status *tx.Status) any {
				return tx.GetCurrentTransactionName(c.Th) + "/" + show(c, "transaction_read_only") + "/" + show(c, "transaction_isolation")
			})
		})
		mandatory := tx.NewTemplate(c.TM)
		mandatory.SetPropagationBehavior(tx.PropagationMandatory)
		c.Step("mandatory-without", func() any {
			return mandatory.Execute(c.Th, func(th *java.Thread, status *tx.Status) any { return "never" })
		})
		c.Step("inside-declarative", func() any {
			return c.Tx(jdbctest.Required, func() any {
				return tt.Execute(c.Th, func(th *java.Thread, status *tx.Status) any {
					audit(c, "t6")
					return "new=" + boolText(status.IsNewTransaction())
				})
			})
		})
		c.Step("template-inner-fails-caught", func() any {
			return tt.Execute(c.Th, func(th *java.Thread, status *tx.Status) any {
				audit(c, "t7")
				c.Step("inner", func() any {
					return tt.Execute(c.Th, func(th *java.Thread, inner *tx.Status) any {
						boom("inner")
						return nil
					})
				})
				return "outer"
			})
		})
		c.Peer("peer-end", whats)
	},

	"tx/platform-api": func(c *Ctx) {
		def := tx.NewDefinition()
		def.SetName("manual")
		st := c.TM.GetTransaction(c.Th, def)
		c.Note("new", st.IsNewTransaction())
		c.Note("completed-before", st.IsCompleted())
		audit(c, "m1")
		c.Run("commit", func() { c.TM.Commit(c.Th, st) })
		c.Note("completed-after", st.IsCompleted())
		c.Run("commit-again", func() { c.TM.Commit(c.Th, st) })
		c.Run("rollback-after-commit", func() { c.TM.Rollback(c.Th, st) })

		st2 := c.TM.GetTransaction(c.Th, def)
		audit(c, "m2")
		c.Run("rollback", func() { c.TM.Rollback(c.Th, st2) })

		st3 := c.TM.GetTransaction(c.Th, def)
		audit(c, "m3")
		st3.SetRollbackOnly()
		c.Note("rollback-only", st3.IsRollbackOnly())
		c.Run("commit-marked", func() { c.TM.Commit(c.Th, st3) })

		outer := c.TM.GetTransaction(c.Th, def)
		audit(c, "m4")
		inner := c.TM.GetTransaction(c.Th, tx.NewDefinition())
		c.Note("inner-new", inner.IsNewTransaction())
		inner.SetRollbackOnly()
		c.Note("outer-rollback-only", outer.IsRollbackOnly())
		c.Run("inner-commit", func() { c.TM.Commit(c.Th, inner) })
		c.Run("outer-commit", func() { c.TM.Commit(c.Th, outer) })

		nullDef := c.TM.GetTransaction(c.Th, nil)
		c.Note("null-definition-new", nullDef.IsNewTransaction())
		audit(c, "m5")
		c.Run("null-definition-commit", func() { c.TM.Commit(c.Th, nullDef) })

		bad := tx.NewDefinition()
		c.Step("bad-timeout", func() any {
			bad.SetTimeout(-5)
			return nil
		})
		c.Step("bad-propagation", func() any {
			bad.SetPropagationBehavior(99)
			return nil
		})
		c.Peer("peer-end", whats)
	},

	"tx/savepoints": func(c *Ctx) {
		c.Step("manual", func() any {
			return c.Tx(jdbctest.Required, func() any {
				st := tx.CurrentTransactionStatus(c.Th)
				audit(c, "sp-a")
				sp1 := st.CreateSavepoint(c.Th)
				audit(c, "sp-b")
				sp2 := st.CreateSavepoint(c.Th)
				audit(c, "sp-c")
				st.RollbackToSavepoint(c.Th, sp2)
				st.ReleaseSavepoint(c.Th, sp1)
				audit(c, "sp-d")
				return "ok"
			})
		})
		c.Step("outside-transaction", func() any {
			return c.Tx(jdbctest.Supports, func() any {
				return tx.CurrentTransactionStatus(c.Th).CreateSavepoint(c.Th)
			})
		})
		c.Peer("peer-end", whats)
	},

	"tx/statement-fails-caught": func(c *Ctx) {
		const dup = "INSERT INTO account (id, owner, balance) VALUES (1, 'x', 1)"
		c.Step("commit-after-failure", func() any {
			return c.Tx(jdbctest.Required, func() any {
				audit(c, "before")
				c.Step("duplicate", func() any { return java.BoxInt(c.JDBC.Update(c.Th, dup)) })
				c.Step("next-statement", func() any { return auditAny(c, "after") })
				return "returned"
			})
		})
		c.Peer("peer-after", count)
		c.Step("nested-recovers", func() any {
			return c.Tx(jdbctest.Required, func() any {
				audit(c, "n-before")
				c.Step("nested", func() any {
					return c.Tx(jdbctest.Nested, func() any { return java.BoxInt(c.JDBC.Update(c.Th, dup)) })
				})
				return auditAny(c, "n-after")
			})
		})
		c.Peer("peer-end", whats)
	},

	"tx/commit-failure": func(c *Ctx) {
		const ref = "INSERT INTO deferred_ref (id, account_id) VALUES (?, ?)"
		c.Step("deferred-constraint", func() any {
			return c.Tx(jdbctest.Required, func() any {
				audit(c, "with-bad-ref")
				return java.BoxInt(c.JDBC.UpdateArgs(c.Th, ref, []any{java.BoxInt(1), java.BoxInt(999)}))
			})
		})
		c.Peer("peer-after", count)
		var log []any
		c.Step("deferred-constraint-synchronized", func() any {
			return c.Tx(jdbctest.Required, func() any {
				tx.RegisterSynchronization(c.Th, &sync{log: &log, name: "s"})
				return java.BoxInt(c.JDBC.UpdateArgs(c.Th, ref, []any{java.BoxInt(2), java.BoxInt(998)}))
			})
		})
		c.Note("log", logList(log))
		c.Step("usable-after", func() any { return auditAny(c, "after") })
	},

	"tx/timeout": func(c *Ctx) {
		c.Step("expires", func() any {
			return c.Tx(jdbctest.TimeoutOneSecond, func() any {
				audit(c, "before-deadline")
				time.Sleep(1300 * time.Millisecond)
				return c.JDBC.QueryForObjectType(c.Th, count, integerClass)
			})
		})
		c.Step("within", func() any {
			return c.Tx(jdbctest.TimeoutOneSecond, func() any { return auditAny(c, "within-deadline") })
		})
		c.Step("expires-without-statement", func() any {
			return c.Tx(jdbctest.TimeoutOneSecond, func() any {
				audit(c, "committed-late")
				time.Sleep(1300 * time.Millisecond)
				return "returned"
			})
		})
		c.Peer("peer-end", whats)
	},

	"tx/threads": func(c *Ctx) {
		c.Step("outer", func() any {
			return c.Tx(jdbctest.Required, func() any {
				audit(c, "main")
				c.OnNewThread(func(th *java.Thread) {
					main := c.Th
					c.Th = th
					defer func() { c.Th = main }()
					state(c, "other-thread")
					audit(c, "other")
				})
				boom("main failed")
				return nil
			})
		})
		c.Peer("peer-after", whats)
	},

	"tx/connection-reuse": func(c *Ctx) {
		c.Step("first", func() any { return auditAny(c, "1") })
		c.Step("second", func() any { return auditAny(c, "2") })
		c.Step("in-transaction", func() any { return c.Tx(jdbctest.Required, func() any { return auditAny(c, "3") }) })
		pair := func(a, b string) func() any {
			return func() any {
				return c.Tx(jdbctest.Required, func() any {
					audit(c, a)
					return c.Tx(jdbctest.RequiresNew, func() any { return auditAny(c, b) })
				})
			}
		}
		c.Step("requires-new-pair", pair("4", "5"))
		c.Step("after", func() any { return auditAny(c, "6") })
		c.Step("requires-new-pair-again", pair("7", "8"))
	},

	"tx/pool-exhausted": func(c *Ctx) {
		c.Step("five-deep", func() any {
			return c.Tx(jdbctest.Required, func() any {
				audit(c, "d1")
				return c.Tx(jdbctest.RequiresNew, func() any {
					audit(c, "d2")
					return c.Tx(jdbctest.RequiresNew, func() any {
						audit(c, "d3")
						return c.Tx(jdbctest.RequiresNew, func() any {
							audit(c, "d4")
							c.Step("fifth", func() any {
								return c.Tx(jdbctest.RequiresNew, func() any { return auditAny(c, "d5") })
							})
							c.Step("template-without-transaction", func() any {
								return c.Tx(jdbctest.NotSupported, func() any { return auditAny(c, "d6") })
							})
							return "fourth returned"
						})
					})
				})
			})
		})
		c.Peer("peer-end", whats)
	},
}
