// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package rev.r7;

import org.springframework.r7.FwDecl;

/** The method is declared on the framework superclass and nowhere in the JDK hierarchy. */
public class OnlyFw extends FwDecl {
    public void go() {
        getContextClassLoader();
    }
}
