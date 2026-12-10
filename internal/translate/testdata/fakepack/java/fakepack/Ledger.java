// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package fakepack;

import java.util.ArrayList;
import java.util.List;

/**
 * A tiny stand-in for a framework class, used only to test the
 * translator's generic pack mechanism: thread-bound state, generic
 * templates, functional interfaces, varargs, fields.
 */
public final class Ledger {
    private static final ThreadLocal<List<String>> ENTRIES = ThreadLocal.withInitial(ArrayList::new);

    public static final String VERSION = "v1";
    public static Ledger DEFAULT = new Ledger("default");

    private final String name;
    public int limit = 10;

    public Ledger(String name) {
        this.name = name;
    }

    /** Thread-bound: appends to the current thread's entries. */
    public void record(String entry) {
        ENTRIES.get().add(name + ":" + entry);
    }

    /** Thread-bound: the current thread's entries. */
    public static List<String> entries() {
        return ENTRIES.get();
    }

    /** Thread-bound. */
    public static void clear() {
        ENTRIES.get().clear();
    }

    public String name() {
        return name;
    }

    /**
     * Three members whose model entries are wrong on purpose, to test
     * that the translator's own check of the Go it emitted turns a bad
     * template into a diagnostic on the method that uses it: a method the
     * Go type lacks, a result of the wrong Go type, and Go that does not
     * parse.
     */
    public int missingGo() {
        return 1;
    }

    public String wrongType() {
        return name;
    }

    public int notGo() {
        return 2;
    }

    public <T> T convert(Object value, Class<T> type) {
        return type.cast(value);
    }

    public static <T> T pick(T a, T b, boolean first) {
        return first ? a : b;
    }

    public <T> T query(String key, RowFn<T> fn) {
        return fn.map(key, key.length());
    }

    public <T> List<T> queryAll(RowFn<T> fn, String... keys) {
        List<T> out = new ArrayList<>();
        for (String k : keys) {
            out.add(fn.map(k, k.length()));
        }
        return out;
    }

    public String describe(Object... parts) {
        StringBuilder sb = new StringBuilder(name);
        for (Object p : parts) {
            sb.append('|').append(p);
        }
        return sb.toString();
    }

    public int sub(int a, int b) {
        return a - b;
    }

    /** Thread-bound: runs the hook, which records. */
    public void each(int n, Hook hook) {
        for (int i = 0; i < n; i++) {
            hook.fire(name + i);
        }
    }

    public void check(boolean ok) {
        if (!ok) {
            throw new LedgerException("check failed in " + name, 7);
        }
    }

    /** Calls the visitor once per key, on the calling thread. */
    public <T> java.util.List<T> walk(Visitor<T> visitor, String... keys) {
        java.util.List<T> out = new java.util.ArrayList<>();
        for (String k : keys) {
            out.add(visitor.visit(k, k.length()));
        }
        return out;
    }
}
