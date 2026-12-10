// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package recorder.rv;

import jakarta.servlet.http.HttpServletResponse;
import java.io.IOException;
import org.springframework.context.annotation.Profile;
import org.springframework.http.HttpStatus;
import org.springframework.http.ProblemDetail;
import org.springframework.http.ResponseEntity;
import org.springframework.stereotype.Controller;
import org.springframework.web.bind.annotation.ExceptionHandler;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.ResponseBody;
import org.springframework.web.bind.annotation.ResponseStatus;

/**
 * A @Controller whose every return value is written as Spring writes a
 * body: @ResponseBody on the method, a ResponseEntity, a ProblemDetail,
 * a void method with @ResponseStatus or with the response as a
 * parameter. rt/web honours these.
 */
@Controller
@Profile("views")
@RequestMapping("/rv/viewok")
public class ViewOkController {
    @GetMapping("/body")
    @ResponseBody
    public String body() { return "body"; }

    @GetMapping("/entity")
    public ResponseEntity<String> entity() { return ResponseEntity.ok("entity"); }

    @GetMapping("/problem")
    public ProblemDetail problem() { return ProblemDetail.forStatusAndDetail(HttpStatus.CONFLICT, "problem"); }

    @GetMapping("/void-status")
    @ResponseStatus(HttpStatus.ACCEPTED)
    public void voidStatus() { }

    @GetMapping("/void-response")
    public void voidResponse(HttpServletResponse response) throws IOException {
        response.setStatus(206);
        response.setContentType("text/plain");
        response.getWriter().write("direct");
    }

    @GetMapping("/state")
    @ResponseBody
    public String state() { throw new IllegalStateException("ok-boom"); }

    @ExceptionHandler(IllegalStateException.class)
    @ResponseBody
    public String onState(IllegalStateException e) { return "handled:" + e.getMessage(); }

    @GetMapping("/arith")
    @ResponseBody
    public String arith() { throw new ArithmeticException("ok-arith"); }

    @ExceptionHandler(ArithmeticException.class)
    public ResponseEntity<String> onArith(ArithmeticException e) {
        return ResponseEntity.status(HttpStatus.I_AM_A_TEAPOT).body("arith:" + e.getMessage());
    }
}
