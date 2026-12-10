// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package auditweb;

import jakarta.persistence.EntityManager;
import jakarta.persistence.PersistenceContext;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RestController;

@RestController
public class InjectionController {
    @PersistenceContext private EntityManager manager;

    @GetMapping("/probe")
    public String probe() {
        return manager == null ? "missing" : "injected";
    }
}
