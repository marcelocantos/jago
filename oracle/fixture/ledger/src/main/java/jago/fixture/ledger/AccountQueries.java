// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jago.fixture.ledger;

import org.springframework.cache.annotation.Cacheable;
import org.springframework.stereotype.Service;

import jago.fixture.ledger.Model.Account;

/** Single-account reads, served through the "accounts" cache. Transfers evict after commit. */
@Service
public class AccountQueries {
    static final String CACHE = "accounts";
    private final LedgerStore store;

    public AccountQueries(LedgerStore store) {
        this.store = store;
    }

    @Cacheable(cacheNames = CACHE, key = "#tenant + ':' + #id")
    public Account get(String tenant, String id) {
        return store.findAccount(tenant, id).orElseThrow(() -> new LedgerException.AccountNotFound(id));
    }

    static String key(String tenant, String id) {
        return tenant + ":" + id;
    }
}
