// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jago.recorder;

import java.lang.reflect.Constructor;
import java.lang.reflect.Method;
import java.sql.Connection;
import java.sql.ResultSet;
import java.sql.Statement;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;

import com.zaxxer.hikari.HikariDataSource;

import org.springframework.boot.context.properties.bind.Bindable;
import org.springframework.boot.context.properties.bind.Binder;
import org.springframework.boot.context.properties.source.MapConfigurationPropertySource;
import org.springframework.core.env.StandardEnvironment;
import org.springframework.jdbc.core.JdbcTemplate;

import jago.recorder.RecorderApplication.Scenario;

/**
 * The life of a pool's connections (HikariCP's housekeeper, idle fill,
 * idleTimeout, maxLifetime, keepaliveTime) and the pool's name from
 * spring.datasource.name. Each pool is built the way Spring Boot builds
 * its HikariDataSource bean: DataSourceProperties bound from the
 * properties, DataSourceConfiguration.Hikari.dataSource (which names the
 * pool after spring.datasource.name), then spring.datasource.hikari.*
 * bound onto it. The classes moved between Boot 3 and 4 and are package
 * private, so they are found by name. Every pool marks its sessions with
 * its own application_name, so a count of sessions sees only its own.
 */
final class R4PoolScenarios {

    private R4PoolScenarios() {
    }

    static HikariDataSource bootPool(String url, String user, String pass, String label, Map<String, Object> extra)
            throws Exception {
        Map<String, Object> props = new LinkedHashMap<>();
        props.put("spring.datasource.url", url + (url.contains("?") ? "&" : "?") + "ApplicationName=r4-" + label);
        props.put("spring.datasource.username", user);
        props.put("spring.datasource.password", pass);
        props.putAll(extra);
        Binder binder = new Binder(new MapConfigurationPropertySource(props));
        Class<?> propsClass = R3ConfigScenarios.firstClass("org.springframework.boot.autoconfigure.jdbc.DataSourceProperties",
                "org.springframework.boot.jdbc.autoconfigure.DataSourceProperties");
        Object dsp = binder.bind("spring.datasource", Bindable.of(propsClass)).get();
        propsClass.getMethod("setBeanClassLoader", ClassLoader.class).invoke(dsp, R4PoolScenarios.class.getClassLoader());
        propsClass.getMethod("afterPropertiesSet").invoke(dsp);
        String pkg = propsClass.getPackageName();
        Class<?> detailsClass = Class.forName(pkg + ".PropertiesJdbcConnectionDetails");
        Constructor<?> detailsCtor = detailsClass.getDeclaredConstructor(propsClass);
        detailsCtor.setAccessible(true);
        Object details = detailsCtor.newInstance(dsp);
        Class<?> hikari = Class.forName(pkg + ".DataSourceConfiguration$Hikari");
        Constructor<?> hikariCtor = hikari.getDeclaredConstructor();
        hikariCtor.setAccessible(true);
        Method make = hikari.getDeclaredMethod("dataSource", propsClass, Class.forName(pkg + ".JdbcConnectionDetails"),
                org.springframework.core.env.Environment.class);
        make.setAccessible(true);
        HikariDataSource ds = (HikariDataSource) make.invoke(hikariCtor.newInstance(), dsp, details, new StandardEnvironment());
        binder.bind("spring.datasource.hikari", Bindable.ofInstance(ds));
        return ds;
    }

    static Map<String, Object> props(String... kv) {
        Map<String, Object> m = new LinkedHashMap<>();
        for (int i = 0; i < kv.length; i += 2) {
            m.put(kv[i], kv[i + 1]);
        }
        return m;
    }

    static final String COUNT = "SELECT count(*)::text FROM pg_stat_activity WHERE application_name = current_setting('application_name')";
    static final String TOKEN = "SELECT coalesce(current_setting('review.token', true), 'new')";

    static void register(Map<String, Scenario> s, String url, String user, String pass) {
        s.put("jdbc/r4-pool-lifetimes", c -> {
            List<HikariDataSource> pools = new ArrayList<>();
            try {
                // Session counts: the housekeeper fills to minimumIdle,
                // which defaults to maximumPoolSize.
                String[][] counted = {
                        {"min-idle-2", "spring.datasource.hikari.minimum-idle", "2"},
                        {"min-idle-default", null, null},
                        {"min-idle-0", "spring.datasource.hikari.minimum-idle", "0"},
                };
                List<JdbcTemplate> counting = new ArrayList<>();
                for (String[] p : counted) {
                    Map<String, Object> extra = props("spring.datasource.hikari.maximum-pool-size", "3");
                    if (p[1] != null) {
                        extra.put(p[1], p[2]);
                    }
                    HikariDataSource ds = bootPool(url, user, pass, p[0], extra);
                    pools.add(ds);
                    JdbcTemplate jt = new JdbcTemplate(ds);
                    jt.execute("SET review.token = 'old'");
                    counting.add(jt);
                }
                // Session state across idleTimeout and maxLifetime.
                String[][] timed = {
                        {"idle-timeout", "spring.datasource.hikari.minimum-idle", "0", "spring.datasource.hikari.idle-timeout", "10000"},
                        {"idle-control", "spring.datasource.hikari.minimum-idle", "0", null, null},
                        {"max-lifetime", "spring.datasource.hikari.max-lifetime", "30000", null, null},
                        {"lifetime-control", null, null, null, null},
                };
                List<JdbcTemplate> tokens = new ArrayList<>();
                for (String[] p : timed) {
                    Map<String, Object> extra = props("spring.datasource.hikari.maximum-pool-size", "1");
                    if (p[1] != null) {
                        extra.put(p[1], p[2]);
                    }
                    if (p[3] != null) {
                        extra.put(p[3], p[4]);
                    }
                    HikariDataSource ds = bootPool(url, user, pass, p[0], extra);
                    pools.add(ds);
                    JdbcTemplate jt = new JdbcTemplate(ds);
                    jt.execute("SET review.token = 'old'");
                    tokens.add(jt);
                }
                // A dead idle connection, with and without keepalive.
                String[] intervals = {"0", "30000"};
                List<HikariDataSource> kept = new ArrayList<>();
                for (String interval : intervals) {
                    HikariDataSource ds = bootPool(url, user, pass, "keepalive-" + interval, props(
                            "spring.datasource.hikari.maximum-pool-size", "1",
                            "spring.datasource.hikari.minimum-idle", "0",
                            "spring.datasource.hikari.keepalive-time", interval));
                    pools.add(ds);
                    kept.add(ds);
                    int pid;
                    try (Connection con = ds.getConnection(); Statement st = con.createStatement();
                            ResultSet rs = st.executeQuery("SELECT pg_backend_pid()")) {
                        rs.next();
                        pid = rs.getInt(1);
                    }
                    c.step("terminate-" + interval, () -> c.jdbc.queryForObject("SELECT pg_terminate_backend(?)", Boolean.class, pid));
                }
                // The pool's name in an exhausted pool's exception.
                String[][] named = {
                        {"name", "spring.datasource.name", "daily", null, null},
                        {"name-and-pool-name", "spring.datasource.name", "daily", "spring.datasource.hikari.pool-name", "explicit"},
                };
                for (String[] p : named) {
                    Map<String, Object> extra = props("spring.datasource.hikari.maximum-pool-size", "1",
                            "spring.datasource.hikari.connection-timeout", "350", p[1], p[2]);
                    if (p[3] != null) {
                        extra.put(p[3], p[4]);
                    }
                    HikariDataSource ds = bootPool(url, user, pass, p[0], extra);
                    pools.add(ds);
                    c.step("exhausted-" + p[0], () -> {
                        try (Connection held = ds.getConnection()) {
                            return new JdbcTemplate(ds).queryForObject("SELECT 41", Integer.class);
                        }
                    });
                }

                Thread.sleep(5000);
                for (int i = 0; i < counted.length; i++) {
                    JdbcTemplate jt = counting.get(i);
                    c.step("sessions-" + counted[i][0], () -> jt.queryForObject(COUNT, String.class));
                }
                Thread.sleep(40000);
                for (int i = 0; i < timed.length; i++) {
                    JdbcTemplate jt = tokens.get(i);
                    c.step("token-" + timed[i][0], () -> jt.queryForObject(TOKEN, String.class));
                }
                for (int i = 0; i < intervals.length; i++) {
                    HikariDataSource ds = kept.get(i);
                    c.step("idle-keepalive-" + intervals[i], () -> ds.getHikariPoolMXBean().getIdleConnections());
                    c.step("recovered-keepalive-" + intervals[i], () -> new JdbcTemplate(ds).queryForObject("SELECT 42", Integer.class));
                }
            } finally {
                for (HikariDataSource ds : pools) {
                    ds.close();
                }
            }
        });
    }
}
