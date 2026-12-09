// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package recorder;

import org.springframework.security.core.Authentication;
import org.springframework.stereotype.Component;

/** A bean that expressions call: @guard.owns(authentication, #name). */
@Component("guard")
public class Guard {
    public boolean owns(Authentication authentication, String name) {
        return authentication != null && authentication.getName().equals(name);
    }

    public boolean longName(String name) {
        return name != null && name.length() > 4;
    }
}
