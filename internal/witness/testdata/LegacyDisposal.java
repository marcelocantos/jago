// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package jago.witness;

import java.util.ArrayList;
import java.util.Collections;
import java.util.List;
import javax.annotation.PostConstruct;
import javax.annotation.PreDestroy;
import org.springframework.beans.factory.DisposableBean;
import org.springframework.beans.factory.annotation.InitDestroyAnnotationBeanPostProcessor;
import org.springframework.beans.factory.support.DefaultListableBeanFactory;
import org.springframework.beans.factory.support.RootBeanDefinition;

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

    public static void main(String[] args) {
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
        factory.destroySingletons();
        Collections.sort(calls);
        out.append(",\"calls\":");
        Json.write(out, calls);
        System.out.println(out.append('}'));
    }
}
