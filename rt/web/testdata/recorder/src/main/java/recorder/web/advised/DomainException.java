// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package recorder.web.advised;

public class DomainException extends RuntimeException {
    private final String code;

    public DomainException(String code, String message) {
        super(message);
        this.code = code;
    }

    public String getCode() { return code; }
}
