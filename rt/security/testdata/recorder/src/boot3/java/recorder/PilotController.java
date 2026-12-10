// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package recorder;

import org.springframework.context.annotation.Profile;
import org.springframework.security.access.prepost.PreAuthorize;
import org.springframework.security.core.context.SecurityContextHolder;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;
import org.springframework.web.context.request.ServletWebRequest;

/** Handlers secured as the pilot's are: @PreAuthorize on the controller method, the role read from a bean. */
@RestController
@Profile({ "pilot", "pilot-plain" })
public class PilotController {
    @PreAuthorize("hasRole(@roles.OWNER_ADMIN)")
    @RequestMapping("/api/owners")
    public String owners(ServletWebRequest req) {
        return req.getRequest().getMethod() + " owners " + Api.describe(SecurityContextHolder.getContext().getAuthentication());
    }

    @PreAuthorize("hasRole(@roles.VET_ADMIN)")
    @GetMapping("/api/vets")
    public String vets() {
        return "vets " + Api.describe(SecurityContextHolder.getContext().getAuthentication());
    }

    @PreAuthorize("hasAnyRole(@roles.OWNER_ADMIN, @roles.VET_ADMIN)")
    @GetMapping("/api/visits")
    public String visits() {
        return "visits";
    }
}
