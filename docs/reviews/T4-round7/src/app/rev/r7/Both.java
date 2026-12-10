// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package rev.r7;

import org.springframework.r7.BothFace;

/** Extends Thread and implements a framework interface that declares the same method. */
public class Both extends Thread implements BothFace {
    public void go() {
        getContextClassLoader();
    }
}
