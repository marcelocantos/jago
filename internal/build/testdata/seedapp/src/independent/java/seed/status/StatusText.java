// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package seed.status;

import org.springframework.stereotype.Component;

/** A component of its own: nothing ExclaimCondition governs. */
@Component
public class StatusText {
    public String text() {
        return "ready";
    }
}
