// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jago.recorder;

import java.math.BigDecimal;
import java.sql.Types;
import java.util.ArrayList;
import java.util.List;
import java.util.Map;

import org.springframework.jdbc.support.GeneratedKeyHolder;
import org.springframework.jdbc.support.KeyHolder;

import jago.recorder.NamedScenarios.AccountBean;
import jago.recorder.NamedScenarios.AccountRecord;
import jago.recorder.RecorderApplication.Scenario;

/** JdbcClient scenarios (Spring Framework 6.1 and later). */
final class ClientScenarios {

    private ClientScenarios() {
    }

    static void register(Map<String, Scenario> s) {
        s.put("jdbc/client-update", c -> {
            c.step("positional", () -> c.client.sql("INSERT INTO account (id, owner, balance) VALUES (?, ?, ?)")
                    .param(60).param("hal").param(new BigDecimal("6.00")).update());
            c.step("positional-indexed", () -> c.client.sql("UPDATE account SET note = ? WHERE id = ?")
                    .param(2, 60).param(1, "indexed").update());
            c.step("params-varargs", () -> c.client.sql("UPDATE account SET note = ? WHERE id = ?")
                    .params("varargs", 60).update());
            c.step("params-list", () -> c.client.sql("UPDATE account SET note = ? WHERE id = ?")
                    .params(List.of("list", 60)).update());
            c.step("named", () -> c.client.sql("UPDATE account SET note = :note WHERE id = :id")
                    .param("note", "named").param("id", 60).update());
            c.step("named-map", () -> c.client.sql("UPDATE account SET note = :note WHERE id = :id")
                    .params(Map.of("note", "map", "id", 60)).update());
            c.step("typed", () -> c.client.sql("UPDATE account SET balance = ? WHERE id = ?")
                    .param(1, "8.5", Types.NUMERIC).param(2, 60).update());
            c.step("null-param", () -> c.client.sql("UPDATE account SET note = ? WHERE id = ?")
                    .param(null).param(60).update());
            c.step("no-params", () -> c.client.sql("UPDATE account SET note = 'none' WHERE id = 1").update());
            c.step("param-source-bean", () -> c.client.sql("UPDATE account SET note = :note WHERE id = :id")
                    .paramSource(new AccountBean(60, "x", BigDecimal.ONE, true, "bean")).update());
            c.step("param-source-record", () -> c.client.sql("UPDATE account SET note = :note WHERE id = :id")
                    .paramSource(new AccountRecord(60, "x", BigDecimal.ONE, true, "record")).update());
            c.step("mixed-named-then-positional", () -> c.client.sql("UPDATE account SET note = :note WHERE id = ?")
                    .param("note", "mixed").param(60).update());
        });

        s.put("jdbc/client-query", c -> {
            c.step("mapper-list", () -> c.client.sql("SELECT * FROM account WHERE id < ? ORDER BY id").param(3)
                    .query(JdbcScenarios.ACCOUNT).list());
            c.step("mapper-single", () -> c.client.sql("SELECT * FROM account WHERE id = :id").param("id", 1)
                    .query(JdbcScenarios.ACCOUNT).single());
            c.step("mapper-optional", () -> c.client.sql("SELECT * FROM account WHERE id = :id").param("id", 2)
                    .query(JdbcScenarios.ACCOUNT).optional());
            c.step("mapper-optional-empty", () -> c.client.sql("SELECT * FROM account WHERE id = :id")
                    .param("id", 999).query(JdbcScenarios.ACCOUNT).optional());
            c.step("mapper-single-empty", () -> c.client.sql("SELECT * FROM account WHERE id = :id").param("id", 999)
                    .query(JdbcScenarios.ACCOUNT).single());
            c.step("mapper-single-two", () -> c.client.sql("SELECT * FROM account ORDER BY id")
                    .query(JdbcScenarios.ACCOUNT).single());
            c.step("mapper-optional-two", () -> c.client.sql("SELECT * FROM account ORDER BY id")
                    .query(JdbcScenarios.ACCOUNT).optional());
            c.step("mapper-set", () -> c.client.sql("SELECT * FROM account ORDER BY id DESC")
                    .query(JdbcScenarios.ACCOUNT).set());
            c.step("mapper-stream", () -> {
                try (var stream = c.client.sql("SELECT * FROM account ORDER BY id")
                        .query(JdbcScenarios.ACCOUNT).stream()) {
                    return stream.filter(x -> x.contains("o")).toList();
                }
            });
            c.step("type-single", () -> c.client.sql("SELECT count(*) FROM account").query(Long.class).single());
            c.step("type-list", () -> c.client.sql("SELECT owner FROM account ORDER BY id").query(String.class).list());
            c.step("type-optional-null", () -> c.client.sql("SELECT note FROM account WHERE id = 1")
                    .query(String.class).optional());
            c.step("type-single-null", () -> c.client.sql("SELECT note FROM account WHERE id = 1")
                    .query(String.class).single());
            c.step("type-integer-from-count", () -> c.client.sql("SELECT count(*) FROM account")
                    .query(Integer.class).single());
            c.step("rows-list", () -> c.client.sql("SELECT id, owner FROM account ORDER BY id").query().listOfRows());
            c.step("rows-single", () -> c.client.sql("SELECT id, owner FROM account WHERE id = ?").param(1).query()
                    .singleRow());
            c.step("rows-single-empty", () -> c.client.sql("SELECT id, owner FROM account WHERE id = ?").param(999)
                    .query().singleRow());
            c.step("single-column", () -> c.client.sql("SELECT balance FROM account ORDER BY id").query()
                    .singleColumn());
            c.step("single-value", () -> c.client.sql("SELECT max(balance) FROM account").query().singleValue());
            c.step("single-value-empty", () -> c.client.sql("SELECT balance FROM account WHERE id = 999").query()
                    .singleValue());
            c.step("extractor", () -> c.client.sql("SELECT count(*) FROM account")
                    .query(rs -> { rs.next(); return rs.getInt(1) * 10; }));
            List<String> seen = new ArrayList<>();
            c.run("callback-handler", () -> c.client.sql("SELECT owner FROM account ORDER BY id")
                    .query(rs -> { seen.add(rs.getString(1)); }));
            c.note("seen", seen);
        });

        s.put("jdbc/client-mapped-class", c -> {
            c.step("record-list", () -> c.client.sql("SELECT * FROM account ORDER BY id")
                    .query(AccountRecord.class).list());
            c.step("bean-single", () -> c.client.sql("SELECT * FROM account WHERE id = ?").param(2)
                    .query(AccountBean.class).single());
            c.step("record-null-into-primitive", () -> c.client.sql(
                    "SELECT NULL::integer AS id, owner, balance, active, note FROM account WHERE id = 1")
                    .query(AccountRecord.class).single());
            c.step("record-missing-column", () -> c.client.sql("SELECT id, owner FROM account WHERE id = 1")
                    .query(AccountRecord.class).single());
        });

        s.put("jdbc/client-keys", c -> {
            KeyHolder kh = new GeneratedKeyHolder();
            c.step("insert", () -> c.client.sql("INSERT INTO entry (account_id, amount, memo) VALUES (:a, :amt, :m)")
                    .param("a", 1).param("amt", new BigDecimal("5.00")).param("m", "ck").update(kh));
            c.step("keys", () -> kh.getKeys());
            KeyHolder kh2 = new GeneratedKeyHolder();
            c.step("insert-columns", () -> c.client.sql("INSERT INTO entry (account_id, amount) VALUES (?, ?)")
                    .param(2).param(new BigDecimal("6.00")).update(kh2, "id"));
            c.step("key", () -> kh2.getKey());
        });

        s.put("jdbc/client-errors", c -> {
            c.step("duplicate", () -> c.client.sql("INSERT INTO account (id, owner, balance) VALUES (:id, :o, :b)")
                    .param("id", 1).param("o", "x").param("b", BigDecimal.ONE).update());
            c.step("bad-grammar", () -> c.client.sql("SELECT * FROM nowhere WHERE id = ?").param(1).query().listOfRows());
            c.step("missing-named", () -> c.client.sql("SELECT :a || :b").param("a", "x").query(String.class).single());
        });
    }
}
