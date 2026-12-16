// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package jago.witness;

import java.util.ArrayList;
import java.util.Collections;
import java.util.List;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.TimeUnit;
import javax.annotation.PostConstruct;
import javax.annotation.PreDestroy;
import org.springframework.beans.factory.DisposableBean;
import org.springframework.beans.factory.annotation.InitDestroyAnnotationBeanPostProcessor;
import org.springframework.beans.factory.support.DefaultListableBeanFactory;
import org.springframework.beans.factory.support.RootBeanDefinition;
import org.springframework.scheduling.config.ScheduledTaskRegistrar;
import org.springframework.scheduling.support.ScheduledMethodRunnable;

public class LegacyDisposal {
    private static final List<String> calls = new ArrayList<>();

    public static class Both implements DisposableBean {
        @PostConstruct private void begin() { calls.add("init.begin"); }
        @PreDestroy private void finish() { calls.add("destroy.finish"); }
        public void destroy() { calls.add("destroy"); }
        public void stop() { calls.add("stop"); }
    }

    public static class Inferred implements AutoCloseable {
        public void close() { calls.add("close"); }
    }

    private final CountDownLatch called = new CountDownLatch(1);
    private final CountDownLatch reference = new CountDownLatch(1);
    private final CountDownLatch anonymous = new CountDownLatch(1);
    public void tick() { called.countDown(); }

    public static void main(String[] args) throws Exception {
        var factory = new DefaultListableBeanFactory();
        var annotations = new InitDestroyAnnotationBeanPostProcessor();
        annotations.setInitAnnotationType(PostConstruct.class);
        annotations.setDestroyAnnotationType(PreDestroy.class);
        factory.addBeanPostProcessor(annotations);
        var both = new RootBeanDefinition(Both.class);
        both.setDestroyMethodName("stop");
        factory.registerBeanDefinition("both", both);
        var inferred = new RootBeanDefinition(Inferred.class);
        inferred.setDestroyMethodName("(inferred)");
        factory.registerBeanDefinition("inferred", inferred);
        factory.preInstantiateSingletons();
        StringBuilder out = new StringBuilder("{");
        Lifecycle.write(out, factory);
        var registrar = new ScheduledTaskRegistrar();
        try {
            var target = new LegacyDisposal();
            registrar.addFixedDelayTask(new ScheduledMethodRunnable(target, "tick"), TimeUnit.DAYS.toMillis(1));
            registrar.addFixedDelayTask(target.reference::countDown, TimeUnit.DAYS.toMillis(1));
            registrar.addFixedRateTask(new Runnable() {
                public void run() { target.anonymous.countDown(); }
            }, TimeUnit.DAYS.toMillis(1));
            factory.registerSingleton("registrar", registrar);
            registrar.afterPropertiesSet();
            if (!target.called.await(30, TimeUnit.SECONDS)
                    || !target.reference.await(30, TimeUnit.SECONDS)
                    || !target.anonymous.await(30, TimeUnit.SECONDS)) {
                throw new AssertionError("no scheduled dispatch");
            }
            Schedules.write(out.append(','), factory);
        } finally {
            registrar.destroy();
            factory.destroySingletons();
        }
        Collections.sort(calls);
        out.append(",\"calls\":");
        Json.write(out, calls);
        System.out.println(out.append('}'));
    }
}
