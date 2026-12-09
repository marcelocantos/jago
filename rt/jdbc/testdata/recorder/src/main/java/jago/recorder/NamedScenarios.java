// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jago.recorder;

import java.math.BigDecimal;
import java.sql.Types;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.HashMap;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;

import org.springframework.jdbc.core.namedparam.BeanPropertySqlParameterSource;
import org.springframework.jdbc.core.namedparam.MapSqlParameterSource;
import org.springframework.jdbc.core.namedparam.SqlParameterSource;
import org.springframework.jdbc.support.GeneratedKeyHolder;
import org.springframework.jdbc.support.KeyHolder;

import jago.recorder.RecorderApplication.Scenario;

/** NamedParameterJdbcTemplate scenarios. */
final class NamedScenarios {

    private NamedScenarios() {
    }

    /** A bean read through its getters by BeanPropertySqlParameterSource. */
    public static class AccountBean {
        private Integer id;
        private String owner;
        private BigDecimal balance;
        private boolean active;
        private String note;

        public AccountBean() {
        }

        public AccountBean(Integer id, String owner, BigDecimal balance, boolean active, String note) {
            this.id = id;
            this.owner = owner;
            this.balance = balance;
            this.active = active;
            this.note = note;
        }

        public Integer getId() {
            return id;
        }

        public void setId(Integer id) {
            this.id = id;
        }

        public String getOwner() {
            return owner;
        }

        public void setOwner(String owner) {
            this.owner = owner;
        }

        public BigDecimal getBalance() {
            return balance;
        }

        public void setBalance(BigDecimal balance) {
            this.balance = balance;
        }

        public boolean isActive() {
            return active;
        }

        public void setActive(boolean active) {
            this.active = active;
        }

        public String getNote() {
            return note;
        }

        public void setNote(String note) {
            this.note = note;
        }

        @Override
        public String toString() {
            return "AccountBean(" + id + "," + owner + "," + balance + "," + active + "," + note + ")";
        }
    }

    /** A record, for the data-class and simple-property row mappers. */
    public record AccountRecord(int id, String owner, BigDecimal balance, boolean active, String note) {
    }

    static void register(Map<String, Scenario> s) {
        s.put("jdbc/named-update", c -> {
            MapSqlParameterSource p = new MapSqlParameterSource()
                    .addValue("id", 40)
                    .addValue("owner", "erin")
                    .addValue("balance", new BigDecimal("9.99"))
                    .addValue("note", null);
            c.step("insert-source", () -> c.named.update(
                    "INSERT INTO account (id, owner, balance, note) VALUES (:id, :owner, :balance, :note)", p));
            Map<String, Object> m = new HashMap<>();
            m.put("note", "from map");
            m.put("id", 40);
            c.step("update-map", () -> c.named.update("UPDATE account SET note = :note WHERE id = :id", m));
            c.step("repeated-name", () -> c.named.update(
                    "UPDATE account SET note = :v, owner = :v WHERE id = :id",
                    new MapSqlParameterSource("v", "same").addValue("id", 40)));
            c.step("typed-null", () -> c.named.update("UPDATE account SET note = :note WHERE id = :id",
                    new MapSqlParameterSource().addValue("note", null, Types.VARCHAR).addValue("id", 40)));
            c.step("typed-value", () -> c.named.update("UPDATE account SET balance = :b WHERE id = :id",
                    new MapSqlParameterSource().addValue("b", "12.5", Types.NUMERIC).addValue("id", 40)));
            c.step("no-params", () -> c.named.update("UPDATE account SET note = 'np' WHERE id = 1",
                    new MapSqlParameterSource()));
        });

        s.put("jdbc/named-query", c -> {
            c.step("list-mapper", () -> c.named.query(
                    "SELECT * FROM account WHERE balance >= :min AND active = :active ORDER BY id",
                    new MapSqlParameterSource("min", BigDecimal.TEN).addValue("active", true),
                    JdbcScenarios.ACCOUNT));
            c.step("in-list", () -> c.named.query("SELECT * FROM account WHERE id IN (:ids) ORDER BY id",
                    Map.of("ids", List.of(1, 3, 99)), JdbcScenarios.ACCOUNT));
            c.step("in-array-rows", () -> c.named.queryForList(
                    "SELECT id FROM account WHERE (id, owner) IN (:pairs) ORDER BY id",
                    Map.of("pairs", List.of(new Object[] {1, "alice"}, new Object[] {2, "nobody"})), Integer.class));
            c.step("for-object-type", () -> c.named.queryForObject(
                    "SELECT count(*) FROM account WHERE owner LIKE :pattern", Map.of("pattern", "%o%"), Long.class));
            c.step("for-object-mapper", () -> c.named.queryForObject("SELECT * FROM account WHERE owner = :owner",
                    new MapSqlParameterSource("owner", "bob"), JdbcScenarios.ACCOUNT));
            c.step("for-object-zero", () -> c.named.queryForObject("SELECT owner FROM account WHERE id = :id",
                    Map.of("id", 999), String.class));
            c.step("for-map", () -> c.named.queryForMap("SELECT id, owner FROM account WHERE id = :id",
                    Map.of("id", 2)));
            c.step("for-list-maps", () -> c.named.queryForList("SELECT id, note FROM account WHERE id > :id ORDER BY id",
                    Map.of("id", 1)));
            c.step("extractor", () -> c.named.query("SELECT owner FROM account WHERE id = :id",
                    Map.of("id", 3), rs -> rs.next() ? rs.getString(1) : "none"));
            List<String> seen = new ArrayList<>();
            c.run("callback-handler", () -> c.named.query("SELECT owner FROM account WHERE id <> :id ORDER BY id",
                    Map.of("id", 1), rs -> { seen.add(rs.getString(1)); }));
            c.note("seen", seen);
            c.step("no-param-map", () -> c.named.query("SELECT * FROM account ORDER BY id", JdbcScenarios.ACCOUNT));
        });

        s.put("jdbc/named-parsing", c -> {
            LinkedHashMap<String, Object> p = new LinkedHashMap<>();
            p.put("id", 1);
            p.put("x", "v");
            c.step("cast-and-literal", () -> c.named.queryForObject(
                    "SELECT :id::text || ':notaparam' || ' ' || :x", p, String.class));
            c.step("braces", () -> c.named.queryForObject("SELECT :{x} || 'y'", p, String.class));
            c.step("ampersand", () -> c.named.queryForObject("SELECT &x || 'z'", p, String.class));
            c.step("comment", () -> c.named.queryForObject(
                    "SELECT :x -- :ignored\n || /* :also */ 'w'", p, String.class));
            c.step("escaped-colon", () -> c.named.queryForObject("SELECT 'a' || '\\:x' || :x", p, String.class));
            c.step("double-quoted", () -> c.named.queryForObject("SELECT :x AS \":x\"", p, String.class));
            c.step("dollar-quoted", () -> c.named.queryForObject("SELECT $q$:x$q$ || :x", p, String.class));
            c.step("question-mark-mix", () -> c.named.queryForObject("SELECT ? || :x", p, String.class));
            c.step("missing", () -> c.named.queryForObject("SELECT :nope", p, String.class));
            c.step("missing-source", () -> c.named.queryForObject("SELECT :nope",
                    new MapSqlParameterSource("x", 1), String.class));
            c.step("empty-in-list", () -> c.named.queryForList("SELECT id FROM account WHERE id IN (:ids)",
                    Map.of("ids", List.of()), Integer.class));
            c.step("jsonb-operator", () -> c.named.queryForObject(
                    "SELECT (c_jsonb -> 'k' ->> 0) || :x FROM typed WHERE id = :id", p, String.class));
        });

        s.put("jdbc/named-batch", c -> {
            SqlParameterSource[] batch = new SqlParameterSource[] {
                    new MapSqlParameterSource("id", 41).addValue("owner", "f41").addValue("balance", BigDecimal.ONE),
                    new MapSqlParameterSource("id", 42).addValue("owner", "f42").addValue("balance", BigDecimal.TEN),
            };
            c.step("sources", () -> c.named.batchUpdate(
                    "INSERT INTO account (id, owner, balance) VALUES (:id, :owner, :balance)", batch));
            @SuppressWarnings("unchecked")
            Map<String, Object>[] maps = new Map[] {Map.of("id", 41, "note", "m41"), Map.of("id", 42, "note", "m42"),
                    Map.of("id", 999, "note", "none")};
            c.step("maps", () -> c.named.batchUpdate("UPDATE account SET note = :note WHERE id = :id", maps));
            c.step("empty", () -> c.named.batchUpdate("UPDATE account SET note = :note WHERE id = :id",
                    new SqlParameterSource[0]));
        });

        s.put("jdbc/named-keys", c -> {
            KeyHolder kh = new GeneratedKeyHolder();
            c.step("insert", () -> c.named.update("INSERT INTO entry (account_id, amount, memo) VALUES (:a, :amt, :memo)",
                    new MapSqlParameterSource("a", 1).addValue("amt", new BigDecimal("3.00")).addValue("memo", "k"),
                    kh));
            c.step("keys", () -> kh.getKeys());
            KeyHolder kh2 = new GeneratedKeyHolder();
            c.step("insert-columns", () -> c.named.update("INSERT INTO entry (account_id, amount) VALUES (:a, :amt)",
                    new MapSqlParameterSource("a", 2).addValue("amt", new BigDecimal("4.00")), kh2,
                    new String[] {"id"}));
            c.step("key", () -> kh2.getKey());
        });

        s.put("jdbc/named-bean", c -> {
            AccountBean bean = new AccountBean(45, "gina", new BigDecimal("77.10"), false, null);
            c.step("insert", () -> c.named.update(
                    "INSERT INTO account (id, owner, balance, active, note) VALUES (:id, :owner, :balance, :active, :note)",
                    new BeanPropertySqlParameterSource(bean)));
            bean.setNote("updated");
            c.step("update", () -> c.named.update("UPDATE account SET note = :note WHERE id = :id",
                    new BeanPropertySqlParameterSource(bean)));
            c.step("missing-property", () -> c.named.update("UPDATE account SET note = :nope WHERE id = :id",
                    new BeanPropertySqlParameterSource(bean)));
            c.step("batch", () -> c.named.batchUpdate("UPDATE account SET balance = :balance WHERE id = :id",
                    new SqlParameterSource[] {
                            new BeanPropertySqlParameterSource(new AccountBean(1, "a", new BigDecimal("1.11"), true, null)),
                            new BeanPropertySqlParameterSource(new AccountBean(2, "b", new BigDecimal("2.22"), true, null))}));
            c.step("names", () -> Arrays.asList(new BeanPropertySqlParameterSource(bean).getReadablePropertyNames()));
        });
    }
}
