package tx_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	gosync "sync"
	"testing"
	"time"

	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/jdbc"
	"github.com/marcelocantos/jago/rt/jdbc/jdbctest"
	"github.com/marcelocantos/jago/rt/tx"
)

var (
	revRollbackForRuntimeExceptSpecial = &tx.Attributes{
		Method:        "jago.recorder.ReviewTxService.rollbackForRuntimeExceptSpecial",
		RollbackFor:   []string{"jago.recorder.TxService$AppRuntimeProblem"},
		NoRollbackFor: []string{"jago.recorder.TxService$SpecialProblem"},
	}
	revNoRollbackForExceptionExceptSub = &tx.Attributes{
		Method:        "jago.recorder.ReviewTxService.noRollbackForExceptionExceptSub",
		NoRollbackFor: []string{"java.lang.Exception"},
		RollbackFor:   []string{"jago.recorder.TxService$SubCheckedProblem"},
	}
	revTieSameChecked = &tx.Attributes{
		Method:        "jago.recorder.ReviewTxService.tieSameChecked",
		RollbackFor:   []string{"jago.recorder.TxService$CheckedProblem"},
		NoRollbackFor: []string{"jago.recorder.TxService$CheckedProblem"},
	}
	revTieSameRuntime = &tx.Attributes{
		Method:        "jago.recorder.ReviewTxService.tieSameRuntime",
		RollbackFor:   []string{"jago.recorder.TxService$AppRuntimeProblem"},
		NoRollbackFor: []string{"jago.recorder.TxService$AppRuntimeProblem"},
	}
	revPatternRollbackExceptSub = &tx.Attributes{
		Method:                 "jago.recorder.ReviewTxService.patternRollbackExceptSub",
		RollbackForClassName:   []string{"CheckedProblem"},
		NoRollbackForClassName: []string{"SubCheckedProblem"},
	}
	revSerializableReadOnly = &tx.Attributes{
		Method:    "jago.recorder.ReviewTxService.serializableReadOnly",
		Isolation: tx.IsolationSerializable,
		ReadOnly:  true,
	}
	revTimeoutFiveSeconds = &tx.Attributes{
		Method:  "jago.recorder.ReviewTxService.timeoutFiveSeconds",
		Timeout: 5,
	}
)

type customSync struct {
	beforeCommit    func(readOnly bool)
	afterCommit     func()
	afterCompletion func(status int32)
}

func (s *customSync) BeforeCommit(_ *java.Thread, readOnly bool) {
	if s.beforeCommit != nil {
		s.beforeCommit(readOnly)
	}
}
func (s *customSync) AfterCommit(*java.Thread) {
	if s.afterCommit != nil {
		s.afterCommit()
	}
}
func (s *customSync) AfterCompletion(_ *java.Thread, status int32) {
	if s.afterCompletion != nil {
		s.afterCompletion(status)
	}
}

func newReviewPool(pg *jdbctest.Postgres, maxSize int, timeoutMs int, poolName string) *jdbc.DataSource {
	env := jdbctest.Env{
		"spring.datasource.url":                        pg.JDBCURL(),
		"spring.datasource.username":                   pg.User,
		"spring.datasource.password":                   pg.Password,
		"spring.datasource.hikari.maximum-pool-size":   strconv.Itoa(maxSize),
		"spring.datasource.hikari.connection-timeout":  strconv.Itoa(timeoutMs),
		"spring.datasource.hikari.pool-name":           poolName,
	}
	zone, _ := time.LoadLocation(jdbctest.Zone)
	ds, err := jdbc.NewDataSourceArgs(&jdbc.DataSourceArgs{Env: env, Zone: zone})
	if err != nil {
		panic(err)
	}
	return ds
}

func reviewTxScenarios(pg *jdbctest.Postgres) map[string]jdbctest.Scenario {
	return map[string]jdbctest.Scenario{
		"tx/review-requires-new-in-nested-in-required": func(c *Ctx) {
			c.Step("case-a", func() any {
				return c.Tx(jdbctest.Required, func() any {
					audit(c, "a-req-1")
					c.Tx(jdbctest.Nested, func() any {
						audit(c, "a-nest-1")
						c.Step("a-rn", func() any {
							return c.Tx(jdbctest.RequiresNew, func() any {
								audit(c, "a-rn-1")
								boom("rn-fail-a")
								return nil
							})
						})
						audit(c, "a-nest-2")
						return "nest-ok"
					})
					audit(c, "a-req-2")
					return "req-ok"
				})
			})
			c.Peer("peer-a", whats)

			c.Step("case-b", func() any {
				return c.Tx(jdbctest.Required, func() any {
					audit(c, "b-req-1")
					c.Step("b-nest", func() any {
						return c.Tx(jdbctest.Nested, func() any {
							audit(c, "b-nest-1")
							c.Tx(jdbctest.RequiresNew, func() any {
								audit(c, "b-rn-1")
								boom("rn-fail-b")
								return nil
							})
							return "unreachable"
						})
					})
					audit(c, "b-req-2")
					return "req-ok-b"
				})
			})
			c.Peer("peer-b", whats)

			c.Step("case-c", func() any {
				return c.Tx(jdbctest.Required, func() any {
					audit(c, "c-req-1")
					c.Step("c-nest", func() any {
						return c.Tx(jdbctest.Nested, func() any {
							audit(c, "c-nest-1")
							c.Tx(jdbctest.RequiresNew, func() any { return auditAny(c, "c-rn-1") })
							boom("nest-fail-c")
							return nil
						})
					})
					audit(c, "c-req-2")
					return "req-ok-c"
				})
			})
			c.Peer("peer-c", whats)

			c.Step("case-d", func() any {
				return c.Tx(jdbctest.Required, func() any {
					audit(c, "d-req-1")
					c.Tx(jdbctest.Nested, func() any {
						audit(c, "d-nest-1")
						c.Tx(jdbctest.RequiresNew, func() any { return auditAny(c, "d-rn-1") })
						return "nest-ok"
					})
					boom("req-fail-d")
					return nil
				})
			})
			c.Peer("peer-d", whats)
		},

		"tx/review-rollback-only-unexpected": func(c *Ctx) {
			c.Step("inner-set-rollback-only", func() any {
				return c.Tx(jdbctest.Required, func() any {
					audit(c, "u1-outer")
					c.Tx(jdbctest.Required, func() any {
						audit(c, "u1-inner")
						tx.CurrentTransactionStatus(c.Th).SetRollbackOnly()
						return "inner-done"
					})
					audit(c, "u1-after")
					return "outer-done"
				})
			})
			c.Peer("peer-1", whats)

			c.Step("inner-throws-caught", func() any {
				return c.Tx(jdbctest.Required, func() any {
					audit(c, "u2-outer")
					c.Step("u2-inner", func() any {
						return c.Tx(jdbctest.Required, func() any {
							audit(c, "u2-inner")
							boom("boom")
							return nil
						})
					})
					return "outer-ok"
				})
			})
			c.Peer("peer-2", whats)

			c.Step("inner-throws-outer-throws-checked", func() any {
				return c.Tx(jdbctest.Required, func() any {
					audit(c, "u3-outer")
					c.Step("u3-inner", func() any {
						return c.Tx(jdbctest.Required, func() any {
							boom("inner-boom")
							return nil
						})
					})
					jdbctest.Throw(jdbctest.New[jdbctest.CheckedProblem]("outer-checked"))
					return nil
				})
			})
			c.Peer("peer-3", whats)

			c.Step("outer-self-rollback-only", func() any {
				return c.Tx(jdbctest.Required, func() any {
					audit(c, "u4-outer")
					tx.CurrentTransactionStatus(c.Th).SetRollbackOnly()
					return "outer-silent"
				})
			})
			c.Peer("peer-4", whats)
		},

		"tx/review-rollback-rules-specificity": func(c *Ctx) {
			c.Step("noRollback-sub-of-rollback-sub", func() any {
				return c.Tx(revRollbackForRuntimeExceptSpecial, func() any {
					audit(c, "sub-commits")
					jdbctest.Throw(jdbctest.New[jdbctest.SpecialProblem]("sub"))
					return nil
				})
			})
			c.Step("noRollback-sub-of-rollback-parent", func() any {
				return c.Tx(revRollbackForRuntimeExceptSpecial, func() any {
					audit(c, "parent-rolls-back")
					boom("parent")
					return nil
				})
			})
			c.Step("rollback-sub-of-noRollback-sub", func() any {
				return c.Tx(revNoRollbackForExceptionExceptSub, func() any {
					audit(c, "sub-rolls-back")
					jdbctest.Throw(jdbctest.New[jdbctest.SubCheckedProblem]("sub"))
					return nil
				})
			})
			c.Step("rollback-sub-of-noRollback-parent", func() any {
				return c.Tx(revNoRollbackForExceptionExceptSub, func() any {
					audit(c, "checked-commits")
					jdbctest.Throw(jdbctest.New[jdbctest.CheckedProblem]("parent"))
					return nil
				})
			})
			c.Step("tie-same-checked", func() any {
				return c.Tx(revTieSameChecked, func() any {
					audit(c, "tie-checked")
					jdbctest.Throw(jdbctest.New[jdbctest.CheckedProblem]("tie"))
					return nil
				})
			})
			c.Step("tie-same-runtime", func() any {
				return c.Tx(revTieSameRuntime, func() any {
					audit(c, "tie-runtime")
					boom("tie")
					return nil
				})
			})
			c.Step("pattern-sub", func() any {
				return c.Tx(revPatternRollbackExceptSub, func() any {
					audit(c, "pat-sub")
					jdbctest.Throw(jdbctest.New[jdbctest.SubCheckedProblem]("pat-sub"))
					return nil
				})
			})
			c.Step("pattern-parent", func() any {
				return c.Tx(revPatternRollbackExceptSub, func() any {
					audit(c, "pat-parent")
					jdbctest.Throw(jdbctest.New[jdbctest.CheckedProblem]("pat-parent"))
					return nil
				})
			})
			c.Peer("peer-end", whats)
		},

		"tx/review-template-checked-exception": func(c *Ctx) {
			tt := tx.NewTemplate(c.TM)
			c.Step("execute-checked", func() any {
				return tt.Execute(c.Th, func(th *java.Thread, status *tx.Status) any {
					audit(c, "tt-checked")
					jdbctest.Throw(jdbctest.New[jdbctest.CheckedProblem]("sneaky-checked"))
					return nil
				})
			})
			c.Run("execute-without-result-checked", func() {
				tt.ExecuteWithoutResult(c.Th, func(th *java.Thread, status *tx.Status) {
					audit(c, "tt-void-checked")
					jdbctest.Throw(jdbctest.New[jdbctest.CheckedProblem]("sneaky-void"))
				})
			})
			c.Step("execute-error", func() any {
				return tt.Execute(c.Th, func(th *java.Thread, status *tx.Status) any {
					audit(c, "tt-error")
					jdbctest.Throw(jdbctest.New[jdbctest.AppError]("tt-err"))
					return nil
				})
			})
			c.Peer("peer-end", whats)
		},

		"tx/review-sync-writes-after-commit-and-completion": func(c *Ctx) {
			c.Step("after-commit-and-completion", func() any {
				return c.Tx(jdbctest.Required, func() any {
					audit(c, "tx-main")
					tx.RegisterSynchronization(c.Th, &customSync{
						afterCommit: func() {
							c.Peer("peer-before-ac-write", whats)
							audit(c, "in-after-commit")
							c.Peer("peer-after-ac-write", whats)
						},
						afterCompletion: func(status int32) {
							audit(c, "in-after-completion-"+java.IntToString(status))
						},
					})
					return "ok"
				})
			})
			c.Peer("peer-after-a", whats)

			c.Step("after-completion-on-rollback", func() any {
				return c.Tx(jdbctest.Required, func() any {
					audit(c, "tx-rb-main")
					tx.RegisterSynchronization(c.Th, &customSync{
						afterCompletion: func(status int32) {
							audit(c, "in-after-completion-rb-"+java.IntToString(status))
						},
					})
					boom("rb")
					return nil
				})
			})
			c.Peer("peer-after-b", whats)

			c.Step("before-commit-sets-rollback-only", func() any {
				return c.Tx(jdbctest.Required, func() any {
					audit(c, "tx-bc-rbo")
					tx.RegisterSynchronization(c.Th, &customSync{
						beforeCommit: func(bool) {
							tx.CurrentTransactionStatus(c.Th).SetRollbackOnly()
						},
					})
					return "ok"
				})
			})
			c.Peer("peer-after-c", whats)
		},

		"tx/review-pool-state-restoration": func(c *Ctx) {
			c.Step("ser-ro", func() any {
				return c.Tx(revSerializableReadOnly, func() any {
					return show(c, "transaction_isolation") + "/" + show(c, "transaction_read_only")
				})
			})
			c.Step("after-ser-ro-plain", func() any {
				return show(c, "transaction_isolation") + "/" + show(c, "transaction_read_only")
			})
			c.Step("after-ser-ro-rw-tx", func() any {
				return c.Tx(jdbctest.Required, func() any {
					audit(c, "rw-after-ser-ro")
					return show(c, "transaction_isolation") + "/" + show(c, "transaction_read_only")
				})
			})

			c.Step("raw-dirty-close", func() any {
				con := c.DS.GetConnection(c.Th)
				defer con.Close()
				con.SetAutoCommit(false)
				con.SetReadOnly(true)
				con.SetTransactionIsolation(tx.IsolationSerializable)
				st := con.CreateStatement()
				defer st.Close()
				rs := st.ExecuteQuery("SELECT 1")
				defer rs.Close()
				rs.Next()
				return java.BoxInt(rs.GetInt(1))
			})
			c.Step("after-raw-dirty", func() any {
				con := c.DS.GetConnection(c.Th)
				defer con.Close()
				return boolText(con.GetAutoCommit()) + "/" + boolText(con.IsReadOnly()) + "/" + java.IntToString(con.GetTransactionIsolation())
			})

			c.Step("raw-failed-sql-close", func() any {
				con := c.DS.GetConnection(c.Th)
				defer con.Close()
				con.SetAutoCommit(false)
				st := con.CreateStatement()
				defer st.Close()
				var state string
				func() {
					defer func() {
						if r := recover(); r != nil {
							if sq, ok := java.Caught(r).(jdbc.SQLThrowable); ok {
								state = sq.As_SQLException().GetSQLState()
								return
							}
							panic(r)
						}
					}()
					st.ExecuteUpdate("INSERT INTO account (id, owner, balance) VALUES (1, 'dup', 1)")
				}()
				if state != "" {
					return state
				}
				return "no-error"
			})
			c.Step("usable-after-failed-close", func() any { return auditAny(c, "after-failed-close") })
		},

		"tx/review-two-threads-interleaving": func(c *Ctx) {
			// Pool size 1
			ds1 := newReviewPool(pg, 1, 500, "rev-pool-1")
			func() {
				defer ds1.Close()
				jt1 := jdbc.NewTemplate(ds1)
				tm1, err := jdbc.NewTransactionManager(ds1, nil)
				if err != nil {
					panic(err)
				}
				tt1 := tx.NewTemplate(tm1)
				aInTx := make(chan struct{})
				bDone := make(chan struct{})
				var bRes any
				var bThrown any
				var wg gosync.WaitGroup
				wg.Add(1)
				go func() {
					defer wg.Done()
					defer close(bDone)
					thB := java.NewThread(context.Background(), "tB")
					<-aInTx
					defer func() {
						if r := recover(); r != nil {
							bThrown = r
						}
					}()
					bRes = tt1.Execute(thB, func(th *java.Thread, st *tx.Status) any {
						return java.BoxInt(jt1.UpdateArgs(th, "INSERT INTO audit (what) VALUES (?)", []any{"p1-b-fail"}))
					})
				}()
				c.Step("pool1-threadA", func() any {
					return tt1.Execute(c.Th, func(th *java.Thread, st *tx.Status) any {
						jt1.UpdateArgs(th, "INSERT INTO audit (what) VALUES (?)", []any{"p1-a"})
						close(aInTx)
						<-bDone
						return "a-committed"
					})
				})
				wg.Wait()
				c.Step("pool1-threadB-contended", func() any {
					if bThrown != nil {
						panic(bThrown)
					}
					return bRes
				})
				c.Step("pool1-threadB-after", func() any {
					return tt1.Execute(c.Th, func(th *java.Thread, st *tx.Status) any {
						return java.BoxInt(jt1.UpdateArgs(th, "INSERT INTO audit (what) VALUES (?)", []any{"p1-b-ok"}))
					})
				})
			}()
			c.Peer("peer-after-pool1", whats)

			// Pool size 2
			ds2 := newReviewPool(pg, 2, 2000, "rev-pool-2")
			func() {
				defer ds2.Close()
				jt2 := jdbc.NewTemplate(ds2)
				tm2, err := jdbc.NewTransactionManager(ds2, nil)
				if err != nil {
					panic(err)
				}
				tt2 := tx.NewTemplate(tm2)
				aWrote := make(chan struct{})
				bCommitted := make(chan struct{})
				var bSaw java.List
				var bErr any
				var wg gosync.WaitGroup
				wg.Add(1)
				go func() {
					defer wg.Done()
					defer close(bCommitted)
					thB := java.NewThread(context.Background(), "tB2")
					<-aWrote
					defer func() {
						if r := recover(); r != nil {
							bErr = r
						}
					}()
					tt2.ExecuteWithoutResult(thB, func(th *java.Thread, st *tx.Status) {
						jt2.UpdateArgs(th, "INSERT INTO audit (what) VALUES (?)", []any{"p2-b"})
						bSaw = jt2.QueryForListType(th, "SELECT what FROM audit WHERE what LIKE 'p2-%' ORDER BY id", stringClass)
					})
				}()
				c.Step("pool2-threadA", func() any {
					return tt2.Execute(c.Th, func(th *java.Thread, st *tx.Status) any {
						jt2.UpdateArgs(th, "INSERT INTO audit (what) VALUES (?)", []any{"p2-a"})
						close(aWrote)
						<-bCommitted
						aSaw := jt2.QueryForListType(th, "SELECT what FROM audit WHERE what LIKE 'p2-%' ORDER BY id", stringClass)
						st.SetRollbackOnly()
						return aSaw
					})
				})
				wg.Wait()
				if bErr != nil {
					c.Note("pool2-b-err", jdbctest.Sprint(bErr))
				} else {
					c.Note("pool2-b-saw", bSaw)
				}
			}()
			c.Peer("peer-after-pool2", whats)
		},

		"tx/review-timeout-between-statements": func(c *Ctx) {
			c.Step("timeout-caught-in-same-tx", func() any {
				return c.Tx(jdbctest.TimeoutOneSecond, func() any {
					audit(c, "to-1")
					time.Sleep(1250 * time.Millisecond)
					c.Step("second-stmt-expired", func() any { return auditAny(c, "to-2") })
					return "returned-normally"
				})
			})
			c.Peer("peer-a", whats)

			tt := tx.NewTemplate(c.TM)
			tt.SetTimeout(1)
			c.Step("template-timeout", func() any {
				return tt.Execute(c.Th, func(th *java.Thread, st *tx.Status) any {
					audit(c, "tt-to-1")
					time.Sleep(1250 * time.Millisecond)
					return c.JDBC.QueryForObjectType(th, count, integerClass)
				})
			})

			zeroDef := tx.NewDefinition()
			zeroDef.SetTimeout(0)
			c.Step("timeout-zero", func() any {
				st := c.TM.GetTransaction(c.Th, zeroDef)
				var n int32
				var thrown any
				func() {
					defer func() {
						if r := recover(); r != nil {
							thrown = r
						}
					}()
					n = audit(c, "to-zero")
					c.TM.Commit(c.Th, st)
				}()
				if thrown != nil {
					if !st.IsCompleted() {
						c.TM.Rollback(c.Th, st)
					}
					panic(thrown)
				}
				return java.BoxInt(n)
			})
			c.Peer("peer-end", whats)
		},

		"tx/review-commit-exception": func(c *Ctx) {
			plainTm, err := jdbc.NewTransactionManager(c.DS, jdbctest.Env{
				"spring.dao.exceptiontranslation.enabled": "false",
			})
			if err != nil {
				panic(err)
			}
			plainTt := tx.NewTemplate(plainTm)
			c.Step("plain-tm-commit-fail", func() any {
				return plainTt.Execute(c.Th, func(th *java.Thread, st *tx.Status) any {
					return java.BoxInt(c.JDBC.UpdateArgs(th, "INSERT INTO deferred_ref (id, account_id) VALUES (?, ?)", []any{java.BoxInt(10), java.BoxInt(999)}))
				})
			})

			rbTm, err := jdbc.NewTransactionManager(c.DS, jdbctest.Env{
				"spring.transaction.rollback-on-commit-failure": "true",
			})
			if err != nil {
				panic(err)
			}
			rbTt := tx.NewTemplate(rbTm)
			var logTrue []any
			c.Step("rollback-on-commit-failure-true", func() any {
				return rbTt.Execute(c.Th, func(th *java.Thread, st *tx.Status) any {
					tx.RegisterSynchronization(th, &sync{log: &logTrue, name: "s", order: 0})
					return java.BoxInt(c.JDBC.UpdateArgs(th, "INSERT INTO deferred_ref (id, account_id) VALUES (?, ?)", []any{java.BoxInt(11), java.BoxInt(999)}))
				})
			})
			c.Note("log-true", logList(logTrue))

			plainRbTm, err := jdbc.NewTransactionManager(c.DS, jdbctest.Env{
				"spring.dao.exceptiontranslation.enabled":       "false",
				"spring.transaction.rollback-on-commit-failure": "true",
			})
			if err != nil {
				panic(err)
			}
			plainRbTt := tx.NewTemplate(plainRbTm)
			var logPlainRb []any
			c.Step("plain-tm-rollback-on-commit-failure-true", func() any {
				return plainRbTt.Execute(c.Th, func(th *java.Thread, st *tx.Status) any {
					tx.RegisterSynchronization(th, &sync{log: &logPlainRb, name: "p", order: 0})
					return java.BoxInt(c.JDBC.UpdateArgs(th, "INSERT INTO deferred_ref (id, account_id) VALUES (?, ?)", []any{java.BoxInt(12), java.BoxInt(999)}))
				})
			})
			c.Note("log-plain-rb", logList(logPlainRb))
		},

		"tx/review-savepoint-release-order": func(c *Ctx) {
			c.Step("three-nested-commit", func() any {
				return c.Tx(jdbctest.Required, func() any {
					audit(c, "l0")
					c.Tx(jdbctest.Nested, func() any {
						audit(c, "l1")
						c.Tx(jdbctest.Nested, func() any {
							audit(c, "l2")
							c.Tx(jdbctest.Nested, func() any { return auditAny(c, "l3") })
							return nil
						})
						return nil
					})
					return "ok"
				})
			})

			c.Step("middle-fails-sibling-commits", func() any {
				return c.Tx(jdbctest.Required, func() any {
					audit(c, "m0")
					c.Tx(jdbctest.Nested, func() any {
						audit(c, "m1")
						c.Step("m2-fails", func() any {
							return c.Tx(jdbctest.Nested, func() any {
								audit(c, "m2")
								boom("m2")
								return nil
							})
						})
						c.Tx(jdbctest.Nested, func() any { return auditAny(c, "m3") })
						return nil
					})
					return "ok"
				})
			})

			c.Step("manual-rollback-outer-sp", func() any {
				return c.Tx(jdbctest.Required, func() any {
					st := tx.CurrentTransactionStatus(c.Th)
					audit(c, "sp0")
					sp1 := st.CreateSavepoint(c.Th)
					audit(c, "sp1")
					sp2 := st.CreateSavepoint(c.Th)
					audit(c, "sp2")
					st.RollbackToSavepoint(c.Th, sp1)
					c.Run("release-sp2-after-sp1-rb", func() { st.ReleaseSavepoint(c.Th, sp2) })
					c.Run("release-sp1", func() { st.ReleaseSavepoint(c.Th, sp1) })
					audit(c, "sp3")
					return "done"
				})
			})

			c.Step("nested-when-rollback-only", func() any {
				return c.Tx(jdbctest.Required, func() any {
					audit(c, "rbo-0")
					tx.CurrentTransactionStatus(c.Th).SetRollbackOnly()
					c.Step("nested-call", func() any {
						return c.Tx(jdbctest.Nested, func() any { return auditAny(c, "rbo-1") })
					})
					return "done"
				})
			})
			c.Peer("peer-end", whats)
		},

		"tx/review-sync-ordering-and-edge": func(c *Ctx) {
			var log []any
			c.Step("dedup-and-unmodifiable", func() any {
				return c.Tx(jdbctest.Required, func() any {
					s1 := &sync{log: &log, name: "dup", order: 10}
					tx.RegisterSynchronization(c.Th, s1)
					tx.RegisterSynchronization(c.Th, s1)
					tx.RegisterSynchronization(c.Th, &sync{log: &log, name: "early", order: 1})
					list := tx.GetSynchronizations(c.Th)
					c.Note("sync-count", java.BoxInt(list.Size()))
					c.Run("mutate-syncs", func() { list.Clear() })
					tx.CurrentTransactionStatus(c.Th).Flush(c.Th)
					return "ok"
				})
			})
			c.Note("log-1", logList(log))
			log = nil

			c.Step("suspend-resume-order", func() any {
				return c.Tx(jdbctest.Required, func() any {
					tx.RegisterSynchronization(c.Th, &sync{log: &log, name: "b", order: 20})
					tx.RegisterSynchronization(c.Th, &sync{log: &log, name: "a", order: 5})
					c.Tx(jdbctest.NotSupported, func() any {
						log = append(log, "in-not-supported")
						return nil
					})
					return "ok"
				})
			})
			c.Note("log-2", logList(log))
		},

		"tx/review-default-timeout-manager": func(c *Ctx) {
			tm, err := jdbc.NewTransactionManager(c.DS, jdbctest.Env{
				"spring.transaction.default-timeout": "1",
			})
			if err != nil {
				panic(err)
			}
			ttDefault := tx.NewTemplate(tm)
			c.Step("default-timeout-expires", func() any {
				return ttDefault.Execute(c.Th, func(th *java.Thread, st *tx.Status) any {
					audit(c, "dt-1")
					time.Sleep(1250 * time.Millisecond)
					return c.JDBC.QueryForObjectType(th, count, integerClass)
				})
			})

			ttOverride := tx.NewTemplate(tm)
			ttOverride.SetTimeout(5)
			c.Step("explicit-timeout-overrides-default", func() any {
				return ttOverride.Execute(c.Th, func(th *java.Thread, st *tx.Status) any {
					audit(c, "dt-2")
					time.Sleep(1150 * time.Millisecond)
					return c.JDBC.QueryForObjectType(th, count, integerClass)
				})
			})
			c.Peer("peer-end", whats)
		},
	}
}

func TestReviewTxScenarios(t *testing.T) {
	suite := jdbctest.Start(t)
	scens := reviewTxScenarios(suite.Postgres())
	names := make([]string, 0, len(scens))
	for n := range scens {
		names = append(names, n)
	}
	sort.Strings(names)
	dumpDir := os.Getenv("JAGO_JDBC_DUMP")
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			want, err := jdbctest.ReadFixture(name, jdbctest.BootLine())
			if err != nil {
				t.Fatal(err)
			}
			got := suite.RunScenario(t, name, scens[name])
			if dumpDir != "" {
				data, _ := json.MarshalIndent(got, "", "  ")
				os.MkdirAll(filepath.Join(dumpDir, "tx"), 0o755)
				os.WriteFile(filepath.Join(dumpDir, name+".json"), data, 0o644)
			}
			diffs := jdbctest.Diff(want, got)
			for _, d := range diffs {
				t.Error(d)
			}
		})
	}
}
