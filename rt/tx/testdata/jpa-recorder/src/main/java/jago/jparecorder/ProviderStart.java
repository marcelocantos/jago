// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jago.jparecorder;

import java.lang.reflect.Field;
import java.sql.Connection;
import java.util.ArrayList;
import java.util.Collections;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.TreeMap;

import javax.sql.DataSource;

import com.zaxxer.hikari.HikariDataSource;
import com.zaxxer.hikari.HikariPoolMXBean;

import org.postgresql.jdbc.PgConnection;
import org.springframework.context.ConfigurableApplicationContext;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.jdbc.core.simple.SimpleJdbcInsert;
import org.springframework.transaction.PlatformTransactionManager;
import org.springframework.transaction.support.TransactionTemplate;

import jago.probe.ProviderProbe;
import jago.recorder.RecorderApplication.Scenario;

/**
 * What a Boot application with spring-boot-starter-data-jpa sends between
 * startup and readiness, and what that leaves on each pooled connection.
 * Each scenario starts its own application (jago.probe.ProviderProbe), so
 * the statements fall inside the scenario's transcript. HikariCP's
 * housekeeper fills the pool to minimum-idle, which defaults to the pool
 * size, about 100ms after the pool starts; the scenario waits until that
 * fill has happened, because a count taken before it would depend on the
 * clock. The fill's session setup is driver housekeeping.
 */
final class ProviderStart {

    private ProviderStart() {
    }

    static void register(Map<String, Scenario> scenarios, String url, String user, String pass) {
        // HikariCP's own defaults: maximum-pool-size 10, minimum-idle equal
        // to it. No hikari property is set.
        scenarios.put("txjpa/jpa-provider-start", c -> {
            try (ConfigurableApplicationContext app = boot(url, user, pass, Map.of())) {
                HikariDataSource ds = app.getBean(HikariDataSource.class);
                awaitFull(ds);
                c.note("pool-max", ds.getMaximumPoolSize());
                c.note("minimum-idle", ds.getMinimumIdle());
                List<Connection> held = borrowAll(ds);
                try {
                    c.note("connection-state", states(held));
                } finally {
                    closeAll(held);
                }
            }
        });
        // A pool of two, so both connections can be held at once: the one
        // the provider borrowed during its start, and one it did not.
        scenarios.put("txjpa/jpa-provider-start-pool", c -> {
            Map<String, Object> extra = new LinkedHashMap<>();
            extra.put("spring.datasource.hikari.maximum-pool-size", "2");
            try (ConfigurableApplicationContext app = boot(url, user, pass, extra)) {
                HikariDataSource ds = app.getBean(HikariDataSource.class);
                PlatformTransactionManager tm = app.getBean(PlatformTransactionManager.class);
                awaitFull(ds);
                c.note("pool-max", ds.getMaximumPoolSize());
                c.note("minimum-idle", ds.getMinimumIdle());
                List<Connection> held = borrowAll(ds);
                Connection warm = null;
                Connection cold = null;
                try {
                    c.note("connection-state", states(held));
                    for (Connection con : held) {
                        if (catalog(con) != null) {
                            warm = con;
                        } else if (cold == null) {
                            cold = con;
                        }
                    }
                    if (warm == null || cold == null) {
                        throw new IllegalStateException("expected one warmed connection and one cold, states " + states(held));
                    }
                    // The provider's connection is the only one in the pool.
                    held.remove(warm);
                    warm.close();
                    warm = null;
                    operate(c, "warm", ds, tm, "6085551001", "warm");
                    // The other connection is the only one in the pool.
                    Connection hold = ds.getConnection();
                    held.remove(cold);
                    cold.close();
                    cold = null;
                    operate(c, "cold", ds, tm, "6085551002", "cold");
                    hold.close();
                    // A request thread, after both are back: which connection
                    // the pool hands it, seen in the transcript.
                    c.step("other-thread-insert", () -> {
                        Number[] key = new Number[1];
                        c.onNewThread(() -> key[0] = insert(ds, "6085551003"));
                        return key[0];
                    });
                } finally {
                    closeAll(held);
                    if (warm != null) {
                        warm.close();
                    }
                    if (cold != null) {
                        cold.close();
                    }
                }
            }
        });
    }

    private static ConfigurableApplicationContext boot(String url, String user, String pass, Map<String, Object> extra) {
        Map<String, Object> props = new LinkedHashMap<>();
        props.put("spring.datasource.url", url);
        props.put("spring.datasource.username", user);
        props.put("spring.datasource.password", pass);
        props.put("spring.jpa.hibernate.ddl-auto", "none");
        props.put("spring.jpa.open-in-view", "false");
        props.put("spring.main.web-application-type", "none");
        props.put("spring.main.banner-mode", "off");
        props.put("spring.main.log-startup-info", "false");
        props.put("logging.level.root", "ERROR");
        props.putAll(extra);
        return ProviderProbe.start(props);
    }

    /** Waits until the pool holds maximum-pool-size connections. */
    private static void awaitFull(HikariDataSource ds) throws InterruptedException {
        HikariPoolMXBean mx = ds.getHikariPoolMXBean();
        long deadline = System.nanoTime() + 30_000_000_000L;
        while (mx.getTotalConnections() < ds.getMaximumPoolSize()) {
            if (System.nanoTime() > deadline) {
                throw new IllegalStateException("pool " + ds.getPoolName() + " stopped at " + mx.getTotalConnections()
                        + " of " + ds.getMaximumPoolSize());
            }
            Thread.sleep(50);
        }
    }

    private static List<Connection> borrowAll(DataSource ds) throws Exception {
        HikariDataSource h = (HikariDataSource) ds;
        List<Connection> held = new ArrayList<>();
        for (int i = 0; i < h.getMaximumPoolSize(); i++) {
            held.add(ds.getConnection());
        }
        return held;
    }

    private static void closeAll(List<Connection> held) {
        for (Connection con : held) {
            try {
                con.close();
            } catch (Exception ignored) {
                // The scenario is already failing, or the context is closing.
            }
        }
        held.clear();
    }

    /** One line per connection, sorted so the hand-out order is not part of it. */
    private static List<String> states(List<Connection> held) throws Exception {
        List<String> lines = new ArrayList<>();
        String firstParameters = null;
        boolean parametersEqual = true;
        for (Connection con : held) {
            PgConnection pg = con.unwrap(PgConnection.class);
            Object executor = field(pg, "queryExecutor");
            String parameters = parameters(executor);
            if (firstParameters == null) {
                firstParameters = parameters;
            } else if (!firstParameters.equals(parameters)) {
                parametersEqual = false;
            }
            lines.add("catalog=" + text(catalog(con))
                    + " schema-cached=no"
                    + " types=" + typeLookups(pg)
                    + " field-metadata=" + cacheSize(field(pg, "fieldMetadataCache"))
                    + " statement-cache=" + statementCache(executor));
        }
        Collections.sort(lines);
        lines.add("parameter-statuses-equal=" + parametersEqual);
        if (firstParameters != null) {
            lines.add("parameter-statuses=" + firstParameters);
        }
        return lines;
    }

    private static String catalog(Connection con) throws Exception {
        return (String) field(con.unwrap(PgConnection.class), "catalog");
    }

    private static String text(String value) {
        return value == null ? "absent" : value;
    }

    /** pgjdbc prepares these on TypeInfoCache the first time it looks a type up. */
    private static String typeLookups(PgConnection pg) throws Exception {
        Object cache = field(pg, "typeCache");
        String[] names = {"getOidStatementSimple", "getOidStatementComplexNonArray", "getOidStatementComplexArray",
                "getNameStatement", "getArrayElementOidStatement", "getArrayDelimiterStatement", "getTypeInfoStatement",
                "getAllTypeInfoStatement"};
        List<String> prepared = new ArrayList<>();
        for (String name : names) {
            if (field(cache, name) != null) {
                prepared.add(name);
            }
        }
        return prepared.isEmpty() ? "none" : String.join(",", prepared);
    }

    private static int cacheSize(Object lru) throws Exception {
        Object map = field(lru, "cache");
        return ((Map<?, ?>) map).size();
    }

    /** The statement cache's keys and how many times each has executed, sorted. */
    private static String statementCache(Object executor) throws Exception {
        Object lru = field(executor, "statementCache");
        Map<?, ?> map = (Map<?, ?>) field(lru, "cache");
        List<String> lines = new ArrayList<>();
        for (Map.Entry<?, ?> e : map.entrySet()) {
            Object count = e.getValue().getClass().getMethod("getExecuteCount").invoke(e.getValue());
            lines.add(e.getKey() + "#" + count);
        }
        Collections.sort(lines);
        return lines.isEmpty() ? "none" : String.join(" || ", lines);
    }

    /** Server parameters pgjdbc stored at connect, key=value, sorted by key. */
    private static String parameters(Object executor) throws Exception {
        @SuppressWarnings("unchecked")
        Map<String, String> statuses = (Map<String, String>) field(executor, "parameterStatuses");
        StringBuilder b = new StringBuilder();
        for (Map.Entry<String, String> e : new TreeMap<>(statuses).entrySet()) {
            if (b.length() > 0) {
                b.append(" || ");
            }
            b.append(e.getKey()).append('=').append(e.getValue());
        }
        return b.toString();
    }

    private static Object field(Object target, String name) throws Exception {
        Class<?> type = target.getClass();
        while (type != null) {
            try {
                Field f = type.getDeclaredField(name);
                f.setAccessible(true);
                return f.get(target);
            } catch (NoSuchFieldException e) {
                type = type.getSuperclass();
            }
        }
        throw new NoSuchFieldException(target.getClass().getName() + "." + name);
    }

    /**
     * The first insert, query and transaction on whichever connection the
     * pool hands out. One other connection of the pool of two is held by
     * the caller, so that connection is this one.
     */
    private static void operate(jago.recorder.Ctx c, String which, DataSource ds, PlatformTransactionManager tm,
            String telephone, String audit) {
        c.step(which + "-insert", () -> insert(ds, telephone));
        c.step(which + "-query", () -> new JdbcTemplate(ds).queryForObject("SELECT count(*) FROM owners", Integer.class));
        c.run(which + "-tx", () -> new TransactionTemplate(tm).executeWithoutResult(status ->
                new JdbcTemplate(ds).update("INSERT INTO audit (what) VALUES (?)", audit)));
    }

    private static Number insert(DataSource ds, String telephone) {
        SimpleJdbcInsert ins = new SimpleJdbcInsert(ds).withTableName("owners").usingGeneratedKeyColumns("id");
        Map<String, Object> row = new LinkedHashMap<>();
        row.put("first_name", "Sam");
        row.put("last_name", "Weiss");
        row.put("address", "1 Main");
        row.put("city", "Madison");
        row.put("telephone", telephone);
        return ins.executeAndReturnKey(row);
    }
}
