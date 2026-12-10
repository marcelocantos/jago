// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package seed.status;

import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RestController;

/** An operation independent of the greeting's punctuation. */
@RestController
public class StatusController {
    private final StatusText status;

    public StatusController(StatusText status) {
        this.status = status;
    }

    @GetMapping("/status")
    public String status() {
        return status.text();
    }
}
