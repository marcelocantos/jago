// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package tx_test

import (
	"testing"

	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/jdbc/jdbctest"
	"github.com/marcelocantos/jago/rt/tx"
)

// The Go twins of the recorder's TxScenarios.java. Each runs the same
// steps through rt/tx and rt/jdbc; TestFixtures compares what happened
// (values, exceptions, the server's statement log per connection, the
// final tables, what a second connection saw) with what real Spring
// did.

type (
	Ctx = jdbctest.Ctx
)

const (
	count = "SELECT count(*) FROM audit"
	whats = "SELECT what FROM audit ORDER BY id"
)

var (
	integerClass = java.JDKClass("java.lang.Integer")
	stringClass  = java.JDKClass("java.lang.String")
)

func audit(c *Ctx, what string) int32 {
	return c.JDBC.UpdateArgs(c.Th, "INSERT INTO audit (what) VALUES (?)", []any{what})
}

func auditAny(c *Ctx, what string) any { return java.BoxInt(audit(c, what)) }

func boom(message string) { jdbctest.Throw(jdbctest.New[jdbctest.AppRuntimeProblem](message)) }

func show(c *Ctx, setting string) string {
	return c.JDBC.QueryForObjectType(c.Th, "SHOW "+setting, stringClass).(string)
}

func boolText(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

// state records the thread-bound transaction state under a prefix.
func state(c *Ctx, prefix string) {
	c.Note(prefix+".actual-active", tx.IsActualTransactionActive(c.Th))
	c.Note(prefix+".sync-active", tx.IsSynchronizationActive(c.Th))
	c.Note(prefix+".read-only", tx.IsCurrentTransactionReadOnly(c.Th))
	c.Note(prefix+".name", tx.GetCurrentTransactionName(c.Th))
	if level := tx.GetCurrentTransactionIsolationLevel(c.Th); level != nil {
		c.Note(prefix+".isolation", level)
	} else {
		c.Note(prefix+".isolation", nil)
	}
	c.Step(prefix+".status", func() any {
		st := tx.CurrentTransactionStatus(c.Th)
		return "new=" + boolText(st.IsNewTransaction()) + " has=" + boolText(st.HasTransaction()) +
			" savepoint=" + boolText(st.HasSavepoint()) + " rollbackOnly=" + boolText(st.IsRollbackOnly()) +
			" completed=" + boolText(st.IsCompleted()) + " readOnly=" + boolText(st.IsReadOnly()) +
			" nested=" + boolText(st.IsNested()) + " name=" + st.GetTransactionName()
	})
}

// sync is a synchronization that logs every callback.
type sync struct {
	log   *[]any
	name  string
	order int32
}

func (s *sync) add(event string)              { *s.log = append(*s.log, s.name+"."+event) }
func (s *sync) GetOrder() int32               { return s.order }
func (s *sync) Suspend(*java.Thread)          { s.add("suspend") }
func (s *sync) Resume(*java.Thread)           { s.add("resume") }
func (s *sync) Flush(*java.Thread)            { s.add("flush") }
func (s *sync) BeforeCompletion(*java.Thread) { s.add("beforeCompletion") }
func (s *sync) AfterCommit(*java.Thread)      { s.add("afterCommit") }
func (s *sync) BeforeCommit(_ *java.Thread, readOnly bool) {
	s.add("beforeCommit(" + boolText(readOnly) + ")")
}
func (s *sync) AfterCompletion(_ *java.Thread, status int32) {
	s.add("afterCompletion(" + java.IntToString(status) + ")")
}

func logList(log []any) java.List {
	l := java.NewArrayList()
	for _, e := range log {
		l.Add(e)
	}
	return l
}

// callbacks is an anonymous TransactionSynchronization that overrides
// some methods.
type afterCommitSync struct{ f func() }

func (s *afterCommitSync) AfterCommit(*java.Thread) { s.f() }

type beforeCommitSync struct{ f func() }

func (s *beforeCommitSync) BeforeCommit(*java.Thread, bool) { s.f() }

type beforeCompletionSync struct{ f func() }

func (s *beforeCompletionSync) BeforeCompletion(*java.Thread) { s.f() }

type afterCompletionSync struct{ f func(status int32) }

func (s *afterCompletionSync) AfterCompletion(_ *java.Thread, status int32) { s.f(status) }

var scenarios = map[string]jdbctest.Scenario{
	"tx/required-commit": func(c *Ctx) {
		c.Step("outer", func() any {
			return c.Tx(jdbctest.Required, func() any {
				audit(c, "a")
				c.Peer("peer-inside", count)
				audit(c, "b")
				return "done"
			})
		})
		c.Peer("peer-after", count)
	},

	"tx/required-rollback-runtime": func(c *Ctx) {
		c.Step("outer", func() any {
			return c.Tx(jdbctest.Required, func() any {
				audit(c, "a")
				boom("boom")
				return nil
			})
		})
		c.Peer("peer-after", count)
	},

	"tx/checked-exception-commits": func(c *Ctx) {
		c.Step("outer", func() any {
			return c.Tx(jdbctest.Required, func() any {
				audit(c, "a")
				jdbctest.Throw(jdbctest.New[jdbctest.CheckedProblem]("checked"))
				return nil
			})
		})
		c.Peer("peer-after", count)
	},

	"tx/error-rolls-back": func(c *Ctx) {
		c.Step("outer", func() any {
			return c.Tx(jdbctest.Required, func() any {
				audit(c, "a")
				jdbctest.Throw(jdbctest.New[jdbctest.AppError]("error"))
				return nil
			})
		})
		c.Peer("peer-after", count)
	},

	"tx/rollback-rules": func(c *Ctx) {
		try := func(name string, attrs *tx.Attributes, what string, ex java.Throwable) {
			c.Step(name, func() any {
				return c.Tx(attrs, func() any {
					audit(c, what)
					jdbctest.Throw(ex)
					return nil
				})
			})
		}
		try("rollbackFor-checked", jdbctest.RollbackForChecked, "rollbackFor-checked", jdbctest.New[jdbctest.CheckedProblem]("x"))
		try("rollbackFor-subclass", jdbctest.RollbackForChecked, "rollbackFor-subclass", jdbctest.New[jdbctest.SubCheckedProblem]("x"))
		try("rollbackFor-other-checked", jdbctest.RollbackForChecked, "rollbackFor-other-checked", java.New1((*java.IOException).InitM, "x"))
		try("rollbackFor-runtime-still-rolls-back", jdbctest.RollbackForChecked, "rollbackFor-runtime", java.NewIllegalStateException("x"))
		try("noRollbackFor-runtime", jdbctest.NoRollbackForRuntime, "noRollbackFor-runtime", jdbctest.New[jdbctest.AppRuntimeProblem]("x"))
		try("noRollbackFor-subclass", jdbctest.NoRollbackForRuntime, "noRollbackFor-subclass", jdbctest.New[jdbctest.SpecialProblem]("x"))
		try("noRollbackFor-other-runtime", jdbctest.NoRollbackForRuntime, "noRollbackFor-other-runtime", java.NewIllegalStateException("x"))
		try("both-checked", jdbctest.RollbackForExceptionExceptSub, "both-checked", jdbctest.New[jdbctest.CheckedProblem]("x"))
		try("both-sub", jdbctest.RollbackForExceptionExceptSub, "both-sub", jdbctest.New[jdbctest.SubCheckedProblem]("x"))
		try("both-runtime", jdbctest.RollbackForExceptionExceptSub, "both-runtime", java.NewIllegalArgumentException("x"))
		try("both-error", jdbctest.RollbackForExceptionExceptSub, "both-error", jdbctest.New[jdbctest.AppError]("x"))
		try("pattern-sub", jdbctest.RollbackForPattern, "pattern-sub", jdbctest.New[jdbctest.SubCheckedProblem]("x"))
		try("pattern-other", jdbctest.RollbackForPattern, "pattern-other", java.New1((*java.IOException).InitM, "x"))
		try("noRollback-pattern-special", jdbctest.NoRollbackForPattern, "noRollback-pattern-special", jdbctest.New[jdbctest.SpecialProblem]("x"))
		try("noRollback-pattern-parent", jdbctest.NoRollbackForPattern, "noRollback-pattern-parent", jdbctest.New[jdbctest.AppRuntimeProblem]("x"))
	},

	"tx/empty-transaction": func(c *Ctx) {
		nothing := func() any { return "nothing" }
		c.Step("required", func() any { return c.Tx(jdbctest.Required, nothing) })
		c.Step("read-only", func() any { return c.Tx(jdbctest.ReadOnly, nothing) })
		c.Step("requires-new-in-required", func() any {
			return c.Tx(jdbctest.Required, func() any { return c.Tx(jdbctest.RequiresNew, nothing) })
		})
		c.Step("nested-in-required", func() any {
			return c.Tx(jdbctest.Required, func() any { return c.Tx(jdbctest.Nested, nothing) })
		})
		c.Step("rollback", func() any {
			return c.Tx(jdbctest.Required, func() any {
				boom("nothing to roll back")
				return nil
			})
		})
		c.Step("serializable", func() any { return c.Tx(jdbctest.Serializable, nothing) })
	},

	"tx/read-only": func(c *Ctx) {
		c.Step("reads", func() any {
			return c.Tx(jdbctest.ReadOnly, func() any {
				n := c.JDBC.QueryForObjectType(c.Th, "SELECT count(*) FROM account", integerClass).(*int32)
				return java.IntToString(*n) + "/" + show(c, "transaction_read_only")
			})
		})
		c.Step("after", func() any { return show(c, "transaction_read_only") })
		c.Step("write-escapes", func() any { return c.Tx(jdbctest.ReadOnly, func() any { return auditAny(c, "never") }) })
		c.Step("write-caught", func() any {
			return c.Tx(jdbctest.ReadOnly, func() any {
				c.Step("write", func() any { return auditAny(c, "never") })
				c.Step("read-after-failure", func() any { return c.JDBC.QueryForObjectType(c.Th, count, integerClass) })
				return "returned"
			})
		})
		c.Step("usable-after", func() any { return auditAny(c, "after") })
	},

	"tx/isolation": func(c *Ctx) {
		iso := func() any { return show(c, "transaction_isolation") }
		c.Step("default", func() any { return c.Tx(jdbctest.Required, iso) })
		c.Step("serializable", func() any { return c.Tx(jdbctest.Serializable, iso) })
		c.Step("after-serializable", iso)
		c.Step("repeatable-read-read-only", func() any {
			return c.Tx(jdbctest.RepeatableReadRO, func() any {
				return show(c, "transaction_isolation") + "/" + show(c, "transaction_read_only")
			})
		})
		c.Step("read-committed", func() any { return c.Tx(jdbctest.ReadCommitted, iso) })
		c.Step("read-uncommitted", func() any { return c.Tx(jdbctest.ReadUncommitted, iso) })
		c.Step("serializable-rollback", func() any {
			return c.Tx(jdbctest.Serializable, func() any {
				audit(c, "never")
				boom("x")
				return nil
			})
		})
		c.Step("inner-isolation-ignored", func() any {
			return c.Tx(jdbctest.Required, func() any { return c.Tx(jdbctest.Serializable, iso) })
		})
		c.Step("requires-new-serializable-inside", func() any {
			return c.Tx(jdbctest.Required, func() any {
				audit(c, "outer")
				return c.Tx(jdbctest.RequiresNew, func() any { return c.Tx(jdbctest.Serializable, iso) })
			})
		})
	},

	"tx/required-joins": func(c *Ctx) {
		c.Step("outer", func() any {
			return c.Tx(jdbctest.Required, func() any {
				audit(c, "a")
				inner := c.Tx(jdbctest.Required, func() any {
					audit(c, "b")
					return "inner"
				})
				audit(c, "c")
				return inner
			})
		})
	},

	"tx/inner-fails-caught": func(c *Ctx) {
		c.Step("outer", func() any {
			return c.Tx(jdbctest.Required, func() any {
				audit(c, "a")
				c.Step("inner", func() any {
					return c.Tx(jdbctest.Required, func() any {
						audit(c, "b")
						boom("inner failed")
						return nil
					})
				})
				audit(c, "c")
				return "outer returned"
			})
		})
		c.Peer("peer-after", count)
	},

	"tx/inner-checked-caught": func(c *Ctx) {
		c.Step("outer", func() any {
			return c.Tx(jdbctest.Required, func() any {
				audit(c, "a")
				c.Step("inner", func() any {
					return c.Tx(jdbctest.Required, func() any {
						audit(c, "b")
						jdbctest.Throw(jdbctest.New[jdbctest.CheckedProblem]("inner checked"))
						return nil
					})
				})
				return "outer returned"
			})
		})
		c.Peer("peer-after", count)
	},

	"tx/inner-fails-propagates": func(c *Ctx) {
		c.Step("outer", func() any {
			return c.Tx(jdbctest.Required, func() any {
				audit(c, "a")
				return c.Tx(jdbctest.Required, func() any {
					audit(c, "b")
					boom("inner failed")
					return nil
				})
			})
		})
		c.Peer("peer-after", count)
	},

	"tx/requires-new-commits-outer-rolls-back": func(c *Ctx) {
		c.Step("outer", func() any {
			return c.Tx(jdbctest.Required, func() any {
				audit(c, "outer")
				c.Tx(jdbctest.RequiresNew, func() any { return auditAny(c, "inner") })
				c.Peer("peer-inside", whats)
				boom("outer failed")
				return nil
			})
		})
		c.Peer("peer-after", whats)
	},

	"tx/requires-new-fails-outer-commits": func(c *Ctx) {
		c.Step("outer", func() any {
			return c.Tx(jdbctest.Required, func() any {
				audit(c, "outer-1")
				c.Step("inner", func() any {
					return c.Tx(jdbctest.RequiresNew, func() any {
						audit(c, "inner")
						boom("inner failed")
						return nil
					})
				})
				audit(c, "outer-2")
				return "ok"
			})
		})
		c.Peer("peer-after", whats)
	},

	"tx/requires-new-no-outer": func(c *Ctx) {
		c.Step("call", func() any { return c.Tx(jdbctest.RequiresNew, func() any { return auditAny(c, "only") }) })
	},

	"tx/requires-new-chain": func(c *Ctx) {
		c.Step("outer", func() any {
			return c.Tx(jdbctest.Required, func() any {
				return c.Tx(jdbctest.RequiresNew, func() any {
					return c.Tx(jdbctest.RequiresNew, func() any {
						audit(c, "third")
						return "deep"
					})
				})
			})
		})
		c.Step("outer-writes-after", func() any {
			return c.Tx(jdbctest.Required, func() any {
				c.Tx(jdbctest.RequiresNew, func() any { return auditAny(c, "inner-first") })
				return auditAny(c, "outer-last")
			})
		})
	},

	"tx/nested-rollback": func(c *Ctx) {
		c.Step("outer", func() any {
			return c.Tx(jdbctest.Required, func() any {
				audit(c, "a")
				c.Step("nested", func() any {
					return c.Tx(jdbctest.Nested, func() any {
						audit(c, "b")
						boom("nested failed")
						return nil
					})
				})
				audit(c, "c")
				return "ok"
			})
		})
		c.Peer("peer-after", whats)
	},

	"tx/nested-commit": func(c *Ctx) {
		c.Step("outer", func() any {
			return c.Tx(jdbctest.Required, func() any {
				audit(c, "a")
				c.Tx(jdbctest.Nested, func() any { return auditAny(c, "b") })
				c.Tx(jdbctest.Nested, func() any {
					return c.Tx(jdbctest.Nested, func() any { return auditAny(c, "c") })
				})
				audit(c, "d")
				return "ok"
			})
		})
	},

	"tx/nested-no-outer": func(c *Ctx) {
		c.Step("commit", func() any { return c.Tx(jdbctest.Nested, func() any { return auditAny(c, "a") }) })
		c.Step("rollback", func() any {
			return c.Tx(jdbctest.Nested, func() any {
				audit(c, "b")
				boom("x")
				return nil
			})
		})
	},

	"tx/nested-first-statement": func(c *Ctx) {
		c.Step("outer", func() any {
			return c.Tx(jdbctest.Required, func() any {
				return c.Tx(jdbctest.Nested, func() any { return auditAny(c, "a") })
			})
		})
		c.Step("outer-rollback-first", func() any {
			return c.Tx(jdbctest.Required, func() any {
				c.Step("nested", func() any {
					return c.Tx(jdbctest.Nested, func() any {
						boom("nothing done")
						return nil
					})
				})
				return auditAny(c, "b")
			})
		})
	},

	"tx/nested-outer-fails": func(c *Ctx) {
		c.Step("outer", func() any {
			return c.Tx(jdbctest.Required, func() any {
				c.Tx(jdbctest.Nested, func() any { return auditAny(c, "nested") })
				boom("outer failed")
				return nil
			})
		})
		c.Peer("peer-after", count)
	},

	"tx/nested-inner-required-fails": func(c *Ctx) {
		c.Step("outer", func() any {
			return c.Tx(jdbctest.Required, func() any {
				audit(c, "a")
				c.Step("nested", func() any {
					return c.Tx(jdbctest.Nested, func() any {
						audit(c, "b")
						c.Step("participant", func() any {
							return c.Tx(jdbctest.Required, func() any {
								boom("participant failed")
								return nil
							})
						})
						return "nested returned"
					})
				})
				audit(c, "c")
				return "outer returned"
			})
		})
		c.Peer("peer-after", whats)
	},

	"tx/mandatory": func(c *Ctx) {
		c.Step("without", func() any { return c.Tx(jdbctest.Mandatory, func() any { return auditAny(c, "never") }) })
		c.Step("with", func() any {
			return c.Tx(jdbctest.Required, func() any {
				return c.Tx(jdbctest.Mandatory, func() any { return auditAny(c, "joined") })
			})
		})
	},

	"tx/never": func(c *Ctx) {
		c.Step("without", func() any { return c.Tx(jdbctest.Never, func() any { return auditAny(c, "autocommit") }) })
		c.Step("with", func() any {
			return c.Tx(jdbctest.Required, func() any {
				audit(c, "outer")
				c.Step("inner", func() any { return c.Tx(jdbctest.Never, func() any { return auditAny(c, "never") }) })
				return "outer commits"
			})
		})
	},

	"tx/supports": func(c *Ctx) {
		c.Step("without", func() any {
			return c.Tx(jdbctest.Supports, func() any {
				state(c, "without")
				audit(c, "s1")
				return auditAny(c, "s2")
			})
		})
		c.Step("without-throws", func() any {
			return c.Tx(jdbctest.Supports, func() any {
				audit(c, "s3")
				boom("no transaction to roll back")
				return nil
			})
		})
		c.Step("with", func() any {
			return c.Tx(jdbctest.Required, func() any {
				return c.Tx(jdbctest.Supports, func() any {
					state(c, "with")
					return auditAny(c, "s4")
				})
			})
		})
	},

	"tx/not-supported": func(c *Ctx) {
		c.Step("outer", func() any {
			return c.Tx(jdbctest.Required, func() any {
				audit(c, "outer")
				c.Tx(jdbctest.NotSupported, func() any {
					state(c, "suspended")
					return auditAny(c, "outside")
				})
				c.Peer("peer-inside", whats)
				state(c, "resumed")
				boom("outer failed")
				return nil
			})
		})
		c.Peer("peer-after", whats)
		c.Step("no-outer", func() any { return c.Tx(jdbctest.NotSupported, func() any { return auditAny(c, "plain") }) })
	},

	"tx/set-rollback-only": func(c *Ctx) {
		c.Step("outer", func() any {
			return c.Tx(jdbctest.Required, func() any {
				audit(c, "a")
				tx.CurrentTransactionStatus(c.Th).SetRollbackOnly()
				state(c, "marked")
				return "returned normally"
			})
		})
		c.Peer("peer-after", count)
		c.Step("inner-marks", func() any {
			return c.Tx(jdbctest.Required, func() any {
				audit(c, "b")
				c.Tx(jdbctest.Required, func() any {
					tx.CurrentTransactionStatus(c.Th).SetRollbackOnly()
					return nil
				})
				state(c, "outer-after-inner-mark")
				return "outer returned"
			})
		})
		c.Peer("peer-after-inner", count)
		c.Step("no-transaction", func() any { return tx.CurrentTransactionStatus(c.Th) })
		c.Step("nested-marks", func() any {
			return c.Tx(jdbctest.Required, func() any {
				audit(c, "c")
				c.Tx(jdbctest.Nested, func() any {
					audit(c, "d")
					tx.CurrentTransactionStatus(c.Th).SetRollbackOnly()
					return nil
				})
				return auditAny(c, "e")
			})
		})
		c.Peer("peer-after-nested", whats)
	},

	"tx/state": func(c *Ctx) {
		in := func(attrs *tx.Attributes, prefix string) {
			c.Tx(attrs, func() any {
				state(c, prefix)
				return nil
			})
		}
		state(c, "none")
		c.Tx(jdbctest.Required, func() any {
			state(c, "required")
			in(jdbctest.Required, "required-required")
			in(jdbctest.RequiresNew, "required-requiresNew")
			in(jdbctest.Nested, "required-nested")
			in(jdbctest.ReadOnly, "required-readOnly")
			state(c, "required-plain")
			return nil
		})
		in(jdbctest.ReadOnly, "readOnly")
		in(jdbctest.Serializable, "serializable")
		in(jdbctest.SupportsReadOnly, "supportsReadOnly")
		in(jdbctest.NotSupported, "notSupported")
		in(jdbctest.Nested, "nested")
		state(c, "plain")
	},

	"tx/read-only-propagation": func(c *Ctx) {
		c.Step("ro-then-requires-new", func() any {
			return c.Tx(jdbctest.ReadOnly, func() any {
				return c.Tx(jdbctest.RequiresNew, func() any { return auditAny(c, "rw-inner") })
			})
		})
		c.Step("rw-then-ro-participant", func() any {
			return c.Tx(jdbctest.Required, func() any {
				return c.Tx(jdbctest.ReadOnly, func() any { return auditAny(c, "ro-participant") })
			})
		})
		c.Step("ro-then-rw-participant", func() any {
			return c.Tx(jdbctest.ReadOnly, func() any {
				return c.Tx(jdbctest.Required, func() any { return auditAny(c, "never") })
			})
		})
		c.Step("requires-new-read-only", func() any {
			return c.Tx(jdbctest.Required, func() any {
				audit(c, "outer")
				c.Step("inner", func() any {
					return c.Tx(jdbctest.RequiresNewReadOnly, func() any { return auditAny(c, "never") })
				})
				return "outer commits"
			})
		})
		c.Step("supports-read-only-no-tx", func() any {
			return c.Tx(jdbctest.SupportsReadOnly, func() any { return auditAny(c, "supports-ro") })
		})
	},

	"tx/synchronization": func(c *Ctx) {
		var log []any
		reg := func(name string, order int32) {
			tx.RegisterSynchronization(c.Th, &sync{log: &log, name: name, order: order})
		}
		c.Step("commit", func() any {
			return c.Tx(jdbctest.Required, func() any {
				reg("second", 2)
				reg("first", 1)
				reg("lowest", 2147483647)
				audit(c, "a")
				log = append(log, "body-done")
				return "ok"
			})
		})
		c.Note("commit-log", logList(log))
		log = nil
		c.Step("rollback", func() any {
			return c.Tx(jdbctest.Required, func() any {
				reg("s", 0)
				audit(c, "b")
				boom("x")
				return nil
			})
		})
		c.Note("rollback-log", logList(log))
		log = nil
		c.Step("outside", func() any {
			reg("s", 0)
			return nil
		})
		c.Step("read-only", func() any {
			return c.Tx(jdbctest.ReadOnly, func() any {
				reg("ro", 0)
				return nil
			})
		})
		c.Note("read-only-log", logList(log))
		log = nil
		c.Step("supports-without-transaction", func() any {
			return c.Tx(jdbctest.Supports, func() any {
				reg("sup", 0)
				audit(c, "c")
				return nil
			})
		})
		c.Note("supports-log", logList(log))
		log = nil
		c.Step("rollback-only", func() any {
			return c.Tx(jdbctest.Required, func() any {
				reg("ro", 0)
				tx.CurrentTransactionStatus(c.Th).SetRollbackOnly()
				return nil
			})
		})
		c.Note("rollback-only-log", logList(log))
	},

	"tx/synchronization-scopes": func(c *Ctx) {
		var log []any
		reg := func(name string) {
			tx.RegisterSynchronization(c.Th, &sync{log: &log, name: name})
		}
		c.Step("participant-and-new", func() any {
			return c.Tx(jdbctest.Required, func() any {
				reg("outer")
				c.Tx(jdbctest.Required, func() any {
					reg("participant")
					return nil
				})
				log = append(log, "after-participant")
				c.Tx(jdbctest.RequiresNew, func() any {
					reg("new")
					audit(c, "inner")
					return nil
				})
				log = append(log, "after-new")
				c.Tx(jdbctest.Nested, func() any {
					reg("nested")
					return nil
				})
				log = append(log, "after-nested")
				c.Tx(jdbctest.NotSupported, func() any {
					reg("not-supported")
					return nil
				})
				log = append(log, "after-not-supported")
				return nil
			})
		})
		c.Note("log", logList(log))
	},

	"tx/synchronization-callbacks-use-jdbc": func(c *Ctx) {
		c.Step("after-commit-writes", func() any {
			return c.Tx(jdbctest.Required, func() any {
				audit(c, "body")
				tx.RegisterSynchronization(c.Th, &afterCommitSync{func() {
					state(c, "in-after-commit")
					audit(c, "after-commit")
				}})
				return "ok"
			})
		})
		c.Peer("peer-after-commit-writes", whats)
		c.Step("after-commit-requires-new", func() any {
			return c.Tx(jdbctest.Required, func() any {
				audit(c, "body-2")
				tx.RegisterSynchronization(c.Th, &afterCommitSync{func() {
					c.Tx(jdbctest.RequiresNew, func() any { return auditAny(c, "after-commit-new") })
				}})
				return "ok"
			})
		})
		c.Step("before-commit-writes", func() any {
			return c.Tx(jdbctest.Required, func() any {
				tx.RegisterSynchronization(c.Th, &beforeCommitSync{func() { audit(c, "before-commit") }})
				return "ok"
			})
		})
		c.Step("after-completion-writes", func() any {
			return c.Tx(jdbctest.Required, func() any {
				audit(c, "body-3")
				tx.RegisterSynchronization(c.Th, &afterCompletionSync{func(status int32) {
					state(c, "in-after-completion")
					audit(c, "after-completion-"+java.IntToString(status))
				}})
				return "ok"
			})
		})
		c.Peer("peer-end", whats)
	},

	"tx/synchronization-throws": func(c *Ctx) {
		var log []any
		other := func() { tx.RegisterSynchronization(c.Th, &sync{log: &log, name: "other", order: 5}) }
		c.Step("before-commit-throws", func() any {
			return c.Tx(jdbctest.Required, func() any {
				audit(c, "bc")
				tx.RegisterSynchronization(c.Th, &beforeCommitSync{func() { boom("beforeCommit failed") }})
				other()
				return "ok"
			})
		})
		c.Note("before-commit-log", logList(log))
		log = nil
		c.Step("after-commit-throws", func() any {
			return c.Tx(jdbctest.Required, func() any {
				audit(c, "ac")
				tx.RegisterSynchronization(c.Th, &afterCommitSync{func() { boom("afterCommit failed") }})
				other()
				return "ok"
			})
		})
		c.Note("after-commit-log", logList(log))
		log = nil
		c.Step("before-completion-throws", func() any {
			return c.Tx(jdbctest.Required, func() any {
				audit(c, "bcomp")
				tx.RegisterSynchronization(c.Th, &beforeCompletionSync{func() { boom("beforeCompletion failed") }})
				other()
				return "ok"
			})
		})
		c.Note("before-completion-log", logList(log))
		log = nil
		c.Step("after-completion-throws", func() any {
			return c.Tx(jdbctest.Required, func() any {
				audit(c, "acomp")
				tx.RegisterSynchronization(c.Th, &afterCompletionSync{func(int32) { boom("afterCompletion failed") }})
				other()
				return "ok"
			})
		})
		c.Note("after-completion-log", logList(log))
		c.Peer("peer-end", whats)
	},
}

func TestFixtures(t *testing.T) {
	suite := jdbctest.Start(t)
	all := map[string]jdbctest.Scenario{}
	for name, s := range scenarios {
		all[name] = s
	}
	for name, s := range moreScenarios {
		all[name] = s
	}
	for name, s := range reviewTxScenarios(suite.Postgres()) {
		all[name] = s
	}
	for name, s := range siblingScenarios {
		all[name] = s
	}
	for name, s := range r2TxScenarios() {
		all[name] = s
	}
	suite.Replay(t, "tx", all)
}
