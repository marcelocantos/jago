// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package recorder.web.advised;

import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import org.springframework.core.annotation.Order;
import org.springframework.http.HttpStatus;
import org.springframework.http.ProblemDetail;
import org.springframework.http.ResponseEntity;
import org.springframework.http.converter.HttpMessageNotReadableException;
import org.springframework.validation.FieldError;
import org.springframework.web.bind.MethodArgumentNotValidException;
import org.springframework.web.bind.MissingServletRequestParameterException;
import org.springframework.web.bind.annotation.ExceptionHandler;
import org.springframework.web.bind.annotation.ResponseStatus;
import org.springframework.web.bind.annotation.RestControllerAdvice;
import org.springframework.web.method.annotation.MethodArgumentTypeMismatchException;

@RestControllerAdvice(basePackageClasses = AdvisedController.class)
@Order(1)
public class FirstAdvice {
    @ExceptionHandler(DomainException.class)
    public ResponseEntity<Map<String, Object>> onDomain(DomainException ex) {
        Map<String, Object> m = new LinkedHashMap<>();
        m.put("handledBy", "FirstAdvice.onDomain");
        m.put("code", ex.getCode());
        m.put("message", ex.getMessage());
        return ResponseEntity.unprocessableEntity().body(m);
    }

    @ExceptionHandler(SubDomainException.class)
    @ResponseStatus(HttpStatus.GONE)
    public Map<String, Object> onSubDomain(SubDomainException ex) {
        Map<String, Object> m = new LinkedHashMap<>();
        m.put("handledBy", "FirstAdvice.onSubDomain");
        m.put("message", ex.getMessage());
        return m;
    }

    @ExceptionHandler(MethodArgumentNotValidException.class)
    public ResponseEntity<Map<String, Object>> onInvalid(MethodArgumentNotValidException ex) {
        List<Map<String, Object>> errors = new ArrayList<>();
        for (FieldError fe : ex.getBindingResult().getFieldErrors()) {
            Map<String, Object> e = new LinkedHashMap<>();
            e.put("field", fe.getField());
            e.put("message", fe.getDefaultMessage());
            e.put("rejected", fe.getRejectedValue());
            e.put("code", fe.getCode());
            errors.add(e);
        }
        Map<String, Object> m = new LinkedHashMap<>();
        m.put("handledBy", "FirstAdvice.onInvalid");
        m.put("object", ex.getBindingResult().getObjectName());
        m.put("count", ex.getErrorCount());
        m.put("errors", errors);
        return ResponseEntity.badRequest().body(m);
    }

    @ExceptionHandler(HttpMessageNotReadableException.class)
    public ResponseEntity<Map<String, Object>> onUnreadable(HttpMessageNotReadableException ex) {
        Map<String, Object> m = new LinkedHashMap<>();
        m.put("handledBy", "FirstAdvice.onUnreadable");
        m.put("message", ex.getMessage());
        m.put("specific", ex.getMostSpecificCause().getMessage());
        return ResponseEntity.badRequest().body(m);
    }

    @ExceptionHandler(MissingServletRequestParameterException.class)
    public ResponseEntity<Map<String, Object>> onMissingParam(MissingServletRequestParameterException ex) {
        Map<String, Object> m = new LinkedHashMap<>();
        m.put("handledBy", "FirstAdvice.onMissingParam");
        m.put("name", ex.getParameterName());
        m.put("type", ex.getParameterType());
        m.put("message", ex.getMessage());
        return ResponseEntity.badRequest().body(m);
    }

    @ExceptionHandler(MethodArgumentTypeMismatchException.class)
    public ResponseEntity<Map<String, Object>> onMismatch(MethodArgumentTypeMismatchException ex) {
        Map<String, Object> m = new LinkedHashMap<>();
        m.put("handledBy", "FirstAdvice.onMismatch");
        m.put("name", ex.getName());
        m.put("value", ex.getValue());
        m.put("required", ex.getRequiredType() == null ? null : ex.getRequiredType().getSimpleName());
        m.put("message", ex.getMessage());
        return ResponseEntity.badRequest().body(m);
    }

    @ExceptionHandler(NumberFormatException.class)
    public ProblemDetail onNumberFormat(NumberFormatException ex) {
        ProblemDetail pd = ProblemDetail.forStatusAndDetail(HttpStatus.BAD_REQUEST, ex.getMessage());
        pd.setTitle("Not a number");
        return pd;
    }

    @ExceptionHandler(ArrayIndexOutOfBoundsException.class)
    public String onIndex(ArrayIndexOutOfBoundsException ex) {
        throw new IllegalStateException("handler failed");
    }
}
