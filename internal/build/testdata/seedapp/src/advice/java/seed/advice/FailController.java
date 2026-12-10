// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package seed.advice;

import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;

/** An operation that fails, for the advice to answer. */
@RestController
public class FailController {
    @GetMapping("/fail")
    public String fail(@RequestParam(defaultValue = "bad") String why) {
        throw new IllegalArgumentException(why);
    }
}
