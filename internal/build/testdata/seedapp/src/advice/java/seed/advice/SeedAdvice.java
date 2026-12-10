// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package seed.advice;

import org.springframework.http.HttpStatus;
import org.springframework.http.ProblemDetail;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.ExceptionHandler;
import org.springframework.web.bind.annotation.RestControllerAdvice;

/** Advice whose handler answers with a ResponseEntity of a ProblemDetail. */
@RestControllerAdvice
public class SeedAdvice {
    @ExceptionHandler(IllegalArgumentException.class)
    public ResponseEntity<ProblemDetail> badArgument(IllegalArgumentException e) {
        ProblemDetail detail = ProblemDetail.forStatusAndDetail(HttpStatus.BAD_REQUEST, e.getMessage());
        detail.setTitle("Bad argument");
        return ResponseEntity.status(HttpStatus.BAD_REQUEST).body(detail);
    }
}
