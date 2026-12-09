// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package recorder.web;

import java.util.LinkedHashMap;
import java.util.Map;
import org.springframework.context.annotation.Profile;
import org.springframework.http.HttpStatus;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.ExceptionHandler;
import org.springframework.web.bind.annotation.RestControllerAdvice;
import org.springframework.web.servlet.resource.NoResourceFoundException;

/**
 * The catch-all advice many services declare. Active only under the
 * "catchall" profile: it has no selectors, so it also sees exceptions
 * raised before a handler was chosen (405, 415, 406, 404).
 */
@RestControllerAdvice
@Profile("catchall")
public class CatchAllAdvice {
    @ExceptionHandler(Exception.class)
    public ResponseEntity<Map<String, Object>> onAny(Exception ex) {
        Map<String, Object> m = new LinkedHashMap<>();
        m.put("handledBy", "CatchAllAdvice.onAny");
        m.put("type", ex.getClass().getName());
        m.put("message", ex.getMessage());
        return ResponseEntity.status(HttpStatus.INTERNAL_SERVER_ERROR).body(m);
    }

    @ExceptionHandler(NoResourceFoundException.class)
    public ResponseEntity<Map<String, Object>> onNoResource(NoResourceFoundException ex) {
        Map<String, Object> m = new LinkedHashMap<>();
        m.put("handledBy", "CatchAllAdvice.onNoResource");
        m.put("message", ex.getMessage());
        return ResponseEntity.status(HttpStatus.NOT_FOUND).body(m);
    }
}
