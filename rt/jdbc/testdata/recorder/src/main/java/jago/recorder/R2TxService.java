package jago.recorder;

import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Isolation;
import org.springframework.transaction.annotation.Propagation;
import org.springframework.transaction.annotation.Transactional;

/**
 * The advised methods of the round 2 review's transaction scenarios
 * (docs/reviews/rt-jdbc-round2/java/R2TxService.java), copied unchanged.
 */
@Service
public class R2TxService {

    public static class SubSubCheckedProblem extends TxService.SubCheckedProblem {
        public SubSubCheckedProblem(String message) {
            super(message);
        }
    }

    @Transactional(propagation = Propagation.REQUIRES_NEW, timeout = 3)
    public <T> T requiresNewTimeout3(TxService.Body<T> body) throws Throwable {
        return body.run();
    }

    @Transactional(propagation = Propagation.REQUIRES_NEW, isolation = Isolation.REPEATABLE_READ)
    public <T> T requiresNewRepeatableRead(TxService.Body<T> body) throws Throwable {
        return body.run();
    }

    @Transactional(propagation = Propagation.REQUIRES_NEW, isolation = Isolation.READ_UNCOMMITTED)
    public <T> T requiresNewReadUncommitted(TxService.Body<T> body) throws Throwable {
        return body.run();
    }

    @Transactional(isolation = Isolation.REPEATABLE_READ)
    public <T> T repeatableRead(TxService.Body<T> body) throws Throwable {
        return body.run();
    }

    @Transactional(
        rollbackFor = {TxService.CheckedProblem.class, SubSubCheckedProblem.class},
        noRollbackFor = {TxService.SubCheckedProblem.class}
    )
    public <T> T multiLevelCheckedRules(TxService.Body<T> body) throws Throwable {
        return body.run();
    }

    @Transactional(noRollbackFor = Error.class)
    public <T> T noRollbackForError(TxService.Body<T> body) throws Throwable {
        return body.run();
    }

    @Transactional(rollbackForClassName = "jago.recorder.TxService$Checked")
    public <T> T rollbackForPackageSubstring(TxService.Body<T> body) throws Throwable {
        return body.run();
    }
}
