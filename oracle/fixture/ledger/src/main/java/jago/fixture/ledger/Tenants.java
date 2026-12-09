// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jago.fixture.ledger;

import java.util.regex.Pattern;

/** Reads and checks the tenant named by the X-Tenant-Id request header. */
final class Tenants {
    static final String HEADER = "X-Tenant-Id";
    private static final Pattern VALID = Pattern.compile("[a-z0-9-]{1,32}");

    private Tenants() {
    }

    static String require(String header) {
        if (header == null || header.isBlank()) {
            throw new LedgerException.MissingTenant();
        }
        if (!VALID.matcher(header).matches()) {
            throw new LedgerException.InvalidRequest("invalid tenant");
        }
        return header;
    }
}
