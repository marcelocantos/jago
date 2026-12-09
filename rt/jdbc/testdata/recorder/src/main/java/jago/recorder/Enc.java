// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jago.recorder;

import java.sql.BatchUpdateException;
import java.sql.SQLException;
import java.util.ArrayList;
import java.util.Collection;
import java.util.HexFormat;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Optional;

import org.postgresql.util.PGobject;

/**
 * The recorded form of a Java value: its class name and a canonical
 * text, or its items. rt/jdbc/jdbctest encodes Go values the same way.
 */
final class Enc {

    private Enc() {
    }

    static Map<String, Object> voidValue() {
        Map<String, Object> m = new LinkedHashMap<>();
        m.put("type", "void");
        return m;
    }

    static Map<String, Object> value(Object v) {
        Map<String, Object> m = new LinkedHashMap<>();
        if (v == null) {
            m.put("type", "null");
        } else if (v instanceof Double d) {
            // The bits, so that the comparison does not depend on either
            // side's number formatting.
            m.put("type", "java.lang.Double");
            m.put("value", Long.toHexString(Double.doubleToLongBits(d)));
            m.put("text", d.toString());
        } else if (v instanceof Float f) {
            m.put("type", "java.lang.Float");
            m.put("value", Integer.toHexString(Float.floatToIntBits(f)));
            m.put("text", f.toString());
        } else if (v instanceof byte[] b) {
            m.put("type", "byte[]");
            m.put("value", HexFormat.of().formatHex(b));
        } else if (v instanceof int[] a) {
            m.put("type", "int[]");
            List<Object> items = new ArrayList<>();
            for (int x : a) {
                items.add(value(x));
            }
            m.put("items", items);
        } else if (v instanceof long[] a) {
            m.put("type", "long[]");
            List<Object> items = new ArrayList<>();
            for (long x : a) {
                items.add(value(x));
            }
            m.put("items", items);
        } else if (v instanceof Object[] a) {
            m.put("type", v.getClass().getComponentType().getName() + "[]");
            List<Object> items = new ArrayList<>();
            for (Object x : a) {
                items.add(value(x));
            }
            m.put("items", items);
        } else if (v instanceof Optional<?> o) {
            m.put("type", "java.util.Optional");
            List<Object> items = new ArrayList<>();
            o.ifPresent(x -> items.add(value(x)));
            m.put("items", items);
        } else if (v instanceof Collection<?> c) {
            m.put("type", collectionKind(c));
            m.put("class", v.getClass().getName());
            List<Object> items = new ArrayList<>();
            for (Object x : c) {
                items.add(value(x));
            }
            m.put("items", items);
        } else if (v instanceof Map<?, ?> map) {
            m.put("type", "map");
            m.put("class", v.getClass().getName());
            List<Object> entries = new ArrayList<>();
            for (Map.Entry<?, ?> e : map.entrySet()) {
                entries.add(List.of(value(e.getKey()), value(e.getValue())));
            }
            m.put("entries", entries);
        } else if (v instanceof PGobject o) {
            m.put("type", "org.postgresql.util.PGobject");
            m.put("value", o.getType() + ":" + o.getValue());
        } else if (v instanceof java.sql.Array a) {
            m.put("type", "java.sql.Array");
            m.put("value", a.toString());
        } else {
            m.put("type", v.getClass().getName());
            m.put("value", v.toString());
        }
        return m;
    }

    private static String collectionKind(Collection<?> c) {
        if (c instanceof List) {
            return "list";
        }
        if (c instanceof java.util.Set) {
            return "set";
        }
        return "collection";
    }

    static Map<String, Object> exception(Throwable t) {
        return exception(t, 0);
    }

    private static Map<String, Object> exception(Throwable t, int depth) {
        Map<String, Object> m = new LinkedHashMap<>();
        m.put("class", t.getClass().getName());
        m.put("message", t.getMessage());
        if (t instanceof SQLException s) {
            m.put("sql_state", s.getSQLState());
        }
        if (t instanceof BatchUpdateException b) {
            m.put("update_counts", value(b.getUpdateCounts()));
        }
        if (t.getCause() != null && t.getCause() != t && depth < 6) {
            m.put("cause", exception(t.getCause(), depth + 1));
        }
        return m;
    }
}
