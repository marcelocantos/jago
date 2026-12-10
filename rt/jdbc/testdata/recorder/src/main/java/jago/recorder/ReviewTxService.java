// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
//
// Scenarios written by the independent reviewer of these packs (round 1,
// docs/reviews/rt-jdbc), brought into the recorder unchanged so that their
// fixtures are recorded by it from real Spring like every other.

package jago.recorder;

import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Isolation;
import org.springframework.transaction.annotation.Propagation;
import org.springframework.transaction.annotation.Transactional;

import jago.recorder.TxService.AppRuntimeProblem;
import jago.recorder.TxService.Body;
import jago.recorder.TxService.CheckedProblem;
import jago.recorder.TxService.SpecialProblem;
import jago.recorder.TxService.SubCheckedProblem;

/** Additional transactional methods for independent review scenarios. */
@Service
public class ReviewTxService {

    @Transactional(rollbackFor = AppRuntimeProblem.class, noRollbackFor = SpecialProblem.class)
    public <T> T rollbackForRuntimeExceptSpecial(Body<T> body) throws Throwable {
        return body.run();
    }

    @Transactional(noRollbackFor = Exception.class, rollbackFor = SubCheckedProblem.class)
    public <T> T noRollbackForExceptionExceptSub(Body<T> body) throws Throwable {
        return body.run();
    }

    @Transactional(rollbackFor = CheckedProblem.class, noRollbackFor = CheckedProblem.class)
    public <T> T tieSameChecked(Body<T> body) throws Throwable {
        return body.run();
    }

    @Transactional(rollbackFor = AppRuntimeProblem.class, noRollbackFor = AppRuntimeProblem.class)
    public <T> T tieSameRuntime(Body<T> body) throws Throwable {
        return body.run();
    }

    @Transactional(rollbackForClassName = "CheckedProblem", noRollbackForClassName = "SubCheckedProblem")
    public <T> T patternRollbackExceptSub(Body<T> body) throws Throwable {
        return body.run();
    }

    @Transactional(isolation = Isolation.SERIALIZABLE, readOnly = true)
    public <T> T serializableReadOnly(Body<T> body) throws Throwable {
        return body.run();
    }

    @Transactional(timeout = 5)
    public <T> T timeoutFiveSeconds(Body<T> body) throws Throwable {
        return body.run();
    }

    @Transactional(propagation = Propagation.NESTED, rollbackFor = CheckedProblem.class)
    public <T> T nestedRollbackForChecked(Body<T> body) throws Throwable {
        return body.run();
    }
}
