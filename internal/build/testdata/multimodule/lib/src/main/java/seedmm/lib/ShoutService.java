// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package seedmm.lib;

import org.springframework.stereotype.Service;

/** A service in the library module. */
@Service
public class ShoutService {
    public String shout(String text) {
        return text.toUpperCase() + "!";
    }
}
