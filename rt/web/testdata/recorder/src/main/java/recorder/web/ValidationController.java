// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package recorder.web;

import jakarta.validation.Valid;
import java.util.List;
import org.springframework.validation.annotation.Validated;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;

/** Bean validation of request bodies with Boot's default error handling. */
@RestController
@RequestMapping("/val")
public class ValidationController {
    @PostMapping("/order")
    public ValidatedOrder order(@Valid @RequestBody ValidatedOrder o) { return o; }

    @PostMapping("/order-validated")
    public ValidatedOrder orderValidated(@Validated @RequestBody ValidatedOrder o) { return o; }

    @PostMapping("/order-unchecked")
    public ValidatedOrder orderUnchecked(@RequestBody ValidatedOrder o) { return o; }

    @PostMapping("/misc")
    public String misc(@Valid @RequestBody ValidatedMisc m) { return "valid"; }

    @PostMapping("/line")
    public ValidatedOrder.Line line(@Valid @RequestBody ValidatedOrder.Line l) { return l; }
}
