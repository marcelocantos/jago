// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jago.recorder;

import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Isolation;
import org.springframework.transaction.annotation.Propagation;
import org.springframework.transaction.annotation.Transactional;

/**
 * One advised method per transaction attribute combination the
 * scenarios use. Each runs the body it is given, so a scenario composes
 * them. The Go side runs the same body under tx.Run with the same
 * attributes, which is what a generated proxy does.
 */
@Service
public class TxService {

    /** A transactional body. */
    @FunctionalInterface
    public interface Body<T> {
        T run() throws Throwable;
    }

    /** A checked exception. */
    public static class CheckedProblem extends Exception {
        public CheckedProblem(String message) {
            super(message);
        }
    }

    /** A checked exception one level below CheckedProblem. */
    public static class SubCheckedProblem extends CheckedProblem {
        public SubCheckedProblem(String message) {
            super(message);
        }
    }

    /** An unchecked exception. */
    public static class AppRuntimeProblem extends RuntimeException {
        public AppRuntimeProblem(String message) {
            super(message);
        }
    }

    /** An unchecked exception one level below AppRuntimeProblem. */
    public static class SpecialProblem extends AppRuntimeProblem {
        public SpecialProblem(String message) {
            super(message);
        }
    }

    /** An Error. */
    public static class AppError extends Error {
        public AppError(String message) {
            super(message);
        }
    }

    @Transactional
    public <T> T required(Body<T> body) throws Throwable {
        return body.run();
    }

    @Transactional(propagation = Propagation.REQUIRES_NEW)
    public <T> T requiresNew(Body<T> body) throws Throwable {
        return body.run();
    }

    @Transactional(propagation = Propagation.SUPPORTS)
    public <T> T supports(Body<T> body) throws Throwable {
        return body.run();
    }

    @Transactional(propagation = Propagation.MANDATORY)
    public <T> T mandatory(Body<T> body) throws Throwable {
        return body.run();
    }

    @Transactional(propagation = Propagation.NOT_SUPPORTED)
    public <T> T notSupported(Body<T> body) throws Throwable {
        return body.run();
    }

    @Transactional(propagation = Propagation.NEVER)
    public <T> T never(Body<T> body) throws Throwable {
        return body.run();
    }

    @Transactional(propagation = Propagation.NESTED)
    public <T> T nested(Body<T> body) throws Throwable {
        return body.run();
    }

    @Transactional(readOnly = true)
    public <T> T readOnly(Body<T> body) throws Throwable {
        return body.run();
    }

    @Transactional(propagation = Propagation.REQUIRES_NEW, readOnly = true)
    public <T> T requiresNewReadOnly(Body<T> body) throws Throwable {
        return body.run();
    }

    @Transactional(propagation = Propagation.SUPPORTS, readOnly = true)
    public <T> T supportsReadOnly(Body<T> body) throws Throwable {
        return body.run();
    }

    @Transactional(isolation = Isolation.SERIALIZABLE)
    public <T> T serializable(Body<T> body) throws Throwable {
        return body.run();
    }

    @Transactional(isolation = Isolation.REPEATABLE_READ, readOnly = true)
    public <T> T repeatableReadReadOnly(Body<T> body) throws Throwable {
        return body.run();
    }

    @Transactional(isolation = Isolation.READ_COMMITTED)
    public <T> T readCommitted(Body<T> body) throws Throwable {
        return body.run();
    }

    @Transactional(isolation = Isolation.READ_UNCOMMITTED)
    public <T> T readUncommitted(Body<T> body) throws Throwable {
        return body.run();
    }

    @Transactional(rollbackFor = CheckedProblem.class)
    public <T> T rollbackForChecked(Body<T> body) throws Throwable {
        return body.run();
    }

    @Transactional(noRollbackFor = AppRuntimeProblem.class)
    public <T> T noRollbackForRuntime(Body<T> body) throws Throwable {
        return body.run();
    }

    @Transactional(rollbackFor = Exception.class, noRollbackFor = SubCheckedProblem.class)
    public <T> T rollbackForExceptionExceptSub(Body<T> body) throws Throwable {
        return body.run();
    }

    @Transactional(rollbackForClassName = "CheckedProblem")
    public <T> T rollbackForPattern(Body<T> body) throws Throwable {
        return body.run();
    }

    @Transactional(noRollbackForClassName = "SpecialProblem")
    public <T> T noRollbackForPattern(Body<T> body) throws Throwable {
        return body.run();
    }

    @Transactional(timeout = 1)
    public <T> T timeoutOneSecond(Body<T> body) throws Throwable {
        return body.run();
    }

    /** No transaction attribute: called through the proxy but not advised. */
    public <T> T plain(Body<T> body) throws Throwable {
        return body.run();
    }
}
