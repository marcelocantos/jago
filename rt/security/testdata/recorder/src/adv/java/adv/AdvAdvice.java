// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
//
// From the independent review of rt/security (docs/reviews/rt-security/java),
// recorded here by this recorder on every Boot line.

package adv;

import java.net.URI;
import java.time.Instant;
import jakarta.servlet.http.HttpServletRequest;
import org.springframework.context.annotation.Profile;
import org.springframework.http.HttpStatus;
import org.springframework.http.ProblemDetail;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.ControllerAdvice;
import org.springframework.web.bind.annotation.ExceptionHandler;
import org.springframework.web.bind.annotation.ResponseBody;

@ControllerAdvice
@Profile("adv-method-advice")
public class AdvAdvice {
    @ExceptionHandler(Exception.class)
    @ResponseBody
    public ResponseEntity<ProblemDetail> handle(Exception e, HttpServletRequest request) {
        ProblemDetail pd = ProblemDetail.forStatus(HttpStatus.INTERNAL_SERVER_ERROR);
        pd.setType(URI.create(request.getRequestURL().toString()));
        pd.setTitle(e.getClass().getSimpleName());
        pd.setDetail("caught by advice");
        pd.setProperty("timestamp", Instant.now());
        return ResponseEntity.status(HttpStatus.INTERNAL_SERVER_ERROR).body(pd);
    }
}
