// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jago.fixture.ledger;

import java.math.BigDecimal;
import java.nio.charset.StandardCharsets;
import java.time.Duration;
import java.time.Instant;
import java.time.temporal.ChronoUnit;
import java.util.List;
import java.util.Map;
import java.util.UUID;
import java.util.function.Function;
import java.util.stream.Collectors;

import org.springframework.beans.factory.annotation.Value;
import org.springframework.cache.Cache;
import org.springframework.cache.CacheManager;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;
import org.springframework.transaction.support.TransactionSynchronization;
import org.springframework.transaction.support.TransactionSynchronizationManager;

import jago.fixture.ledger.Model.Account;
import jago.fixture.ledger.Model.Transfer;
import jago.fixture.ledger.Model.TransferRequest;

/**
 * Moves money between two accounts of one tenant. Writes the transfer, both balances and two
 * journal entries, then refuses to leave the debited account negative, which rolls all of it back.
 * After commit it evicts both cached accounts and publishes an event.
 *
 * <p>Four properties exist only for the oracle's negative controls, each a deliberately wrong
 * implementation the oracle must report: {@code ledger.clock-skew} (added to every generated
 * instant), {@code ledger.clock-truncate} (the unit generated instants are truncated to; MICROS by
 * default), {@code ledger.id-generator} ({@code random} by default; {@code fixed} is one constant
 * version-4 UUID, {@code derived} a version-4-shaped UUID computed from the request) and
 * {@code ledger.entry-order} ({@code debit-first} by default; {@code credit-first} writes the two
 * journal entries the other way round).
 */
@Service
public class TransferService {
    private static final int SCALE = 2;
    private final LedgerStore store;
    private final RiskClient risk;
    private final TransferEvents events;
    private final CacheManager caches;
    private final Duration clockSkew;
    private final ChronoUnit clockUnit;
    private final String idGenerator;
    private final boolean creditFirst;

    public TransferService(LedgerStore store, RiskClient risk, TransferEvents events, CacheManager caches,
            @Value("${ledger.clock-skew:0ms}") Duration clockSkew,
            @Value("${ledger.clock-truncate:MICROS}") ChronoUnit clockUnit,
            @Value("${ledger.id-generator:random}") String idGenerator,
            @Value("${ledger.entry-order:debit-first}") String entryOrder) {
        this.store = store;
        this.risk = risk;
        this.events = events;
        this.caches = caches;
        this.clockSkew = clockSkew;
        this.clockUnit = clockUnit;
        this.idGenerator = idGenerator;
        this.creditFirst = "credit-first".equals(entryOrder);
    }

    private UUID newId(String tenant, TransferRequest req) {
        switch (idGenerator) {
            case "fixed":
                return UUID.fromString("0f0f0f0f-0f0f-4f0f-8f0f-0f0f0f0f0f0f");
            case "derived": {
                UUID u = UUID.nameUUIDFromBytes((tenant + "|" + req.from() + "|" + req.to() + "|" + req.amount())
                    .getBytes(StandardCharsets.UTF_8));
                long msb = (u.getMostSignificantBits() & ~0xF000L) | 0x4000L;
                return new UUID(msb, u.getLeastSignificantBits());
            }
            default:
                return UUID.randomUUID();
        }
    }

    @Transactional
    public Transfer transfer(String tenant, TransferRequest req) {
        BigDecimal amount = validate(req);
        risk.check(tenant, req.from(), req.to(), amount);

        Map<String, Account> locked = store.lockAccounts(tenant, req.from(), req.to()).stream()
            .collect(Collectors.toMap(Account::id, Function.identity()));
        Account from = locked.get(req.from());
        if (from == null) {
            throw new LedgerException.AccountNotFound(req.from());
        }
        Account to = locked.get(req.to());
        if (to == null) {
            throw new LedgerException.AccountNotFound(req.to());
        }

        Instant now = Instant.now().plus(clockSkew).truncatedTo(clockUnit);
        Transfer t = new Transfer(newId(tenant, req), tenant, from.id(), to.id(), amount, "COMPLETED", now);
        store.insertTransfer(t);

        BigDecimal fromBalance = from.balance().subtract(amount);
        store.updateBalance(tenant, from.id(), fromBalance, now);
        store.updateBalance(tenant, to.id(), to.balance().add(amount), now);
        if (creditFirst) {
            store.insertEntry(tenant, t.id(), to.id(), amount, now);
            store.insertEntry(tenant, t.id(), from.id(), amount.negate(), now);
        } else {
            store.insertEntry(tenant, t.id(), from.id(), amount.negate(), now);
            store.insertEntry(tenant, t.id(), to.id(), amount, now);
        }

        if (fromBalance.signum() < 0) {
            throw new LedgerException.InsufficientFunds(from.id());
        }

        TransactionSynchronizationManager.registerSynchronization(new TransactionSynchronization() {
            @Override
            public void afterCommit() {
                Cache cache = caches.getCache(AccountQueries.CACHE);
                if (cache != null) {
                    for (String id : List.of(t.from(), t.to())) {
                        cache.evict(AccountQueries.key(tenant, id));
                    }
                }
                events.completed(t);
            }
        });
        return t;
    }

    @Transactional(readOnly = true)
    public Transfer get(String tenant, String id) {
        UUID uuid;
        try {
            uuid = UUID.fromString(id);
        } catch (IllegalArgumentException e) {
            throw new LedgerException.TransferNotFound(id);
        }
        return store.findTransfer(tenant, uuid).orElseThrow(() -> new LedgerException.TransferNotFound(id));
    }

    private static BigDecimal validate(TransferRequest req) {
        if (req == null || req.from() == null || req.to() == null || req.amount() == null) {
            throw new LedgerException.InvalidRequest("from, to and amount are required");
        }
        if (req.from().equals(req.to())) {
            throw new LedgerException.InvalidRequest("from and to must differ");
        }
        if (req.amount().signum() <= 0) {
            throw new LedgerException.InvalidRequest("amount must be positive");
        }
        if (req.amount().stripTrailingZeros().scale() > SCALE) {
            throw new LedgerException.InvalidRequest("amount has more than two decimal places");
        }
        return req.amount().setScale(SCALE);
    }
}
