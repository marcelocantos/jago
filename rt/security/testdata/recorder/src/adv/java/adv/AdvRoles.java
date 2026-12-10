// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
//
// From the independent review of rt/security (docs/reviews/rt-security/java),
// recorded here by this recorder on every Boot line.

package adv;

import org.springframework.stereotype.Component;

@Component("advRoles")
public class AdvRoles {
    public final String ADMIN = "ROLE_ADMIN";
    public final String BARE = "ADMIN";
    public final String USER = "USER";
}
