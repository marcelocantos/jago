// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// ExpressionRecorder runs Spring Boot's own OnExpressionCondition over
// each case read from standard input and prints its outcome, so the Go
// evaluation (rt/wiring/expression.go) is compared with the JVM's.
//
// Input, one case per line: name TAB expression TAB properties, the
// properties as key=value pairs joined by ";" ("-" for none).
// Output, one line per case: name TAB "true", "false" or
// "error <exception class>".
//
// Run as a single-file program on a class path holding spring-core,
// spring-beans, spring-context, spring-expression, spring-boot and
// spring-boot-autoconfigure.

import java.io.BufferedReader;
import java.io.InputStreamReader;
import java.lang.reflect.Constructor;
import java.lang.reflect.Method;
import java.util.HashMap;
import java.util.List;
import java.util.Map;

import org.springframework.beans.factory.support.DefaultListableBeanFactory;
import org.springframework.boot.autoconfigure.condition.ConditionalOnExpression;
import org.springframework.context.annotation.ConditionContext;
import org.springframework.core.annotation.MergedAnnotation;
import org.springframework.core.annotation.MergedAnnotations;
import org.springframework.core.env.MapPropertySource;
import org.springframework.core.env.StandardEnvironment;
import org.springframework.core.io.DefaultResourceLoader;
import org.springframework.core.type.AnnotatedTypeMetadata;

public class ExpressionRecorder {
    public static void main(String[] args) throws Exception {
        Class<?> cls = Class.forName("org.springframework.boot.autoconfigure.condition.OnExpressionCondition");
        Constructor<?> ctor = cls.getDeclaredConstructor();
        ctor.setAccessible(true);
        Object condition = ctor.newInstance();
        Method outcome = cls.getMethod("getMatchOutcome", ConditionContext.class, AnnotatedTypeMetadata.class);
        outcome.setAccessible(true);
        BufferedReader in = new BufferedReader(new InputStreamReader(System.in, "UTF-8"));
        for (String line; (line = in.readLine()) != null;) {
            if (line.isBlank()) {
                continue;
            }
            String[] f = line.split("\t", -1);
            Map<String, Object> props = new HashMap<>();
            if (!f[2].equals("-")) {
                for (String kv : f[2].split(";")) {
                    int eq = kv.indexOf('=');
                    props.put(kv.substring(0, eq), kv.substring(eq + 1));
                }
            }
            StandardEnvironment env = new StandardEnvironment();
            env.getPropertySources().addFirst(new MapPropertySource("case", props));
            DefaultListableBeanFactory bf = new DefaultListableBeanFactory();
            ConditionContext ctx = new ConditionContext() {
                public org.springframework.beans.factory.support.BeanDefinitionRegistry getRegistry() { return bf; }
                public org.springframework.beans.factory.config.ConfigurableListableBeanFactory getBeanFactory() { return bf; }
                public org.springframework.core.env.Environment getEnvironment() { return env; }
                public org.springframework.core.io.ResourceLoader getResourceLoader() { return new DefaultResourceLoader(); }
                public ClassLoader getClassLoader() { return ExpressionRecorder.class.getClassLoader(); }
            };
            MergedAnnotation<ConditionalOnExpression> a = MergedAnnotation.of(ConditionalOnExpression.class, Map.of("value", f[1]));
            AnnotatedTypeMetadata md = () -> MergedAnnotations.of(List.of(a));
            String result;
            try {
                Object o = outcome.invoke(condition, ctx, md);
                result = String.valueOf(((org.springframework.boot.autoconfigure.condition.ConditionOutcome) o).isMatch());
            } catch (java.lang.reflect.InvocationTargetException e) {
                result = "error " + e.getCause().getClass().getName();
            }
            System.out.println(f[0] + "\t" + result);
        }
    }
}
