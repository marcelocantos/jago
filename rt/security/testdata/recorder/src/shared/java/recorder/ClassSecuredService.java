// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package recorder;

import org.springframework.security.access.prepost.PreAuthorize;
import org.springframework.stereotype.Service;

/** A class-level rule and a method that overrides it. */
@Service
@PreAuthorize("hasRole('ADMIN')")
public class ClassSecuredService {
    public String inherited() { return "ok"; }

    @PreAuthorize("permitAll") public String overridden() { return "ok"; }
}
