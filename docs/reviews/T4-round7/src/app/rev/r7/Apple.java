// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package rev.r7;

import com.apple.eawt.Application;

/** Concealed JDK type. getApplication does not choose code by name. */
public class Apple {
    public Application app() {
        return Application.getApplication();
    }
}
