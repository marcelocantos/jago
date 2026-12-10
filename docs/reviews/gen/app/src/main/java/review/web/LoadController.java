// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package review.web;

import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;

/** Reflects on a class whose name is computed, not a constant. */
@RestController
public class LoadController {
    @GetMapping("/load")
    public String load(@RequestParam(defaultValue = "String") String name) throws Exception {
        String built = "java.lang." + name;
        return Class.forName(built).getSimpleName();
    }
}
