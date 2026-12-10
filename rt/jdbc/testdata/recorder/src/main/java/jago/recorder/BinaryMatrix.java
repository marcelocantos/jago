// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jago.recorder;

import java.io.InputStream;
import java.sql.Connection;
import java.sql.PreparedStatement;
import java.sql.ResultSet;
import java.util.ArrayList;
import java.util.List;
import java.util.Map;

import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;

import org.springframework.jdbc.core.ConnectionCallback;

import jago.recorder.RecorderApplication.Scenario;

/**
 * The binary-transfer matrix: for every column type and value listed in
 * binary-matrix.json (a resource the Go twin reads too), one statement
 * selecting all the values is executed six times on one connection.
 * pgjdbc sends the first executions unnamed with text results, prepares
 * the statement on the server at the fifth (prepareThreshold), and from
 * the sixth asks for binary results for most types. Every getter in the
 * list and getObject(index, Class) for every class in the list are read
 * on every row of the first and of the sixth execution. A scenario per
 * type: jdbc/r3-binary-matrix-NAME. Each value is the class and the
 * value, so that the class getObject returns is compared too.
 */
final class BinaryMatrix {

    private BinaryMatrix() {
    }

    static final int EXECUTIONS = 6;

    static void register(Map<String, Scenario> s) throws Exception {
        JsonNode def;
        try (InputStream in = BinaryMatrix.class.getResourceAsStream("/binary-matrix.json")) {
            def = new ObjectMapper().readTree(in);
        }
        List<String> getters = new ArrayList<>();
        def.get("getters").forEach(g -> getters.add(g.asText()));
        List<Class<?>> classes = new ArrayList<>();
        for (JsonNode c : def.get("classes")) {
            classes.add(Class.forName(c.asText()));
        }
        for (JsonNode t : def.get("types")) {
            String sql = sql(t);
            s.put("jdbc/r3-binary-matrix-" + t.get("name").asText(), c -> c.jdbc.execute((ConnectionCallback<Void>) con -> {
                run(c, con, sql, getters, classes);
                return null;
            }));
        }
    }

    /** SELECT v FROM (VALUES (1, CAST('...' AS type)), ...) AS m(i, v) ORDER BY i. */
    static String sql(JsonNode t) {
        StringBuilder b = new StringBuilder("SELECT v FROM (VALUES ");
        int i = 0;
        for (JsonNode v : t.get("values")) {
            if (i > 0) {
                b.append(", ");
            }
            i++;
            b.append('(').append(i).append(", CAST(");
            if (v.isNull()) {
                b.append("NULL");
            } else {
                b.append('\'').append(v.asText().replace("'", "''")).append('\'');
            }
            b.append(" AS ").append(t.get("sql").asText()).append("))");
        }
        return b.append(") AS m(i, v) ORDER BY i").toString();
    }

    static void run(Ctx c, Connection con, String sql, List<String> getters, List<Class<?>> classes) throws java.sql.SQLException {
        for (int exec = 1; exec <= EXECUTIONS; exec++) {
            String phase = exec == 1 ? "text" : exec == EXECUTIONS ? "binary" : null;
            try (PreparedStatement ps = con.prepareStatement(sql); ResultSet rs = ps.executeQuery()) {
                if (phase == null) {
                    continue;
                }
                int row = 0;
                while (rs.next()) {
                    row++;
                    String prefix = row + "/" + phase + "/";
                    for (String g : getters) {
                        c.step(prefix + g, () -> classAndValue(get(rs, g)));
                    }
                    for (Class<?> k : classes) {
                        c.step(prefix + "getObject(" + k.getName() + ")", () -> classAndValue(rs.getObject(1, k)));
                    }
                }
            }
        }
    }

    static List<Object> classAndValue(Object v) {
        List<Object> out = new ArrayList<>();
        out.add(v == null ? "null" : v.getClass().getName());
        out.add(v);
        return out;
    }

    static Object get(ResultSet rs, String getter) throws Exception {
        return switch (getter) {
            case "getString" -> rs.getString(1);
            case "getBoolean" -> rs.getBoolean(1);
            case "getByte" -> rs.getByte(1);
            case "getShort" -> rs.getShort(1);
            case "getInt" -> rs.getInt(1);
            case "getLong" -> rs.getLong(1);
            case "getFloat" -> rs.getFloat(1);
            case "getDouble" -> rs.getDouble(1);
            case "getBigDecimal" -> rs.getBigDecimal(1);
            case "getBytes" -> rs.getBytes(1);
            case "getDate" -> rs.getDate(1);
            case "getTime" -> rs.getTime(1);
            case "getTimestamp" -> rs.getTimestamp(1);
            case "getObject" -> rs.getObject(1);
            default -> throw new IllegalArgumentException(getter);
        };
    }
}
