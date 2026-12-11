// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package tx_test

import (
	"strings"
	"testing"

	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/jdbc"
	"github.com/marcelocantos/jago/rt/jdbc/jdbctest"
	"github.com/marcelocantos/jago/rt/tx"
)

// The transaction scenarios again, with JpaTransactionManager: the JPA
// recorder (rt/tx/testdata/jpa-recorder) runs every tx/NAME scenario as
// txjpa/NAME with Hibernate on its class path and Spring Boot's
// HibernateJpaConfiguration transaction manager; the same Go twins run
// here through jdbc.NewJpaTransactionManager. Fixtures:
// testdata/fixtures-jpa/boot-<line>/.

// jpaSync records callbacks with the query its callbacks run.
type jpaSync struct {
	c     *jdbctest.Ctx
	order *[]any
}

func (s *jpaSync) count() string {
	return java.ToString(s.c.JDBC.QueryForObjectType(s.c.Th, "SELECT count(*) FROM audit", java.JDKClass("java.lang.Long")))
}
func (s *jpaSync) BeforeCommit(_ *java.Thread, readOnly bool) {
	*s.order = append(*s.order, "beforeCommit:"+s.count())
}
func (s *jpaSync) BeforeCompletion(*java.Thread) { *s.order = append(*s.order, "beforeCompletion") }
func (s *jpaSync) AfterCommit(*java.Thread)      { *s.order = append(*s.order, "afterCommit:"+s.count()) }
func (s *jpaSync) AfterCompletion(_ *java.Thread, status int32) {
	*s.order = append(*s.order, "afterCompletion:"+java.IntToString(status))
	s.c.Note("order", logList(*s.order))
}

var jpaScenarios = map[string]jdbctest.Scenario{
	"txjpa/jpa-wiring": func(c *jdbctest.Ctx) {
		facts := jdbc.JpaTransactionManagerFacts(c.TM)
		for _, f := range facts {
			c.Note(f.Name, f.Value)
		}
	},
	"txjpa/jpa-provider-start":      providerStart,
	"txjpa/jpa-provider-start-pool": providerStartPool,
	"txjpa/jpa-synchronizations": func(c *jdbctest.Ctx) {
		c.Step("inside", func() any {
			return c.Tx(jdbctest.Required, func() any {
				out := java.NewArrayList()
				out.Add(java.BoxBool(tx.IsSynchronizationActive(c.Th)))
				out.Add(java.BoxBool(tx.IsActualTransactionActive(c.Th)))
				out.Add(java.BoxBool(tx.HasResource(c.Th, c.DS)))
				out.Add(java.BoxInt(int32(tx.GetSynchronizations(c.Th).Size())))
				c.JDBC.Update(c.Th, "INSERT INTO audit (what) VALUES ('sync')")
				out.Add(java.BoxInt(int32(tx.GetSynchronizations(c.Th).Size())))
				var order []any
				tx.RegisterSynchronization(c.Th, &jpaSync{c: c, order: &order})
				return out
			})
		})
		c.Step("outside", func() any {
			return java.ListOf([]any{java.BoxBool(tx.IsSynchronizationActive(c.Th)), java.BoxBool(tx.HasResource(c.Th, c.DS))})
		})
	},
}

func TestJPAFixtures(t *testing.T) {
	suite := jdbctest.StartJPA(t)
	suite.RunLast("txjpa/review-sync-writes-after-commit-and-completion")
	all := map[string]jdbctest.Scenario{}
	sets := []map[string]jdbctest.Scenario{scenarios, moreScenarios, reviewTxScenarios(suite.Postgres()), siblingScenarios, r2TxScenarios()}
	for _, set := range sets {
		for name, s := range set {
			if rest, ok := strings.CutPrefix(name, "tx/"); ok {
				all["txjpa/"+rest] = s
			}
		}
	}
	for name, s := range jpaScenarios {
		all[name] = s
	}
	suite.Replay(t, "txjpa", all)
}
