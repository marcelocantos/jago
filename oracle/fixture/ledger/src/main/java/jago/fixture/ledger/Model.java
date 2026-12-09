// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jago.fixture.ledger;

import java.math.BigDecimal;
import java.time.Instant;
import java.util.UUID;

/** Rows and request bodies of the ledger. */
final class Model {
    private Model() {
    }

    record Account(String id, String tenant, String owner, BigDecimal balance, Instant updatedAt) {
    }

    record Transfer(UUID id, String tenant, String from, String to, BigDecimal amount, String status,
            Instant createdAt) {
    }

    record TransferRequest(String from, String to, BigDecimal amount) {
    }

    record AccountView(String id, String owner, BigDecimal balance, Instant updatedAt) {
        static AccountView of(Account a) {
            return new AccountView(a.id(), a.owner(), a.balance(), a.updatedAt());
        }
    }

    record AdminAccountView(String tenant, String id, String owner, BigDecimal balance) {
        static AdminAccountView of(Account a) {
            return new AdminAccountView(a.tenant(), a.id(), a.owner(), a.balance());
        }
    }

    record TransferView(UUID id, String from, String to, BigDecimal amount, String status, Instant createdAt) {
        static TransferView of(Transfer t) {
            return new TransferView(t.id(), t.from(), t.to(), t.amount(), t.status(), t.createdAt());
        }
    }
}
