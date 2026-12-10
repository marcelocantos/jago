// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package seedmm.lib;

import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;

/** An operation whose controller is in the library module. */
@RestController
public class ShoutController {
    private final ShoutService service;

    public ShoutController(ShoutService service) {
        this.service = service;
    }

    @GetMapping("/shout")
    public String shout(@RequestParam(defaultValue = "hey") String text) {
        return service.shout(text);
    }
}
