// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package recorder.rv;

import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;
import org.springframework.context.annotation.Profile;
import org.springframework.http.HttpStatus;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.PutMapping;
import org.springframework.web.bind.annotation.RequestHeader;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;
import org.springframework.web.server.ResponseStatusException;

/** What a controller sees of the request and response a filter wrapped. */
@RestController
@Profile("wrap")
@RequestMapping("/rv/wrap")
public class WrapController {
    /** The servlet objects the controller is handed, and what binding read through them. */
    @GetMapping("/echo")
    public String echo(HttpServletRequest request, HttpServletResponse response,
            @RequestHeader(value = "X-Wrap", required = false) String bound) {
        response.setHeader("X-Out", "set");
        return "request=" + request.getClass().getSimpleName()
                + " response=" + response.getClass().getSimpleName()
                + " header=" + request.getHeader("X-Wrap")
                + " bound=" + bound
                + " attr=" + request.getAttribute("wrapped.attr")
                + " method=" + request.getMethod();
    }

    /** A header written by the framework from the entity, not by the controller. */
    @GetMapping("/entity")
    public ResponseEntity<String> entity() {
        return ResponseEntity.ok().header("X-Out", "entity").body("e");
    }

    /** The status the framework sets. */
    @GetMapping("/created")
    public ResponseEntity<String> created() {
        return ResponseEntity.status(HttpStatus.CREATED).body("c");
    }

    @PostMapping("/m")
    public String post() { return "post"; }

    @PutMapping("/m")
    public String put() { return "put"; }

    /** sendError by the framework: the wrapper decides the status. */
    @GetMapping("/missing")
    public String missing() {
        throw new ResponseStatusException(HttpStatus.NOT_FOUND, "wrap-missing");
    }

    @GetMapping("/teapot")
    public String teapot() {
        throw new ResponseStatusException(HttpStatus.I_AM_A_TEAPOT, "wrap-teapot");
    }

    @PostMapping("/post-fail")
    public String postFail() {
        throw new ResponseStatusException(HttpStatus.CONFLICT, "wrap-post-fail");
    }
}
