// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jago.fixture.ledger;

import java.math.BigDecimal;
import java.time.Instant;
import java.time.temporal.ChronoUnit;
import java.util.List;
import java.util.Map;
import java.util.UUID;
import java.util.function.Function;
import java.util.stream.Collectors;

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
 */
@Service
public class TransferService {
    private static final int SCALE = 2;
    private final LedgerStore store;
    private final RiskClient risk;
    private final TransferEvents events;
    private final CacheManager caches;

    public TransferService(LedgerStore store, RiskClient risk, TransferEvents events, CacheManager caches) {
        this.store = store;
        this.risk = risk;
        this.events = events;
        this.caches = caches;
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

        Instant now = Instant.now().truncatedTo(ChronoUnit.MICROS);
        Transfer t = new Transfer(UUID.randomUUID(), tenant, from.id(), to.id(), amount, "COMPLETED", now);
        store.insertTransfer(t);

        BigDecimal fromBalance = from.balance().subtract(amount);
        store.updateBalance(tenant, from.id(), fromBalance, now);
        store.updateBalance(tenant, to.id(), to.balance().add(amount), now);
        store.insertEntry(tenant, t.id(), from.id(), amount.negate(), now);
        store.insertEntry(tenant, t.id(), to.id(), amount, now);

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
