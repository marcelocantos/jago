// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jago.fixture.ledger;

import java.math.BigDecimal;
import java.sql.ResultSet;
import java.sql.SQLException;
import java.time.Instant;
import java.time.OffsetDateTime;
import java.time.ZoneOffset;
import java.util.ArrayList;
import java.util.Collections;
import java.util.List;
import java.util.Optional;
import java.util.UUID;

import org.springframework.beans.factory.annotation.Value;
import org.springframework.jdbc.core.simple.JdbcClient;
import org.springframework.stereotype.Repository;

import jago.fixture.ledger.Model.Account;
import jago.fixture.ledger.Model.Transfer;

/**
 * All SQL of the ledger, through JdbcClient. Every query is scoped by tenant.
 *
 * <p>{@code ledger.list-order} ({@code asc} by default) exists only for the oracle's negative
 * control: {@code reversed} returns a tenant's accounts in the other order, with the SQL unchanged.
 */
@Repository
public class LedgerStore {
    private static final String ACCOUNT_COLUMNS = "SELECT id, tenant, owner, balance, updated_at FROM accounts";
    private final JdbcClient jdbc;
    private final boolean reversed;

    public LedgerStore(JdbcClient jdbc, @Value("${ledger.list-order:asc}") String listOrder) {
        this.jdbc = jdbc;
        this.reversed = "reversed".equals(listOrder);
    }

    Optional<Account> findAccount(String tenant, String id) {
        return jdbc.sql(ACCOUNT_COLUMNS + " WHERE tenant = ? AND id = ?")
            .param(tenant).param(id)
            .query(LedgerStore::account).optional();
    }

    List<Account> listAccounts(String tenant) {
        List<Account> out = new ArrayList<>(jdbc.sql(ACCOUNT_COLUMNS + " WHERE tenant = ? ORDER BY id")
            .param(tenant)
            .query(LedgerStore::account).list());
        if (reversed) {
            Collections.reverse(out);
        }
        return out;
    }

    List<Account> allAccounts() {
        return jdbc.sql(ACCOUNT_COLUMNS + " ORDER BY tenant, id")
            .query(LedgerStore::account).list();
    }

    /** Locks both accounts of a transfer in id order, so opposing transfers cannot deadlock. */
    List<Account> lockAccounts(String tenant, String a, String b) {
        return jdbc.sql(ACCOUNT_COLUMNS + " WHERE tenant = ? AND id IN (?, ?) ORDER BY id FOR UPDATE")
            .param(tenant).param(a).param(b)
            .query(LedgerStore::account).list();
    }

    void insertTransfer(Transfer t) {
        jdbc.sql("INSERT INTO transfers (id, tenant, from_account, to_account, amount, status, created_at) "
                + "VALUES (?, ?, ?, ?, ?, ?, ?)")
            .param(t.id()).param(t.tenant()).param(t.from()).param(t.to()).param(t.amount())
            .param(t.status()).param(odt(t.createdAt()))
            .update();
    }

    void updateBalance(String tenant, String id, BigDecimal balance, Instant now) {
        jdbc.sql("UPDATE accounts SET balance = ?, updated_at = ? WHERE tenant = ? AND id = ?")
            .param(balance).param(odt(now)).param(tenant).param(id)
            .update();
    }

    void insertEntry(String tenant, UUID transfer, String account, BigDecimal delta, Instant now) {
        jdbc.sql("INSERT INTO entries (tenant, transfer_id, account_id, delta, created_at) VALUES (?, ?, ?, ?, ?)")
            .param(tenant).param(transfer).param(account).param(delta).param(odt(now))
            .update();
    }

    Optional<Transfer> findTransfer(String tenant, UUID id) {
        return jdbc.sql("SELECT id, tenant, from_account, to_account, amount, status, created_at "
                + "FROM transfers WHERE tenant = ? AND id = ?")
            .param(tenant).param(id)
            .query((rs, n) -> new Transfer(rs.getObject("id", UUID.class), rs.getString("tenant"),
                rs.getString("from_account"), rs.getString("to_account"), rs.getBigDecimal("amount"),
                rs.getString("status"), instant(rs, "created_at")))
            .optional();
    }

    private static Account account(ResultSet rs, int n) throws SQLException {
        return new Account(rs.getString("id"), rs.getString("tenant"), rs.getString("owner"),
            rs.getBigDecimal("balance"), instant(rs, "updated_at"));
    }

    private static Instant instant(ResultSet rs, String column) throws SQLException {
        return rs.getObject(column, OffsetDateTime.class).toInstant();
    }

    private static OffsetDateTime odt(Instant i) {
        return OffsetDateTime.ofInstant(i, ZoneOffset.UTC);
    }
}
