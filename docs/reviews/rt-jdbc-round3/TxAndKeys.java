// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package jago.recorder;

import java.sql.ResultSet;
import java.util.Arrays;
import java.util.Map;
import org.springframework.jdbc.support.JdbcTransactionManager;
import org.springframework.transaction.support.TransactionTemplate;

final class TxAndKeys {
    static final String STATE = "SELECT current_setting('transaction_read_only') || '/' || current_setting('transaction_isolation')";
    static void register(Map<String, RecorderApplication.Scenario> cases) {
        cases.put("jdbc/audit-point-projection", c -> {
            try (var con = c.dataSource.getConnection(); var ps = con.prepareStatement("SELECT 41, point(1,2), 43");
                    var rs = ps.executeQuery()) {
                rs.next();
                c.step("first", () -> rs.getInt(1));
                c.step("point", () -> rs.getString(2));
                c.step("last", () -> rs.getInt(3));
            }
        });
        cases.put("jdbc/audit-key-reuse", c -> {
            String sql = "INSERT INTO audit (id, what) VALUES (?, 'review') ON CONFLICT (id) DO NOTHING";
            try (var con = c.dataSource.getConnection(); var ps = con.prepareStatement(sql, new String[]{"id"})) {
                for (int n : new int[]{0, 1, 257, 0}) {
                    for (int i = 0; i < n; i++) {
                        ps.setInt(1, i);
                        ps.addBatch();
                    }
                    c.step("counts-" + n, () -> Arrays.toString(ps.executeBatch()));
                    c.step("keys-" + n, () -> {
                        var keys = new java.util.ArrayList<Integer>();
                        try (ResultSet rs = ps.getGeneratedKeys()) {
                            while (rs.next()) keys.add(rs.getInt(1));
                        }
                        return keys.toString();
                    });
                }
            }
        });
        cases.put("tx/audit-deadline", c -> {
            c.step("in-flight", () -> c.tx.timeoutOneSecond(() ->
                c.jdbc.queryForObject("SELECT 42 FROM pg_sleep(2)", Integer.class)));
            c.step("subsequent-query", () -> c.jdbc.queryForObject("SELECT 43", Integer.class));
        });
        for (int mode : new int[]{0, 3, 4}) {
            cases.put("tx/audit-mixed-" + mode, c -> {
                TransactionTemplate outer = new TransactionTemplate(c.tm);
                outer.setIsolationLevel(8);
                outer.setReadOnly(true);
                TransactionTemplate inner = new TransactionTemplate(new JdbcTransactionManager(c.dataSource));
                inner.setPropagationBehavior(mode);
                c.step("outer", () -> outer.execute(st -> {
                    c.step("before", () -> c.jdbc.queryForObject(STATE, String.class));
                    c.step("inner", () -> inner.execute(si -> c.jdbc.queryForObject(STATE, String.class)));
                    return c.jdbc.queryForObject(STATE, String.class);
                }));
                c.step("after", () -> c.jdbc.queryForObject(STATE, String.class));
            });
        }
        cases.put("tx/audit-checked", c -> {
            c.step("checked", () -> c.tx.required(() -> {
                c.jdbc.update("INSERT INTO audit (what) VALUES ('checked')");
                throw new TxService.CheckedProblem("review");
            }));
            c.peer("committed", "SELECT what FROM audit ORDER BY id");
        });
    }
}
