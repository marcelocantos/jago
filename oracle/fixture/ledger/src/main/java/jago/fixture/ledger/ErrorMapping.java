// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jago.fixture.ledger;

import java.util.LinkedHashMap;
import java.util.Map;

import org.slf4j.LoggerFactory;
import org.springframework.dao.DataAccessException;
import org.springframework.http.HttpStatus;
import org.springframework.http.ResponseEntity;
import org.springframework.http.converter.HttpMessageNotReadableException;
import org.springframework.transaction.TransactionException;
import org.springframework.web.bind.annotation.ExceptionHandler;
import org.springframework.web.bind.annotation.RestControllerAdvice;

/** Maps ledger failures to error bodies of the form {"error": code, "message": text}. */
@RestControllerAdvice
public class ErrorMapping {
    private final LedgerProperties props;

    public ErrorMapping(LedgerProperties props) {
        this.props = props;
    }

    @ExceptionHandler(LedgerException.MissingTenant.class)
    ResponseEntity<Map<String, Object>> missingTenant(LedgerException e) {
        return body(HttpStatus.BAD_REQUEST, "missing_tenant", e.getMessage());
    }

    @ExceptionHandler(LedgerException.InvalidRequest.class)
    ResponseEntity<Map<String, Object>> invalid(LedgerException e) {
        return body(HttpStatus.BAD_REQUEST, "invalid_request", e.getMessage());
    }

    @ExceptionHandler(HttpMessageNotReadableException.class)
    ResponseEntity<Map<String, Object>> unreadable(HttpMessageNotReadableException e) {
        return body(HttpStatus.BAD_REQUEST, "invalid_request", "malformed request body");
    }

    @ExceptionHandler(LedgerException.AccountNotFound.class)
    ResponseEntity<Map<String, Object>> accountNotFound(LedgerException e) {
        return body(HttpStatus.NOT_FOUND, "account_not_found", e.getMessage());
    }

    @ExceptionHandler(LedgerException.TransferNotFound.class)
    ResponseEntity<Map<String, Object>> transferNotFound(LedgerException e) {
        return body(HttpStatus.NOT_FOUND, "transfer_not_found", e.getMessage());
    }

    @ExceptionHandler(LedgerException.InsufficientFunds.class)
    ResponseEntity<Map<String, Object>> insufficientFunds(LedgerException e) {
        return body(HttpStatus.CONFLICT, props.insufficientFundsCode(), e.getMessage());
    }

    @ExceptionHandler(LedgerException.RiskRejected.class)
    ResponseEntity<Map<String, Object>> riskRejected(LedgerException e) {
        return body(HttpStatus.UNPROCESSABLE_ENTITY, "risk_rejected", e.getMessage());
    }

    @ExceptionHandler(LedgerException.RiskUnavailable.class)
    ResponseEntity<Map<String, Object>> riskUnavailable(LedgerException e) {
        return body(HttpStatus.BAD_GATEWAY, "risk_unavailable", e.getMessage());
    }

    @ExceptionHandler({DataAccessException.class, TransactionException.class})
    ResponseEntity<Map<String, Object>> storage(Exception e) {
        // Logged: a store failure the oracle did not induce must be explainable from the log.
        LoggerFactory.getLogger(ErrorMapping.class).warn("storage failure mapped to 503: {}", e.toString());
        return body(HttpStatus.SERVICE_UNAVAILABLE, "storage_unavailable", "the ledger store did not confirm the operation");
    }

    private static ResponseEntity<Map<String, Object>> body(HttpStatus status, String code, String message) {
        Map<String, Object> b = new LinkedHashMap<>();
        b.put("error", code);
        b.put("message", message);
        return ResponseEntity.status(status).body(b);
    }
}
