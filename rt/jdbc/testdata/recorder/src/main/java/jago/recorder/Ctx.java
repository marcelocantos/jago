// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jago.recorder;

import java.sql.Connection;
import java.sql.ResultSet;
import java.sql.Statement;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.concurrent.Callable;

import javax.sql.DataSource;

import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.jdbc.core.namedparam.NamedParameterJdbcTemplate;
import org.springframework.jdbc.core.simple.JdbcClient;
import org.springframework.transaction.PlatformTransactionManager;

/** What a scenario works with, and where its steps are recorded. */
public final class Ctx {

    public final JdbcTemplate jdbc;
    public final NamedParameterJdbcTemplate named;
    public final JdbcClient client;
    public final PlatformTransactionManager tm;
    public final DataSource dataSource;
    public final TxService tx;
    private final Connection peer;
    private final List<Map<String, Object>> steps = new ArrayList<>();

    Ctx(JdbcTemplate jdbc, NamedParameterJdbcTemplate named, JdbcClient client, PlatformTransactionManager tm,
            DataSource dataSource, TxService tx, Connection peer) {
        this.jdbc = jdbc;
        this.named = named;
        this.client = client;
        this.tm = tm;
        this.dataSource = dataSource;
        this.tx = tx;
        this.peer = peer;
    }

    /** A body that may throw anything. */
    @FunctionalInterface
    public interface Action {
        void run() throws Throwable;
    }

    /** A body with a result that may throw anything. */
    @FunctionalInterface
    public interface Producer<T> {
        T get() throws Throwable;
    }

    /**
     * Runs the body and records its result, or the exception it threw.
     * Returns the result, or null when it threw.
     */
    public <T> T step(String name, Producer<T> body) {
        Map<String, Object> step = new LinkedHashMap<>();
        step.put("name", name);
        T result = null;
        try {
            result = body.get();
            step.put("value", Enc.value(result));
        } catch (Throwable t) {
            step.put("exception", Enc.exception(t));
        }
        steps.add(step);
        return result;
    }

    /** Runs a body with no result and records that it returned, or what it threw. */
    public void run(String name, Action body) {
        Map<String, Object> step = new LinkedHashMap<>();
        step.put("name", name);
        try {
            body.run();
            step.put("value", Enc.voidValue());
        } catch (Throwable t) {
            step.put("exception", Enc.exception(t));
        }
        steps.add(step);
    }

    /** Records a value observed by the scenario. */
    public void note(String name, Object value) {
        Map<String, Object> step = new LinkedHashMap<>();
        step.put("name", name);
        step.put("value", Enc.value(value));
        steps.add(step);
    }

    /**
     * Records what a second connection sees now: the first column of
     * every row of the query, as text. The connection is in auto-commit
     * and is not part of the statement transcript.
     */
    public void peer(String name, String sql) {
        Map<String, Object> step = new LinkedHashMap<>();
        step.put("name", name);
        List<String> rows = new ArrayList<>();
        try (Statement st = peer.createStatement(); ResultSet rs = st.executeQuery(sql)) {
            while (rs.next()) {
                rows.add(rs.getString(1));
            }
            step.put("peer", rows);
        } catch (Exception e) {
            step.put("peer_error", e.getMessage());
        }
        steps.add(step);
    }

    /** Runs a body on another thread and waits for it. */
    public void onNewThread(Action body) throws Exception {
        Throwable[] failure = new Throwable[1];
        Thread t = new Thread(() -> {
            try {
                body.run();
            } catch (Throwable e) {
                failure[0] = e;
            }
        });
        t.start();
        t.join();
        if (failure[0] != null) {
            throw new IllegalStateException("thread body threw", failure[0]);
        }
    }

    void escaped(Throwable t) {
        Map<String, Object> step = new LinkedHashMap<>();
        step.put("name", "<escaped>");
        step.put("exception", Enc.exception(t));
        steps.add(step);
    }

    List<Map<String, Object>> steps() {
        return steps;
    }

    /** Callable adaptor for APIs that want one. */
    public static <T> Callable<T> callable(Producer<T> p) {
        return () -> {
            try {
                return p.get();
            } catch (Exception | Error e) {
                throw e;
            } catch (Throwable e) {
                throw new IllegalStateException(e);
            }
        };
    }
}
