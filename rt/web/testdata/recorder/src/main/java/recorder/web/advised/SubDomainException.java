// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package recorder.web.advised;

public class SubDomainException extends DomainException {
    public SubDomainException(String message) { super("sub", message); }
}
