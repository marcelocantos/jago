// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jago.cut;

import java.lang.reflect.InvocationHandler;
import java.lang.reflect.InvocationTargetException;
import java.lang.reflect.Method;
import java.lang.reflect.Proxy;
import java.util.Arrays;
import java.util.LinkedHashMap;
import java.util.Map;
import java.util.Set;
import java.util.TreeSet;
import java.util.concurrent.ConcurrentHashMap;

import io.temporal.spring.boot.ActivityImpl;
import io.temporal.spring.boot.autoconfigure.template.WorkersTemplate;
import org.springframework.aop.support.AopUtils;
import org.springframework.beans.BeansException;
import org.springframework.beans.factory.config.BeanPostProcessor;
import org.springframework.beans.factory.config.ConfigurableListableBeanFactory;
import org.springframework.context.ApplicationContextInitializer;
import org.springframework.context.ConfigurableApplicationContext;
import org.springframework.context.event.ContextRefreshedEvent;

/**
 * The Java side of a hybrid deployment's Temporal cut
 * (docs/design/temporal.md, "Hybrid deployment"): an {@code @ActivityImpl}
 * bean whose activities the Go binary runs is registered on no task queue
 * in the Java service. jago converts an activity only when every type on
 * its task queues converts, so those queues get no Java worker
 * registration at all, and a Temporal worker with nothing registered
 * never polls: the binary's worker is the queue's only one.
 *
 * <p>Registered through META-INF/spring.factories; enabled by the system
 * property {@code jago.cut.temporal-activities}, the bean classes'
 * binary names separated by semicolons. The starter's WorkersTemplate
 * discovers activity beans through its bean factory
 * ({@code getBeansWithAnnotation(ActivityImpl.class)}); this cut gives it
 * a view of the factory without the named beans. The beans themselves
 * stay in the context for anything else that uses them. A named class
 * that never shows up as an activity bean, or one registered by
 * explicit {@code spring.temporal.workers} configuration, stops the
 * service at startup: the Go binary and the Java service disagree about
 * the application.
 */
public final class TemporalCut implements ApplicationContextInitializer<ConfigurableApplicationContext> {
    public static final String PROPERTY = "jago.cut.temporal-activities";

    @Override
    public void initialize(ConfigurableApplicationContext ctx) {
        String spec = System.getProperty(PROPERTY, "");
        if (spec.isBlank()) {
            return;
        }
        Set<String> converted = new TreeSet<>(Arrays.asList(spec.split(";")));
        Set<String> seen = ConcurrentHashMap.newKeySet();
        ConfigurableListableBeanFactory factory = ctx.getBeanFactory();
        factory.addBeanPostProcessor(new BeanPostProcessor() {
            @Override
            public Object postProcessBeforeInitialization(Object bean, String name) throws BeansException {
                // After the Aware callbacks, before the template is used.
                if (bean instanceof WorkersTemplate template) {
                    template.setBeanFactory(view(factory, converted, seen));
                }
                return bean;
            }
        });
        ctx.addApplicationListener(event -> {
            if (event instanceof ContextRefreshedEvent && event.getSource() == ctx) {
                Set<String> missing = new TreeSet<>(converted);
                missing.removeAll(seen);
                if (!missing.isEmpty()) {
                    throw new IllegalStateException("jago: the Go binary runs Temporal activities of beans the Java service does not register: " + missing);
                }
            }
        });
    }

    /** The factory, as the starter's WorkersTemplate sees it. */
    static ConfigurableListableBeanFactory view(ConfigurableListableBeanFactory factory, Set<String> converted, Set<String> seen) {
        InvocationHandler h = (proxy, method, args) -> {
            Object result;
            try {
                result = method.invoke(factory, args);
            } catch (InvocationTargetException e) {
                throw e.getCause();
            }
            if (method.getName().equals("getBeansWithAnnotation") && args.length == 1 && args[0] == ActivityImpl.class) {
                Map<String, Object> kept = new LinkedHashMap<>();
                for (Map.Entry<String, Object> e : ((Map<String, Object>) result).entrySet()) {
                    String cls = AopUtils.getTargetClass(e.getValue()).getName();
                    if (converted.contains(cls)) {
                        seen.add(cls);
                        System.err.println("jago: Temporal activity bean " + e.getKey() + " (" + cls + ") runs in the Go binary; the Java service registers it on no task queue");
                        continue;
                    }
                    kept.put(e.getKey(), e.getValue());
                }
                return kept;
            }
            if (method.getName().equals("getBean") && result != null && converted.contains(AopUtils.getTargetClass(result).getName())) {
                throw new IllegalStateException("jago: spring.temporal.workers registers " + AopUtils.getTargetClass(result).getName()
                        + " explicitly, but the Go binary runs its activities");
            }
            return result;
        };
        return (ConfigurableListableBeanFactory) Proxy.newProxyInstance(TemporalCut.class.getClassLoader(),
                new Class<?>[] {ConfigurableListableBeanFactory.class}, h);
    }
}
