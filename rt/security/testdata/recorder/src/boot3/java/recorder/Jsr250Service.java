// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package recorder;

import jakarta.annotation.security.DenyAll;
import jakarta.annotation.security.PermitAll;
import jakarta.annotation.security.RolesAllowed;

import org.springframework.stereotype.Service;

/** The JSR-250 annotations. */
@Service
public class Jsr250Service {
    @RolesAllowed("ADMIN") public String rolesAllowed() { return "ok"; }
    @RolesAllowed({ "STAFF", "ADMIN" }) public String rolesAllowedAny() { return "ok"; }
    @PermitAll public String permitAll() { return "ok"; }
    @DenyAll public String denyAll() { return "ok"; }
}
