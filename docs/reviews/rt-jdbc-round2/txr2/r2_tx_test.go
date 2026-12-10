//go:build jagoreview

package txr2_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"testing"
	"time"

	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/jdbc"
	"github.com/marcelocantos/jago/rt/jdbc/jdbctest"
	"github.com/marcelocantos/jago/rt/jdbc/jdbctest/harness"
	"github.com/marcelocantos/jago/rt/tx"
)

type SubSubCheckedProblem struct{ jdbctest.SubCheckedProblem }

var subSubCheckedProblemClass = java.NewClass("jago.recorder.R2TxService$SubSubCheckedProblem", "SubSubCheckedProblem", java.KindClass)

func (e *SubSubCheckedProblem) As_SubSubCheckedProblem() *SubSubCheckedProblem { return e }
func (e *SubSubCheckedProblem) Class_() *java.Class                            { return subSubCheckedProblemClass }

var (
	requiresNewTimeout3 = &tx.Attributes{
		Method:      "jago.recorder.R2TxService.requiresNewTimeout3",
		Propagation: tx.PropagationRequiresNew,
		Timeout:     3,
	}
	requiresNewRepeatableRead = &tx.Attributes{
		Method:      "jago.recorder.R2TxService.requiresNewRepeatableRead",
		Propagation: tx.PropagationRequiresNew,
		Isolation:   tx.IsolationRepeatableRead,
	}
	requiresNewReadUncommitted = &tx.Attributes{
		Method:      "jago.recorder.R2TxService.requiresNewReadUncommitted",
		Propagation: tx.PropagationRequiresNew,
		Isolation:   tx.IsolationReadUncommitted,
	}
	multiLevelCheckedRules = &tx.Attributes{
		Method:        "jago.recorder.R2TxService.multiLevelCheckedRules",
		RollbackFor:   []string{"jago.recorder.TxService$CheckedProblem", "jago.recorder.R2TxService$SubSubCheckedProblem"},
		NoRollbackFor: []string{"jago.recorder.TxService$SubCheckedProblem"},
	}
	noRollbackForError = &tx.Attributes{
		Method:        "jago.recorder.R2TxService.noRollbackForError",
		NoRollbackFor: []string{"java.lang.Error"},
	}
	rollbackForPackageSubstring = &tx.Attributes{
		Method:               "jago.recorder.R2TxService.rollbackForPackageSubstring",
		RollbackForClassName: []string{"jago.recorder.TxService$Checked"},
	}
)

type syncHooks struct {
	order            *int32
	suspend          func()
	resume           func()
	beforeCommit     func(ro bool)
	beforeCompletion func()
	afterCommit      func()
	afterCompletion  func(st int32)
}

func (s *syncHooks) GetOrder() int32 {
	if s.order != nil {
		return *s.order
	}
	return 2147483647
}
func (s *syncHooks) Suspend(*java.Thread) {
	if s.suspend != nil {
		s.suspend()
	}
}
func (s *syncHooks) Resume(*java.Thread) {
	if s.resume != nil {
		s.resume()
	}
}
func (s *syncHooks) BeforeCommit(_ *java.Thread, ro bool) {
	if s.beforeCommit != nil {
		s.beforeCommit(ro)
	}
}
func (s *syncHooks) BeforeCompletion(*java.Thread) {
	if s.beforeCompletion != nil {
		s.beforeCompletion()
	}
}
func (s *syncHooks) AfterCommit(*java.Thread) {
	if s.afterCommit != nil {
		s.afterCommit()
	}
}
func (s *syncHooks) AfterCompletion(_ *java.Thread, st int32) {
	if s.afterCompletion != nil {
		s.afterCompletion(st)
	}
}

func ord(n int32) *int32 { return &n }

func audit(c *jdbctest.Ctx, what string) string {
	c.JDBC.UpdateArgs(c.Th, "INSERT INTO audit (what) VALUES (?)", []any{what})
	return what
}

func catchAll(fn func()) any {
	var caught any
	func() {
		defer func() { caught = recover() }()
		fn()
	}()
	return caught
}

func r2TxScenarios() map[string]jdbctest.Scenario {
	stringClass := java.JDKClass("java.lang.String")
	intClass := java.JDKClass("java.lang.Integer")
	return map[string]jdbctest.Scenario{
		"tx/r2-propagation-matrix-edges": func(c *jdbctest.Ctx) {
			c.Step("rn-inside-rollback-only", func() any {
				return c.Tx(jdbctest.Required, func() any {
					audit(c, "outer-ro-1")
					tx.CurrentTransactionStatus(c.Th).SetRollbackOnly()
					c.Tx(jdbctest.RequiresNew, func() any { return audit(c, "rn-inside-ro-commits") })
					return "outer-done"
				})
			})
			c.Peer("peer-after-rn-ro", "SELECT what FROM audit ORDER BY id")

			c.Step("nested-inside-rollback-only", func() any {
				return c.Tx(jdbctest.Required, func() any {
					audit(c, "outer-ro-2")
					tx.CurrentTransactionStatus(c.Th).SetRollbackOnly()
					return c.Tx(jdbctest.Nested, func() any { return audit(c, "nested-should-not-run") })
				})
			})

			c.Step("nested-in-nested", func() any {
				return c.Tx(jdbctest.Required, func() any {
					audit(c, "n-outer")
					c.Tx(jdbctest.Nested, func() any {
						audit(c, "n-mid-1")
						c.Step("n-inner-fail", func() any {
							return c.Tx(jdbctest.Nested, func() any {
								audit(c, "n-inner-rollback")
								jdbctest.Throw(jdbctest.New[jdbctest.AppRuntimeProblem]("inner-nested"))
								return nil
							})
						})
						audit(c, "n-mid-2")
						return "mid-ok"
					})
					return "outer-ok"
				})
			})
			c.Peer("peer-after-nested-in-nested", "SELECT what FROM audit ORDER BY id")

			c.Step("nested-release-after-db-abort", func() any {
				return c.Tx(jdbctest.Required, func() any {
					audit(c, "na-outer")
					return c.Tx(jdbctest.Nested, func() any {
						catchAll(func() {
							c.JDBC.Update(c.Th, "INSERT INTO account (id, owner, balance) VALUES (1, 'dup', 1)")
						})
						return "returning-normally-to-release-savepoint"
					})
				})
			})

			syncLog := java.NewArrayList()
			c.Step("not-supported-with-sync", func() any {
				return c.Tx(jdbctest.Required, func() any {
					audit(c, "ns-outer-1")
					tx.RegisterSynchronization(c.Th, &syncHooks{
						suspend:         func() { syncLog.Add("suspend") },
						resume:          func() { syncLog.Add("resume") },
						beforeCommit:    func(ro bool) { syncLog.Add("beforeCommit:" + strconv.FormatBool(ro)) },
						afterCommit:     func() { syncLog.Add("afterCommit") },
						afterCompletion: func(st int32) { syncLog.Add("afterCompletion:" + java.IntToString(st)) },
					})
					c.Tx(jdbctest.NotSupported, func() any {
						syncLog.Add("in-ns:actual=" + strconv.FormatBool(tx.IsActualTransactionActive(c.Th)) +
							",sync=" + strconv.FormatBool(tx.IsSynchronizationActive(c.Th)))
						audit(c, "ns-inner-autocommit")
						c.Peer("peer-during-ns", "SELECT what FROM audit WHERE what LIKE 'ns-%' ORDER BY id")
						return nil
					})
					audit(c, "ns-outer-2")
					jdbctest.Throw(jdbctest.New[jdbctest.AppRuntimeProblem]("outer-rolls-back-after-ns"))
					return nil
				})
			})
			c.Note("ns-sync-log", syncLog)
			c.Peer("peer-after-ns", "SELECT what FROM audit WHERE what LIKE 'ns-%' ORDER BY id")

			c.Step("supports-no-outer", func() any {
				return c.Tx(jdbctest.Supports, func() any {
					actual := tx.IsActualTransactionActive(c.Th)
					sync := tx.IsSynchronizationActive(c.Th)
					audit(c, "sup-no-outer")
					return "actual=" + strconv.FormatBool(actual) + ",sync=" + strconv.FormatBool(sync)
				})
			})
			c.Step("supports-in-required-fails", func() any {
				return c.Tx(jdbctest.Required, func() any {
					audit(c, "sup-in-req-1")
					catchAll(func() {
						c.Tx(jdbctest.Supports, func() any {
							audit(c, "sup-in-req-2")
							jdbctest.Throw(jdbctest.New[jdbctest.AppRuntimeProblem]("sup-fail"))
							return nil
						})
					})
					return "outer-returns"
				})
			})

			c.Step("mandatory-no-outer", func() any { return c.Tx(jdbctest.Mandatory, func() any { return "nope" }) })
			c.Step("mandatory-inside-not-supported", func() any {
				return c.Tx(jdbctest.Required, func() any {
					return c.Tx(jdbctest.NotSupported, func() any {
						return c.Tx(jdbctest.Mandatory, func() any { return "nope" })
					})
				})
			})
			c.Step("never-inside-required", func() any {
				return c.Tx(jdbctest.Required, func() any {
					return c.Tx(jdbctest.Never, func() any { return "nope" })
				})
			})
			c.Step("never-inside-not-supported", func() any {
				return c.Tx(jdbctest.Required, func() any {
					return c.Tx(jdbctest.NotSupported, func() any {
						return c.Tx(jdbctest.Never, func() any { return "ok-in-ns" })
					})
				})
			})
			c.Step("never-inside-supports-no-outer", func() any {
				return c.Tx(jdbctest.Supports, func() any {
					return c.Tx(jdbctest.Never, func() any { return "ok-in-sup" })
				})
			})
		},

		"tx/r2-unexpected-rollback-and-rules": func(c *jdbctest.Ctx) {
			c.Step("inner-required-setRollbackOnly", func() any {
				return c.Tx(jdbctest.Required, func() any {
					audit(c, "ur-1")
					c.Tx(jdbctest.Required, func() any {
						tx.CurrentTransactionStatus(c.Th).SetRollbackOnly()
						return "inner-ok"
					})
					return "outer-ok"
				})
			})
			c.Step("inner-mandatory-setRollbackOnly", func() any {
				return c.Tx(jdbctest.Required, func() any {
					audit(c, "ur-2")
					c.Tx(jdbctest.Mandatory, func() any {
						tx.CurrentTransactionStatus(c.Th).SetRollbackOnly()
						return "inner-ok"
					})
					return "outer-ok"
				})
			})
			c.Step("outer-self-setRollbackOnly", func() any {
				return c.Tx(jdbctest.Required, func() any {
					audit(c, "ur-3")
					tx.CurrentTransactionStatus(c.Th).SetRollbackOnly()
					return "outer-silent"
				})
			})
			c.Step("rule-checked", func() any {
				return c.Tx(multiLevelCheckedRules, func() any {
					audit(c, "ml-checked")
					jdbctest.Throw(jdbctest.New[jdbctest.CheckedProblem]("c"))
					return nil
				})
			})
			c.Step("rule-subchecked", func() any {
				return c.Tx(multiLevelCheckedRules, func() any {
					audit(c, "ml-subchecked")
					jdbctest.Throw(jdbctest.New[jdbctest.SubCheckedProblem]("sc"))
					return nil
				})
			})
			c.Step("rule-subsubchecked", func() any {
				return c.Tx(multiLevelCheckedRules, func() any {
					audit(c, "ml-subsubchecked")
					jdbctest.Throw(jdbctest.New[SubSubCheckedProblem]("ssc"))
					return nil
				})
			})
			c.Step("rule-no-rollback-error", func() any {
				return c.Tx(noRollbackForError, func() any {
					audit(c, "nr-error")
					jdbctest.Throw(jdbctest.New[jdbctest.AppError]("e"))
					return nil
				})
			})
			c.Step("rule-package-substring", func() any {
				return c.Tx(rollbackForPackageSubstring, func() any {
					audit(c, "pkg-sub")
					jdbctest.Throw(jdbctest.New[jdbctest.SubCheckedProblem]("ps"))
					return nil
				})
			})
			c.Peer("peer-end", "SELECT what FROM audit ORDER BY id")
		},

		"tx/r2-timeout-readonly-isolation": func(c *jdbctest.Ctx) {
			c.Step("timeout-between-stmts", func() any {
				return c.Tx(jdbctest.TimeoutOneSecond, func() any {
					audit(c, "to-1")
					time.Sleep(1250 * time.Millisecond)
					return audit(c, "to-2-never-sent")
				})
			})
			c.Step("timeout-inherited-inner", func() any {
				return c.Tx(jdbctest.TimeoutOneSecond, func() any {
					audit(c, "to-in-1")
					return c.Tx(jdbctest.Required, func() any {
						time.Sleep(1250 * time.Millisecond)
						return audit(c, "to-in-2-never-sent")
					})
				})
			})
			c.Step("rn-own-timeout-then-outer-expires", func() any {
				return c.Tx(jdbctest.TimeoutOneSecond, func() any {
					audit(c, "to-rn-outer-1")
					inner := c.Tx(requiresNewTimeout3, func() any {
						time.Sleep(1250 * time.Millisecond)
						return audit(c, "to-rn-inner-ok")
					})
					c.Note("rn-inner-res", inner)
					return audit(c, "to-rn-outer-expired")
				})
			})
			c.Step("ro-insert", func() any {
				return c.Tx(jdbctest.ReadOnly, func() any {
					return java.BoxInt(c.JDBC.Update(c.Th, "INSERT INTO audit (what) VALUES ('ro')"))
				})
			})
			c.Step("ro-update", func() any {
				return c.Tx(jdbctest.ReadOnly, func() any {
					return java.BoxInt(c.JDBC.Update(c.Th, "UPDATE account SET note = 'ro' WHERE id = 1"))
				})
			})
			c.Step("ro-temp-table", func() any {
				return c.Tx(jdbctest.ReadOnly, func() any {
					c.JDBC.Execute(c.Th, "CREATE TEMP TABLE ro_t (x int)")
					return "ok"
				})
			})
			c.Step("ro-for-update", func() any {
				return c.Tx(jdbctest.ReadOnly, func() any {
					return c.JDBC.QueryForListType(c.Th, "SELECT id FROM account WHERE id = 1 FOR UPDATE", intClass)
				})
			})
			c.Step("isolation-nesting", func() any {
				levels := java.NewArrayList()
				c.Tx(jdbctest.Serializable, func() any {
					levels.Add("outer:" + c.JDBC.QueryForObjectType(c.Th, "SHOW transaction_isolation", stringClass).(string))
					c.Tx(requiresNewRepeatableRead, func() any {
						levels.Add("inner-rr:" + c.JDBC.QueryForObjectType(c.Th, "SHOW transaction_isolation", stringClass).(string))
						c.Tx(requiresNewReadUncommitted, func() any {
							levels.Add("inner-ru:" + c.JDBC.QueryForObjectType(c.Th, "SHOW transaction_isolation", stringClass).(string))
							return nil
						})
						return nil
					})
					levels.Add("outer-after:" + c.JDBC.QueryForObjectType(c.Th, "SHOW transaction_isolation", stringClass).(string))
					return nil
				})
				levels.Add("restored:" + c.JDBC.QueryForObjectType(c.Th, "SHOW transaction_isolation", stringClass).(string))
				return levels
			})
			c.Peer("peer-end", "SELECT what FROM audit ORDER BY id")
		},

		"tx/r2-sync-callback-exceptions-and-deferred-commit": func(c *jdbctest.Ctx) {
			log1 := java.NewArrayList()
			c.Step("sync-beforeCommit-throws", func() any {
				return c.Tx(jdbctest.Required, func() any {
					audit(c, "sc-bc-throw")
					tx.RegisterSynchronization(c.Th, &syncHooks{
						order:            ord(1),
						beforeCommit:     func(bool) { log1.Add("s1:bc"); jdbctest.Throw(java.NewIllegalStateException("bc-boom")) },
						beforeCompletion: func() { log1.Add("s1:bcomp") },
						afterCommit:      func() { log1.Add("s1:ac") },
						afterCompletion:  func(st int32) { log1.Add("s1:acomp:" + java.IntToString(st)) },
					})
					tx.RegisterSynchronization(c.Th, &syncHooks{
						order:            ord(2),
						beforeCommit:     func(bool) { log1.Add("s2:bc") },
						beforeCompletion: func() { log1.Add("s2:bcomp") },
						afterCommit:      func() { log1.Add("s2:ac") },
						afterCompletion:  func(st int32) { log1.Add("s2:acomp:" + java.IntToString(st)) },
					})
					return "ok"
				})
			})
			c.Note("log-beforeCommit", log1)

			log2 := java.NewArrayList()
			c.Step("sync-beforeCompletion-throws", func() any {
				return c.Tx(jdbctest.Required, func() any {
					audit(c, "sc-bcomp-throw")
					tx.RegisterSynchronization(c.Th, &syncHooks{
						order:            ord(1),
						beforeCompletion: func() { log2.Add("s1:bcomp"); jdbctest.Throw(java.New1((*java.RuntimeException).InitM, "bcomp-boom")) },
						afterCommit:      func() { log2.Add("s1:ac") },
						afterCompletion:  func(st int32) { log2.Add("s1:acomp:" + java.IntToString(st)) },
					})
					tx.RegisterSynchronization(c.Th, &syncHooks{
						order:            ord(2),
						beforeCompletion: func() { log2.Add("s2:bcomp") },
						afterCommit:      func() { log2.Add("s2:ac") },
						afterCompletion:  func(st int32) { log2.Add("s2:acomp:" + java.IntToString(st)) },
					})
					return "ok"
				})
			})
			c.Note("log-beforeCompletion", log2)

			log3 := java.NewArrayList()
			c.Step("sync-afterCommit-throws", func() any {
				return c.Tx(jdbctest.Required, func() any {
					audit(c, "sc-ac-throw")
					tx.RegisterSynchronization(c.Th, &syncHooks{
						order:           ord(1),
						afterCommit:     func() { log3.Add("s1:ac"); jdbctest.Throw(java.NewIllegalStateException("ac-boom")) },
						afterCompletion: func(st int32) { log3.Add("s1:acomp:" + java.IntToString(st)) },
					})
					tx.RegisterSynchronization(c.Th, &syncHooks{
						order:           ord(2),
						afterCommit:     func() { log3.Add("s2:ac") },
						afterCompletion: func(st int32) { log3.Add("s2:acomp:" + java.IntToString(st)) },
					})
					return "ok"
				})
			})
			c.Note("log-afterCommit", log3)

			log4 := java.NewArrayList()
			c.Step("sync-afterCompletion-throws", func() any {
				return c.Tx(jdbctest.Required, func() any {
					audit(c, "sc-acomp-throw")
					tx.RegisterSynchronization(c.Th, &syncHooks{
						order:           ord(1),
						afterCompletion: func(st int32) { log4.Add("s1:acomp:" + java.IntToString(st)); jdbctest.Throw(java.New1((*java.RuntimeException).InitM, "acomp-boom")) },
					})
					tx.RegisterSynchronization(c.Th, &syncHooks{
						order:           ord(2),
						afterCompletion: func(st int32) { log4.Add("s2:acomp:" + java.IntToString(st)) },
					})
					return "ok"
				})
			})
			c.Note("log-afterCompletion", log4)

			for _, plain := range []bool{false, true} {
				for _, rb := range []bool{false, true} {
					tm, err := jdbc.NewTransactionManagerArgs(&jdbc.TransactionManagerArgs{
						DataSource: c.DS,
						Plain:      plain,
					})
					if err != nil {
						panic(err)
					}
					tm.SetRollbackOnCommitFailure(rb)
					tt := tx.NewTemplate(tm)
					defLog := java.NewArrayList()
					label := "plain=" + strconv.FormatBool(plain) + "-rb=" + strconv.FormatBool(rb)
					c.Step("deferred-"+label, func() any {
						return tt.Execute(c.Th, func(th *java.Thread, st *tx.Status) any {
							tx.RegisterSynchronization(th, &syncHooks{
								afterCompletion: func(status int32) { defLog.Add("acomp:" + java.IntToString(status)) },
							})
							c.JDBC.Update(th, "INSERT INTO deferred_ref (id, account_id) VALUES (10, 9999)")
							return "inserted"
						})
					})
					c.Note("deferred-log-"+label, defLog)
				}
			}
			c.Peer("peer-end", "SELECT what FROM audit ORDER BY id")
		},

		"tx/r2-connection-dropped-mid-transaction": func(c *jdbctest.Ctx) {
			logA := java.NewArrayList()
			c.Step("drop-mid-tx-next-stmt", func() any {
				return c.Tx(jdbctest.Required, func() any {
					tx.RegisterSynchronization(c.Th, &syncHooks{
						afterCompletion: func(status int32) { logA.Add("acomp:" + java.IntToString(status)) },
					})
					audit(c, "drop-mid-1")
					pid := *c.JDBC.QueryForObjectType(c.Th, "SELECT pg_backend_pid()", intClass).(*int32)
					c.Peer("kill-mid", "SELECT pg_terminate_backend("+java.IntToString(pid)+")::text")
					time.Sleep(150 * time.Millisecond)
					return c.JDBC.QueryForObjectType(c.Th, "SELECT 1", intClass)
				})
			})
			c.Note("drop-mid-log", logA)
			c.Step("pool-recovered-after-mid", func() any {
				return c.Tx(jdbctest.Required, func() any { return audit(c, "recovered-after-mid") })
			})

			logB := java.NewArrayList()
			c.Step("drop-before-commit", func() any {
				return c.Tx(jdbctest.Required, func() any {
					tx.RegisterSynchronization(c.Th, &syncHooks{
						afterCompletion: func(status int32) { logB.Add("acomp:" + java.IntToString(status)) },
					})
					audit(c, "drop-commit-1")
					pid := *c.JDBC.QueryForObjectType(c.Th, "SELECT pg_backend_pid()", intClass).(*int32)
					c.Peer("kill-before-commit", "SELECT pg_terminate_backend("+java.IntToString(pid)+")::text")
					time.Sleep(150 * time.Millisecond)
					return "returning-for-commit"
				})
			})
			c.Note("drop-commit-log", logB)
			c.Step("pool-recovered-after-commit", func() any {
				return c.Tx(jdbctest.Required, func() any { return audit(c, "recovered-after-commit") })
			})
			c.Peer("peer-end", "SELECT what FROM audit ORDER BY id")
		},
	}
}

func TestR2TxScenarios(t *testing.T) {
	harness.ExtraLabels = []string{"jago-review"}
	suite := jdbctest.Start(t)
	scens := r2TxScenarios()
	names := make([]string, 0, len(scens))
	for n := range scens {
		names = append(names, n)
	}
	sort.Strings(names)
	bootLine := jdbctest.BootLine()
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join("..", "fixtures", "boot-"+bootLine, name+".json")
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			want := &harness.Fixture{}
			if err := json.Unmarshal(data, want); err != nil {
				t.Fatal(err)
			}
			got := suite.RunScenario(t, name, scens[name])
			diffs := harness.Diff(want, got)
			for i, d := range diffs {
				if i == 15 {
					t.Errorf("... +%d more diffs", len(diffs)-i)
					break
				}
				t.Error(d)
			}
		})
	}
}
