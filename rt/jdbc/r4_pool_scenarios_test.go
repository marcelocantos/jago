// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jdbc_test

import (
	"strings"
	"time"

	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/jdbc"
	"github.com/marcelocantos/jago/rt/jdbc/jdbctest"
)

// Twin of jdbc/r4-pool-lifetimes (R4PoolScenarios.java): pools built
// from spring.datasource.* through the pack's own configuration, as a
// generated service builds its data source.

var r4PoolScenarios = map[string]jdbctest.Scenario{
	"jdbc/r4-pool-lifetimes": func(c *Ctx) {
		pg := c.Suite.Postgres()
		var pools []*jdbc.DataSource
		defer func() {
			for _, ds := range pools {
				ds.Close()
			}
		}()
		pool := func(label string, extra ...string) *jdbc.DataSource {
			url := pg.JDBCURL()
			if strings.Contains(url, "?") {
				url += "&"
			} else {
				url += "?"
			}
			env := jdbctest.Env{
				"spring.datasource.url":      url + "ApplicationName=r4-" + label,
				"spring.datasource.username": pg.User,
				"spring.datasource.password": pg.Password,
			}
			for i := 0; i < len(extra); i += 2 {
				env[extra[i]] = extra[i+1]
			}
			zone, _ := time.LoadLocation(jdbctest.Zone)
			ds, err := jdbc.NewDataSourceArgs(&jdbc.DataSourceArgs{Env: env.Load(), Zone: zone})
			if err != nil {
				panic(err)
			}
			pools = append(pools, ds)
			return ds
		}
		const count = "SELECT count(*)::text FROM pg_stat_activity WHERE application_name = current_setting('application_name')"
		const token = "SELECT coalesce(current_setting('review.token', true), 'new')"
		stringClass := java.JDKClass("java.lang.String")

		counted := [][]string{
			{"min-idle-2", "spring.datasource.hikari.minimum-idle", "2"},
			{"min-idle-default"},
			{"min-idle-0", "spring.datasource.hikari.minimum-idle", "0"},
		}
		var counting []*jdbc.Template
		for _, p := range counted {
			ds := pool(p[0], append([]string{"spring.datasource.hikari.maximum-pool-size", "3"}, p[1:]...)...)
			jt := jdbc.NewTemplate(ds)
			jt.Execute(c.Th, "SET review.token = 'old'")
			counting = append(counting, jt)
		}
		timed := [][]string{
			{"idle-timeout", "spring.datasource.hikari.minimum-idle", "0", "spring.datasource.hikari.idle-timeout", "10000"},
			{"idle-control", "spring.datasource.hikari.minimum-idle", "0"},
			{"max-lifetime", "spring.datasource.hikari.max-lifetime", "30000"},
			{"lifetime-control"},
		}
		var tokens []*jdbc.Template
		for _, p := range timed {
			ds := pool(p[0], append([]string{"spring.datasource.hikari.maximum-pool-size", "1"}, p[1:]...)...)
			jt := jdbc.NewTemplate(ds)
			jt.Execute(c.Th, "SET review.token = 'old'")
			tokens = append(tokens, jt)
		}
		intervals := []string{"0", "30000"}
		var kept []*jdbc.DataSource
		for _, interval := range intervals {
			ds := pool("keepalive-"+interval, "spring.datasource.hikari.maximum-pool-size", "1",
				"spring.datasource.hikari.minimum-idle", "0", "spring.datasource.hikari.keepalive-time", interval)
			kept = append(kept, ds)
			con := ds.GetConnection(c.Th)
			st := con.CreateStatement()
			rs := st.ExecuteQuery("SELECT pg_backend_pid()")
			rs.Next()
			pid := rs.GetInt(1)
			rs.Close()
			st.Close()
			con.CloseOn(c.Th)
			c.Step("terminate-"+interval, func() any {
				return c.JDBC.QueryForObjectTypeArgs(c.Th, "SELECT pg_terminate_backend(?)", java.JDKClass("java.lang.Boolean"), args(I(pid)))
			})
		}
		named := [][]string{
			{"name", "spring.datasource.name", "daily"},
			{"name-and-pool-name", "spring.datasource.name", "daily", "spring.datasource.hikari.pool-name", "explicit"},
		}
		for _, p := range named {
			ds := pool(p[0], append([]string{"spring.datasource.hikari.maximum-pool-size", "1",
				"spring.datasource.hikari.connection-timeout", "350"}, p[1:]...)...)
			c.Step("exhausted-"+p[0], func() any {
				held := ds.GetConnection(c.Th)
				defer held.CloseOn(c.Th)
				return jdbc.NewTemplate(ds).QueryForObjectType(c.Th, "SELECT 41", java.JDKClass("java.lang.Integer"))
			})
		}

		time.Sleep(5 * time.Second)
		for i, p := range counted {
			c.Step("sessions-"+p[0], func() any { return counting[i].QueryForObjectType(c.Th, count, stringClass) })
		}
		time.Sleep(40 * time.Second)
		for i, p := range timed {
			c.Step("token-"+p[0], func() any { return tokens[i].QueryForObjectType(c.Th, token, stringClass) })
		}
		for i, interval := range intervals {
			ds := kept[i]
			c.Step("idle-keepalive-"+interval, func() any { return java.BoxInt(ds.GetHikariPoolMXBean().GetIdleConnections()) })
			c.Step("recovered-keepalive-"+interval, func() any {
				return jdbc.NewTemplate(ds).QueryForObjectType(c.Th, "SELECT 42", java.JDKClass("java.lang.Integer"))
			})
		}
	},
}
