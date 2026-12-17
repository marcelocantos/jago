// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jago.t29;

import jakarta.transaction.Transactional;
import jakarta.transaction.Transactional.TxType;

/**
 * Where a transaction annotation sits on a class hierarchy. Record
 * asks Spring's AnnotationTransactionAttributeSource (as Spring Boot
 * configures it: publicMethodsOnly=false) for the attribute of each
 * method here, and the generator's placement test (internal/build)
 * compiles this same file and asks the generator. Keep class and method
 * names fixed: recorded.json names them.
 */
public class Placement {

    /** JTA on the method only. */
    public static class JtaMethod {
        @Transactional(TxType.REQUIRES_NEW)
        public void m() {}

        public void plain() {}
    }

    /** JTA on the method, Spring read-only on the class: the method wins. */
    @org.springframework.transaction.annotation.Transactional(readOnly = true)
    public static class JtaMethodSpringClass {
        @Transactional(TxType.REQUIRES_NEW)
        public void m() {}

        public void plain() {}
    }

    /** Spring on the method, JTA on the class. */
    @Transactional(TxType.MANDATORY)
    public static class SpringMethodJtaClass {
        @org.springframework.transaction.annotation.Transactional(readOnly = true)
        public void m() {}

        public void plain() {}
    }

    /** Both annotations on one method. */
    public static class BothOnMethod {
        @Transactional(TxType.REQUIRES_NEW)
        @org.springframework.transaction.annotation.Transactional(readOnly = true)
        public void m() {}
    }

    /** Both annotations on the class. */
    @Transactional(TxType.REQUIRES_NEW)
    @org.springframework.transaction.annotation.Transactional(readOnly = true)
    public static class BothOnClass {
        public void m() {}
    }

    /** JTA on the class: every method, whatever its visibility. */
    @Transactional(TxType.SUPPORTS)
    public static class JtaClass {
        public void pub() {}

        protected void prot() {}

        void pkg() {}

        private void priv() {}
    }

    /** JTA on methods of each visibility. */
    public static class Visibility {
        @Transactional(TxType.REQUIRES_NEW)
        public void pub() {}

        @Transactional(TxType.REQUIRES_NEW)
        protected void prot() {}

        @Transactional(TxType.REQUIRES_NEW)
        void pkg() {}

        @Transactional(TxType.REQUIRES_NEW)
        private void priv() {}
    }

    /** Spring on methods of each visibility. */
    public static class SpringVisibility {
        @org.springframework.transaction.annotation.Transactional
        public void pub() {}

        @org.springframework.transaction.annotation.Transactional
        protected void prot() {}

        @org.springframework.transaction.annotation.Transactional
        void pkg() {}

        @org.springframework.transaction.annotation.Transactional
        private void priv() {}
    }

    public interface JtaInterface {
        @Transactional(TxType.REQUIRES_NEW)
        void m();
    }

    /** JTA only on the interface's method. */
    public static class JtaInterfaceImpl implements JtaInterface {
        public void m() {}
    }

    public interface SpringInterface {
        @org.springframework.transaction.annotation.Transactional(readOnly = true)
        void m();
    }

    /** Spring only on the interface's method. */
    public static class SpringInterfaceImpl implements SpringInterface {
        public void m() {}
    }

    @Transactional(TxType.NEVER)
    public interface JtaOnInterfaceType {
        void m();
    }

    /** JTA on the interface type. */
    public static class JtaOnInterfaceTypeImpl implements JtaOnInterfaceType {
        public void m() {}
    }

    public static class JtaSuper {
        @Transactional(TxType.REQUIRES_NEW)
        public void m() {}

        @Transactional(TxType.REQUIRES_NEW)
        public void inherited() {}
    }

    /** Overrides JtaSuper.m without an annotation; inherits inherited(). */
    public static class JtaSub extends JtaSuper {
        @Override
        public void m() {}
    }

    public static class SpringSuper {
        @org.springframework.transaction.annotation.Transactional(readOnly = true)
        public void m() {}
    }

    /** Overrides SpringSuper.m without an annotation. */
    public static class SpringSub extends SpringSuper {
        @Override
        public void m() {}
    }

    @Transactional(TxType.NEVER)
    public static class JtaClassSuper {
        public void a() {}
    }

    /** Subclass of a class that carries JTA at class level. */
    public static class JtaClassSub extends JtaClassSuper {
        public void b() {}

        @Override
        public void a() {}
    }

    /** A non-default rollback rule on the class, JTA on the method. */
    @org.springframework.transaction.annotation.Transactional(rollbackFor = Exception.class)
    public static class RollbackRuleClass {
        @Transactional(dontRollbackOn = IllegalStateException.class)
        public void m() {}
    }

    @org.springframework.transaction.annotation.Transactional(readOnly = true)
    public interface SpringOnInterfaceType {
        void m();
    }

    /** Spring on the interface type. */
    public static class SpringOnInterfaceTypeImpl implements SpringOnInterfaceType {
        public void m() {}
    }

    @org.springframework.transaction.annotation.Transactional(readOnly = true)
    public static class SpringClassSuper {
        public void a() {}
    }

    /** Subclass of a class that carries Spring's annotation at class level. */
    public static class SpringClassSub extends SpringClassSuper {
        public void b() {}
    }

    /** The rollback rules and propagation values of jakarta.transaction.Transactional. */
    public static class Rules {
        @Transactional
        public void plain() {}

        @Transactional(rollbackOn = Exception.class)
        public void rollbackOnException() {}

        @Transactional(rollbackOn = java.io.IOException.class)
        public void rollbackOnIO() {}

        @Transactional(dontRollbackOn = RuntimeException.class)
        public void dontRollbackRuntime() {}

        @Transactional(dontRollbackOn = IllegalStateException.class)
        public void dontRollbackIllegalState() {}

        @Transactional(rollbackOn = Exception.class, dontRollbackOn = IllegalStateException.class)
        public void rollbackExceptionExceptIllegalState() {}

        @Transactional(rollbackOn = Exception.class, dontRollbackOn = Exception.class)
        public void rollbackAndDontOnException() {}

        @Transactional(rollbackOn = {java.io.IOException.class, Error.class}, dontRollbackOn = {java.io.FileNotFoundException.class, IllegalStateException.class})
        public void manyRules() {}

        @Transactional(value = TxType.REQUIRED)
        public void required() {}

        @Transactional(value = TxType.REQUIRES_NEW)
        public void requiresNew() {}

        @Transactional(value = TxType.MANDATORY)
        public void mandatory() {}

        @Transactional(value = TxType.SUPPORTS)
        public void supports() {}

        @Transactional(value = TxType.NOT_SUPPORTED)
        public void notSupported() {}

        @Transactional(value = TxType.NEVER)
        public void never() {}
    }
}
