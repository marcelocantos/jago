// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package fakepack;

/** A framework exception an application class can extend and catch. */
public class LedgerException extends RuntimeException {
    private final int code;

    public LedgerException(String message, int code) {
        super(message);
        this.code = code;
    }

    public int getCode() {
        return code;
    }
}
