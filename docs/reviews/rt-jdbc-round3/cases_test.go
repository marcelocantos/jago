//go:build jagoreview

package audit_test

import (
	"compress/gzip"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/jdbc"
	"github.com/marcelocantos/jago/rt/jdbc/jdbctest"
	"github.com/marcelocantos/jago/rt/jdbc/jdbctest/harness"
	"github.com/marcelocantos/jago/rt/tx"
)

func TestRoundThree(t *testing.T) {
	harness.ExtraLabels = []string{"jago-review-jdbc-r3"}
	ordinary := jdbctest.Start(t)
	jpa := jdbctest.StartJPA(t)
	run := func(s *jdbctest.Suite, name string, f jdbctest.Scenario) {
		t.Run(name, func(t *testing.T) {
			file, err := os.Open(filepath.Join("fixtures", jdbctest.BootLine(), name+".json.gz"))
			if err != nil {
				t.Fatal(err)
			}
			defer file.Close()
			gz, err := gzip.NewReader(file)
			if err != nil {
				t.Fatal(err)
			}
			defer gz.Close()
			var want harness.Fixture
			if err = json.NewDecoder(gz).Decode(&want); err != nil {
				t.Fatal(err)
			}
			got := s.RunScenario(t, name, f)
			for _, diff := range harness.Diff(&want, got) {
				t.Error(diff)
			}
		})
	}
	run(ordinary, "jdbc/audit-keepalive-broken", brokenIdle)
	run(jpa, "txjpa/audit-sync-checked-rule", orderedRollback)

	run(ordinary, "jdbc/audit-point-projection", func(c *jdbctest.Ctx) {
		con := c.DS.GetConnection(c.Th)
		defer con.CloseOn(c.Th)
		ps := con.PrepareStatement("SELECT 41, point(1,2), 43")
		defer ps.Close()
		rs := ps.ExecuteQuery()
		defer rs.Close()
		rs.Next()
		c.Step("first", func() any { return java.BoxInt(rs.GetInt(1)) })
		c.Step("point", func() any { return rs.GetString(2) })
		c.Step("last", func() any { return java.BoxInt(rs.GetInt(3)) })
	})

	run(ordinary, "jdbc/audit-key-reuse", func(c *jdbctest.Ctx) {
		con := c.DS.GetConnection(c.Th)
		defer con.CloseOn(c.Th)
		ps := con.PrepareStatementColumns("INSERT INTO audit (id, what) VALUES (?, 'review') ON CONFLICT (id) DO NOTHING", []string{"id"})
		defer ps.Close()
		for _, n := range []int{0, 1, 257, 0} {
			for i := 0; i < n; i++ {
				ps.SetInt(1, int32(i))
				ps.AddBatch()
			}
			c.Step("counts-"+strconv.Itoa(n), func() any {
				var counts []string
				for _, v := range ps.ExecuteBatch() {
					counts = append(counts, fmt.Sprint(v))
				}
				return "[" + strings.Join(counts, ", ") + "]"
			})
			c.Step("keys-"+strconv.Itoa(n), func() any {
				var keys []string
				rs := ps.GetGeneratedKeys()
				defer rs.Close()
				for rs.Next() {
					keys = append(keys, fmt.Sprint(rs.GetInt(1)))
				}
				return "[" + strings.Join(keys, ", ") + "]"
			})
		}
	})
	deadline := func(c *jdbctest.Ctx) {
		c.Step("in-flight", func() any {
			return c.Tx(jdbctest.TimeoutOneSecond, func() any {
				return c.JDBC.QueryForObjectType(c.Th, "SELECT 42 FROM pg_sleep(2)", java.JDKClass("java.lang.Integer"))
			})
		})
		c.Step("subsequent-query", func() any { return c.JDBC.QueryForObjectType(c.Th, "SELECT 43", java.JDKClass("java.lang.Integer")) })
	}
	run(ordinary, "tx/audit-deadline", deadline)
	run(jpa, "txjpa/audit-deadline", deadline)
	for _, mode := range []int32{tx.PropagationRequired, tx.PropagationRequiresNew, tx.PropagationNotSupported} {
		run(jpa, "txjpa/audit-mixed-"+fmt.Sprint(mode), func(c *jdbctest.Ctx) {
			state := func() any {
				return c.JDBC.QueryForObjectType(c.Th, "SELECT current_setting('transaction_read_only') || '/' || current_setting('transaction_isolation')", java.JDKClass("java.lang.String"))
			}
			outer := tx.NewTemplate(c.TM)
			outer.SetIsolationLevel(tx.IsolationSerializable)
			outer.SetReadOnly(true)
			manager, err := jdbc.NewTransactionManager(c.DS, jdbctest.Env{})
			if err != nil {
				t.Fatal(err)
			}
			inner := tx.NewTemplate(manager)
			inner.SetPropagationBehavior(mode)
			c.Step("outer", func() any {
				return outer.Execute(c.Th, func(*java.Thread, *tx.Status) any {
					c.Step("before", state)
					c.Step("inner", func() any { return inner.Execute(c.Th, func(*java.Thread, *tx.Status) any { return state() }) })
					return state()
				})
			})
			c.Step("after", state)
		})
	}
	run(jpa, "txjpa/audit-checked", func(c *jdbctest.Ctx) {
		c.Step("checked", func() any {
			return c.Tx(jdbctest.Required, func() any {
				c.JDBC.Update(c.Th, "INSERT INTO audit (what) VALUES ('checked')")
				jdbctest.Throw(jdbctest.New[jdbctest.CheckedProblem]("review"))
				return nil
			})
		})
		c.Peer("committed", "SELECT what FROM audit ORDER BY id")
	})
}

func brokenIdle(c *jdbctest.Ctx) {
	pg := c.Suite.Postgres()
	var pools []*jdbc.DataSource
	intervals := []string{"0", "30000"}
	for _, interval := range intervals {
		env := jdbctest.Env{
			"spring.datasource.url": pg.JDBCURL(), "spring.datasource.username": pg.User, "spring.datasource.password": pg.Password,
			"spring.datasource.hikari.pool-name": "audit-" + interval, "spring.datasource.hikari.maximum-pool-size": "1",
			"spring.datasource.hikari.minimum-idle": "0", "spring.datasource.hikari.connection-timeout": "500",
			"spring.datasource.hikari.keepalive-time": interval,
		}
		ds, err := jdbc.NewDataSource(env)
		if err != nil {
			panic(err)
		}
		defer ds.Close()
		pools = append(pools, ds)
		jt := jdbc.NewTemplate(ds)
		held := ds.GetConnection(c.Th)
		stmt := held.CreateStatement()
		rs := stmt.ExecuteQuery("SELECT pg_backend_pid()")
		rs.Next()
		pid := rs.GetInt(1)
		c.Step("contention-"+interval, func() any { return jt.QueryForObjectType(c.Th, "SELECT 41", java.JDKClass("java.lang.Integer")) })
		rs.Close()
		stmt.Close()
		held.CloseOn(c.Th)
		c.Step("invalidate-"+interval, func() any {
			return c.JDBC.QueryForObjectTypeArgs(c.Th, "SELECT pg_terminate_backend(?)", java.JDKClass("java.lang.Boolean"), []any{java.BoxInt(pid)})
		})
	}
	time.Sleep(34 * time.Second)
	for i, ds := range pools {
		c.Note("idle-audit-"+intervals[i], ds.GetHikariPoolMXBean().GetIdleConnections())
		c.Step("recovered-audit-"+intervals[i], func() any {
			return jdbc.NewTemplate(ds).QueryForObjectType(c.Th, "SELECT 42", java.JDKClass("java.lang.Integer"))
		})
	}
}

type orderedSync struct {
	label string
	order int32
	calls *[]string
}

func (s *orderedSync) GetOrder() int32               { return s.order }
func (s *orderedSync) BeforeCompletion(*java.Thread) { *s.calls = append(*s.calls, s.label+"/before") }
func (s *orderedSync) AfterCompletion(_ *java.Thread, status int32) {
	*s.calls = append(*s.calls, fmt.Sprint(s.label, "/", status))
}
func orderedRollback(c *jdbctest.Ctx) {
	var calls []string
	c.Step("checked", func() any {
		return c.Tx(jdbctest.RollbackForChecked, func() any {
			for _, label := range []string{"b", "a", "late"} {
				var order int32 = 1
				if label == "late" {
					order = 9
				}
				tx.RegisterSynchronization(c.Th, &orderedSync{label, order, &calls})
			}
			c.JDBC.Update(c.Th, "INSERT INTO audit (what) VALUES ('checked')")
			jdbctest.Throw(jdbctest.New[jdbctest.CheckedProblem]("review"))
			return nil
		})
	})
	c.Note("callbacks", strings.Join(calls, ","))
	c.Peer("committed", "SELECT what FROM audit ORDER BY id")
}
