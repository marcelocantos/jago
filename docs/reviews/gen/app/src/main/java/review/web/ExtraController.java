// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package review.web;

import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RestController;

import review.config.Extra;

/** Injects a bean that only StampRegistrar registers. */
@RestController
public class ExtraController {
    private final Extra extra;

    public ExtraController(Extra extra) {
        this.extra = extra;
    }

    @GetMapping("/extra")
    public String extra() {
        return extra.value();
    }
}
