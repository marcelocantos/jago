// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package jago.witness;

import java.lang.reflect.Array;
import java.util.Collection;
import java.util.Map;

/**
 * Writes the plain data the dumps build (maps, lists, strings, numbers,
 * booleans, null) as JSON, with no dependency on the application's own
 * JSON library. Map order is kept.
 */
final class Json {
    private Json() { }

    static String write(Object v) {
        StringBuilder sb = new StringBuilder(1 << 16);
        write(sb, v);
        return sb.toString();
    }

    static void write(StringBuilder sb, Object v) {
        if (v == null) {
            sb.append("null");
        } else if (v instanceof String s) {
            sb.append(Witness.quoted(s));
        } else if (v instanceof Boolean || v instanceof Integer || v instanceof Long || v instanceof Short || v instanceof Byte) {
            sb.append(v);
        } else if (v instanceof Number n) {
            double d = n.doubleValue();
            if (Double.isNaN(d) || Double.isInfinite(d)) {
                sb.append(Witness.quoted(n.toString()));
            } else {
                sb.append(n);
            }
        } else if (v instanceof Character c) {
            sb.append(Witness.quoted(c.toString()));
        } else if (v instanceof Map<?, ?> m) {
            sb.append('{');
            boolean first = true;
            for (Map.Entry<?, ?> e : m.entrySet()) {
                if (!first) {
                    sb.append(',');
                }
                first = false;
                sb.append(Witness.quoted(String.valueOf(e.getKey()))).append(':');
                write(sb, e.getValue());
            }
            sb.append('}');
        } else if (v instanceof Collection<?> c) {
            sb.append('[');
            boolean first = true;
            for (Object o : c) {
                if (!first) {
                    sb.append(',');
                }
                first = false;
                write(sb, o);
            }
            sb.append(']');
        } else if (v.getClass().isArray()) {
            sb.append('[');
            for (int i = 0; i < Array.getLength(v); i++) {
                if (i > 0) {
                    sb.append(',');
                }
                write(sb, Array.get(v, i));
            }
            sb.append(']');
        } else if (v instanceof Class<?> k) {
            sb.append(Witness.quoted(k.getName()));
        } else if (v instanceof Enum<?> e) {
            sb.append(Witness.quoted(e.name()));
        } else {
            sb.append(Witness.quoted(String.valueOf(v)));
        }
    }
}
