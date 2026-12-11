// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package seed.advice;

import java.util.List;
import java.util.Optional;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RestController;
import seed.web.Greeting;

/**
 * Types written and read through a wrapper (a ResponseEntity, an Optional body): the
 * converter facts the witness records are keyed with the wrapper taken off.
 */
@RestController
public class EntityController {
    @GetMapping("/entity")
    public ResponseEntity<List<Greeting>> entity() {
        return ResponseEntity.ok(List.of(new Greeting("entity")));
    }

    @PostMapping("/echo")
    public String echo(@RequestBody Optional<String> body) {
        return body.orElse("none");
    }
}
