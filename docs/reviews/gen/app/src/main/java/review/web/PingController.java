// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package review.web;

import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;

import review.service.PingService;

/** The operation intended to convert: its closure is application code plus modelled types. */
@RestController
public class PingController {
    private final PingService service;

    public PingController(PingService service) {
        this.service = service;
    }

    @GetMapping("/ping")
    public String ping(@RequestParam(defaultValue = "there") String name) {
        return service.ping(name);
    }
}
