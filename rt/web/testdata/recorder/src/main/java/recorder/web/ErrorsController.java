// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package recorder.web;

import java.util.LinkedHashMap;
import java.util.Map;
import org.springframework.http.HttpStatus;
import org.springframework.http.ProblemDetail;
import org.springframework.http.ResponseEntity;
import org.springframework.web.ErrorResponseException;
import org.springframework.web.bind.annotation.ExceptionHandler;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;
import org.springframework.web.server.ResponseStatusException;

/** Unadvised error paths: Boot's defaults, with one controller-local handler. */
@RestController
@RequestMapping("/err")
public class ErrorsController {
    @GetMapping("/runtime")
    public String runtime() { throw new RuntimeException("boom"); }

    @GetMapping("/runtime-no-message")
    public String runtimeNoMessage() { throw new RuntimeException(); }

    @GetMapping("/checked")
    public String checked() throws Exception { throw new Exception("checked"); }

    @GetMapping("/npe")
    public String npe() {
        String s = null;
        return String.valueOf(s.length());
    }

    @GetMapping("/arith")
    public String arith(@RequestParam(defaultValue = "0") int d) { return String.valueOf(10 / d); }

    @GetMapping("/illegal-state")
    public String illegalState() { throw new IllegalStateException("bad state"); }

    @GetMapping("/unsupported")
    public String unsupported() { throw new UnsupportedOperationException("not yet"); }

    @GetMapping("/not-found")
    public String notFound() { throw new ItemNotFoundException("item 5 not found"); }

    @GetMapping("/duplicate")
    public String duplicate() { throw new DuplicateItemException("item 5 exists"); }

    @GetMapping("/wrapped-not-found")
    public String wrappedNotFound() { throw new RuntimeException("wrapper", new ItemNotFoundException("inner")); }

    @GetMapping("/rse")
    public String rse(@RequestParam int code, @RequestParam(required = false) String reason) {
        throw new ResponseStatusException(HttpStatus.valueOf(code), reason);
    }

    @GetMapping("/rse-plain")
    public String rsePlain() { throw new ResponseStatusException(HttpStatus.FORBIDDEN); }

    @GetMapping("/rse-cause")
    public String rseCause() {
        throw new ResponseStatusException(HttpStatus.BAD_GATEWAY, "upstream failed", new IllegalStateException("io"));
    }

    @GetMapping("/error-response")
    public String errorResponse() {
        ProblemDetail pd = ProblemDetail.forStatusAndDetail(HttpStatus.PAYMENT_REQUIRED, "pay first");
        pd.setTitle("Payment needed");
        pd.setProperty("balance", 3);
        throw new ErrorResponseException(HttpStatus.PAYMENT_REQUIRED, pd, null);
    }

    @GetMapping("/problem-return")
    public ProblemDetail problemReturn() {
        ProblemDetail pd = ProblemDetail.forStatusAndDetail(HttpStatus.CONFLICT, "version clash");
        pd.setProperty("expected", 4);
        return pd;
    }

    @GetMapping("/problem-entity")
    public ResponseEntity<ProblemDetail> problemEntity() {
        return ResponseEntity.status(HttpStatus.GONE).body(ProblemDetail.forStatus(HttpStatus.GONE));
    }

    @ExceptionHandler(IllegalStateException.class)
    public ResponseEntity<Map<String, Object>> onIllegalState(IllegalStateException ex) {
        Map<String, Object> m = new LinkedHashMap<>();
        m.put("handledBy", "ErrorsController");
        m.put("message", ex.getMessage());
        return ResponseEntity.status(HttpStatus.CONFLICT).body(m);
    }
}
