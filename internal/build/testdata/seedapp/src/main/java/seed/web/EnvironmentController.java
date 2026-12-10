// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package seed.web;

import org.springframework.core.env.Environment;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RestController;

/** The operation that does not convert: it reads Spring's Environment, which no pack models. */
@RestController
public class EnvironmentController {
    private final Environment environment;

    public EnvironmentController(Environment environment) {
        this.environment = environment;
    }

    @GetMapping("/env")
    public String env() {
        return environment.getProperty("seed.greeting", "none");
    }
}
