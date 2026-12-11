// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package tx_test

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/jdbc"
	"github.com/marcelocantos/jago/rt/jdbc/jdbctest"
	"github.com/marcelocantos/jago/rt/tx"
)

// Twins of txjpa/jpa-provider-start and txjpa/jpa-provider-start-pool.
// Each builds its own pool and transaction manager, so the provider's
// startup statements fall inside the scenario. The suite's pool was
// already started, and its statements are outside this window.

func bootProvider(c *jdbctest.Ctx, extra map[string]string) (*jdbc.DataSource, *tx.Manager) {
	pg := c.Suite.Postgres()
	env := jdbctest.Env{
		"spring.datasource.url":         pg.JDBCURL(),
		"spring.datasource.username":    pg.User,
		"spring.datasource.password":    pg.Password,
		"spring.jpa.hibernate.ddl-auto": "none",
		"spring.jpa.open-in-view":       "false",
	}
	for k, v := range extra {
		env[k] = v
	}
	zone, err := time.LoadLocation(jdbctest.Zone)
	if err != nil {
		panic(err)
	}
	ds, err := jdbc.NewDataSourceArgs(&jdbc.DataSourceArgs{Env: env, Zone: zone})
	if err != nil {
		panic(err)
	}
	tm, err := jdbc.NewJpaTransactionManager(ds, env)
	if err != nil {
		ds.Close()
		panic(err)
	}
	return ds, tm
}

// awaitProviderPool waits until the housekeeper has filled the pool.
// A count taken before that depends on the clock.
func awaitProviderPool(ds *jdbc.DataSource) {
	deadline := time.Now().Add(30 * time.Second)
	mx := ds.GetHikariPoolMXBean()
	for mx.GetTotalConnections() < ds.GetMaximumPoolSize() {
		if time.Now().After(deadline) {
			panic(fmt.Sprintf("pool stopped at %d of %d", mx.GetTotalConnections(), ds.GetMaximumPoolSize()))
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func borrowAll(ds *jdbc.DataSource, th *java.Thread) []*jdbc.Connection {
	held := make([]*jdbc.Connection, 0, ds.GetMaximumPoolSize())
	for i := int32(0); i < ds.GetMaximumPoolSize(); i++ {
		held = append(held, ds.GetConnection(th))
	}
	return held
}

func closeConns(held []*jdbc.Connection, th *java.Thread) {
	for _, con := range held {
		if con != nil {
			con.CloseOn(th)
		}
	}
}

func noteProviderPool(c *jdbctest.Ctx, ds *jdbc.DataSource) []*jdbc.Connection {
	awaitProviderPool(ds)
	c.Note("pool-max", java.BoxInt(ds.GetMaximumPoolSize()))
	c.Note("minimum-idle", java.BoxInt(ds.GetMinimumIdle()))
	held := borrowAll(ds, c.Th)
	c.Note("connection-state", connectionStates(held))
	return held
}

// connectionStates is the recorder's states: one line per connection,
// sorted so the hand-out order is not part of the note, then whether
// the connections stored the same server parameters and that text.
// schema, type lookups and field metadata are reported as the driver
// has them: no schema cache, no TypeInfoCache statements, no
// field-metadata cache. The catalog and the statement cache are read.
func connectionStates(held []*jdbc.Connection) java.List {
	lines := make([]string, 0, len(held))
	var first string
	equal := true
	seen := false
	for _, con := range held {
		params := formatStatuses(con.ParameterStatuses())
		if !seen {
			first = params
			seen = true
		} else if params != first {
			equal = false
		}
		catalog := "absent"
		if name, ok := con.CachedCatalog(); ok {
			catalog = name
		}
		lines = append(lines, "catalog="+catalog+" schema-cached=no types=none field-metadata=0 statement-cache="+con.StatementCacheSummary())
	}
	sort.Strings(lines)
	out := java.NewArrayList()
	for _, line := range lines {
		out.Add(line)
	}
	out.Add("parameter-statuses-equal=" + strconv.FormatBool(equal))
	if seen {
		out.Add("parameter-statuses=" + first)
	}
	return out
}

func formatStatuses(m map[string]string) string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = k + "=" + m[k]
	}
	return strings.Join(parts, " || ")
}

func providerStart(c *jdbctest.Ctx) {
	ds, _ := bootProvider(c, nil)
	defer ds.Close()
	closeConns(noteProviderPool(c, ds), c.Th)
}

func providerStartPool(c *jdbctest.Ctx) {
	ds, tm := bootProvider(c, map[string]string{
		"spring.datasource.hikari.maximum-pool-size": "2",
	})
	defer ds.Close()
	held := noteProviderPool(c, ds)
	var warm, cold *jdbc.Connection
	defer func() {
		closeConns(held, c.Th)
		if warm != nil {
			warm.CloseOn(c.Th)
		}
		if cold != nil {
			cold.CloseOn(c.Th)
		}
	}()
	warm, cold, held = takeWarmCold(held)
	if warm == nil || cold == nil {
		panic(fmt.Sprintf("expected one warmed connection and one cold, held %d", len(held)))
	}
	// The provider's connection is the only one in the pool.
	w := warm
	warm = nil
	w.CloseOn(c.Th)
	operate(c, "warm", ds, tm, "6085551001", "warm")
	// The other connection is the only one in the pool.
	hold := ds.GetConnection(c.Th)
	coldConn := cold
	cold = nil
	coldConn.CloseOn(c.Th)
	operate(c, "cold", ds, tm, "6085551002", "cold")
	hold.CloseOn(c.Th)
	// A request thread, after both are back.
	c.Step("other-thread-insert", func() any {
		var key any
		c.OnNewThread(func(th *java.Thread) {
			key = insertOwner(th, ds, "6085551003")
		})
		return key
	})
}

func takeWarmCold(held []*jdbc.Connection) (warm, cold *jdbc.Connection, rest []*jdbc.Connection) {
	for _, con := range held {
		if _, ok := con.CachedCatalog(); ok && warm == nil {
			warm = con
			continue
		}
		if _, ok := con.CachedCatalog(); !ok && cold == nil {
			cold = con
			continue
		}
		rest = append(rest, con)
	}
	return warm, cold, rest
}

func operate(c *jdbctest.Ctx, which string, ds *jdbc.DataSource, tm *tx.Manager, telephone, audit string) {
	c.Step(which+"-insert", func() any { return insertOwner(c.Th, ds, telephone) })
	c.Step(which+"-query", func() any {
		return jdbc.NewTemplate(ds).QueryForObjectType(c.Th, "SELECT count(*) FROM owners", java.JDKClass("java.lang.Integer"))
	})
	c.Run(which+"-tx", func() {
		tx.NewTemplate(tm).ExecuteWithoutResult(c.Th, func(th *java.Thread, _ *tx.Status) {
			jdbc.NewTemplate(ds).UpdateArgs(th, "INSERT INTO audit (what) VALUES (?)", []any{audit})
		})
	})
}

func insertOwner(th *java.Thread, ds *jdbc.DataSource, telephone string) any {
	row := java.NewLinkedHashMap()
	row.Put("first_name", "Sam")
	row.Put("last_name", "Weiss")
	row.Put("address", "1 Main")
	row.Put("city", "Madison")
	row.Put("telephone", telephone)
	return jdbc.NewSimpleJdbcInsert(ds).WithTableName("owners").UsingGeneratedKeyColumns([]string{"id"}).ExecuteAndReturnKey(th, row)
}
