// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package seedmm.app;

import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;
import seedmm.lib.ShoutService;

/** An operation in the application module that calls the library module. */
@RestController
public class EchoController {
    private final ShoutService service;

    public EchoController(ShoutService service) {
        this.service = service;
    }

    @GetMapping("/echo")
    public String echo(@RequestParam(defaultValue = "hello") String text) {
        return "echo " + service.shout(text);
    }
}
