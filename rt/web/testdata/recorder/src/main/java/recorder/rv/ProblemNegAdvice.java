// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package recorder.rv;

import org.springframework.context.annotation.Profile;
import org.springframework.http.HttpStatus;
import org.springframework.http.ProblemDetail;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.ExceptionHandler;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestControllerAdvice;

/**
 * Exception handlers that return a ProblemDetail and set no content
 * type. onState declares produces JSON; onArgument declares none.
 */
@RestControllerAdvice(basePackageClasses = ProblemNegController.class)
@Profile({"problemneg", "problemnegc"})
public class ProblemNegAdvice {
    @ExceptionHandler(IllegalArgumentException.class)
    public ResponseEntity<ProblemDetail> onArgument(IllegalArgumentException ex) {
        ProblemDetail pd = ProblemDetail.forStatusAndDetail(HttpStatus.BAD_REQUEST, ex.getMessage());
        pd.setTitle("argument");
        return ResponseEntity.status(HttpStatus.BAD_REQUEST).body(pd);
    }

    @ExceptionHandler(IllegalStateException.class)
    @RequestMapping(produces = "application/json")
    public ResponseEntity<ProblemDetail> onState(IllegalStateException ex) {
        ProblemDetail pd = ProblemDetail.forStatusAndDetail(HttpStatus.CONFLICT, ex.getMessage());
        pd.setTitle("state");
        return ResponseEntity.status(HttpStatus.CONFLICT).body(pd);
    }
}
