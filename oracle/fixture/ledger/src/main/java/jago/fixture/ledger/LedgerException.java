// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jago.fixture.ledger;

/** Failures the ledger maps to error bodies in {@link ErrorMapping}. */
public abstract class LedgerException extends RuntimeException {
    LedgerException(String message) {
        super(message);
    }

    public static final class MissingTenant extends LedgerException {
        MissingTenant() {
            super("X-Tenant-Id header is required");
        }
    }

    public static final class InvalidRequest extends LedgerException {
        InvalidRequest(String message) {
            super(message);
        }
    }

    public static final class AccountNotFound extends LedgerException {
        AccountNotFound(String id) {
            super("account " + id + " not found");
        }
    }

    public static final class TransferNotFound extends LedgerException {
        TransferNotFound(String id) {
            super("transfer " + id + " not found");
        }
    }

    public static final class InsufficientFunds extends LedgerException {
        InsufficientFunds(String account) {
            super("account " + account + " has insufficient funds");
        }
    }

    public static final class RiskRejected extends LedgerException {
        RiskRejected(String reason) {
            super("transfer rejected by risk check: " + reason);
        }
    }

    public static final class RiskUnavailable extends LedgerException {
        RiskUnavailable() {
            super("risk service unavailable");
        }
    }
}
