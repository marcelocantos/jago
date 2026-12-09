// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package recorder.web.advised;

import java.util.LinkedHashMap;
import java.util.Map;
import org.springframework.core.annotation.Order;
import org.springframework.http.HttpStatus;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.ExceptionHandler;
import org.springframework.web.bind.annotation.RestControllerAdvice;

@RestControllerAdvice(assignableTypes = AdvisedController.class)
@Order(2)
public class SecondAdvice {
    @ExceptionHandler(IllegalArgumentException.class)
    public ResponseEntity<Map<String, Object>> onIllegalArgument(IllegalArgumentException ex) {
        Map<String, Object> m = new LinkedHashMap<>();
        m.put("handledBy", "SecondAdvice.onIllegalArgument");
        m.put("message", ex.getMessage());
        return ResponseEntity.badRequest().body(m);
    }

    @ExceptionHandler(RuntimeException.class)
    public ResponseEntity<Map<String, Object>> onRuntime(RuntimeException ex) {
        Map<String, Object> m = new LinkedHashMap<>();
        m.put("handledBy", "SecondAdvice.onRuntime");
        m.put("type", ex.getClass().getSimpleName());
        m.put("message", ex.getMessage());
        return ResponseEntity.status(HttpStatus.INTERNAL_SERVER_ERROR).body(m);
    }

    /** More specific than anything FirstAdvice declares for this type, but FirstAdvice is consulted first. */
    @ExceptionHandler(SubDomainException.class)
    public ResponseEntity<String> onSubDomainLate(SubDomainException ex) {
        return ResponseEntity.status(HttpStatus.IM_USED).body("never reached");
    }
}
