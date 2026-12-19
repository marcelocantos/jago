// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jago.cut;

import java.lang.reflect.Method;
import java.util.Arrays;
import java.util.Set;
import java.util.TreeSet;
import java.util.concurrent.ConcurrentHashMap;
import java.util.stream.Collectors;

import org.springframework.beans.factory.support.BeanDefinitionRegistry;
import org.springframework.beans.factory.support.RootBeanDefinition;
import org.springframework.context.ApplicationContextInitializer;
import org.springframework.context.ConfigurableApplicationContext;
import org.springframework.kafka.config.KafkaListenerContainerFactory;
import org.springframework.kafka.config.KafkaListenerEndpoint;
import org.springframework.kafka.config.KafkaListenerEndpointRegistry;
import org.springframework.kafka.config.MethodKafkaListenerEndpoint;

/**
 * The Java side of a hybrid deployment's Kafka cut (docs/design/kafka.md,
 * "Hybrid deployment"): a {@code @KafkaListener} method the Go binary runs
 * gets no listener container in the Java service, so the two never share
 * its consumer group.
 *
 * <p>Registered through META-INF/spring.factories; enabled by the system
 * property {@code jago.cut.kafka-listeners}, the converted methods as
 * {@code class#name(parameter types)}, separated by semicolons. Before any
 * configuration class is read it registers the listener endpoint
 * registry under spring-kafka's own bean name, which
 * KafkaBootstrapConfiguration then leaves alone (it registers its own only
 * when the name is free). Every other listener registers as usual. A
 * named method that never registers stops the service at startup: the Go
 * binary and the Java service disagree about the application.
 */
public final class KafkaCut implements ApplicationContextInitializer<ConfigurableApplicationContext> {
    public static final String PROPERTY = "jago.cut.kafka-listeners";
    static final String REGISTRY = "org.springframework.kafka.config.internalKafkaListenerEndpointRegistry";

    @Override
    public void initialize(ConfigurableApplicationContext ctx) {
        String spec = System.getProperty(PROPERTY, "");
        if (spec.isBlank()) {
            return;
        }
        Set<String> converted = new TreeSet<>(Arrays.asList(spec.split(";")));
        if (!(ctx instanceof BeanDefinitionRegistry registry)) {
            throw new IllegalStateException("jago: cannot cut Kafka listeners " + converted + ": the context " + ctx.getClass().getName() + " is not a bean definition registry");
        }
        RootBeanDefinition def = new RootBeanDefinition(Registry.class);
        def.getConstructorArgumentValues().addGenericArgumentValue(converted);
        registry.registerBeanDefinition(REGISTRY, def);
    }

    /** The registry, without containers for the converted methods. */
    public static final class Registry extends KafkaListenerEndpointRegistry {
        private final Set<String> converted;
        private final Set<String> seen = ConcurrentHashMap.newKeySet();

        public Registry(Set<String> converted) {
            this.converted = converted;
        }

        @Override
        public void registerListenerContainer(KafkaListenerEndpoint endpoint, KafkaListenerContainerFactory<?> factory, boolean startImmediately) {
            if (endpoint instanceof MethodKafkaListenerEndpoint<?, ?> m && m.getMethod() != null) {
                String key = key(m.getMethod());
                if (converted.contains(key)) {
                    seen.add(key);
                    System.err.println("jago: Kafka listener " + key + " runs in the Go binary; the Java service starts no container for it");
                    return;
                }
            }
            super.registerListenerContainer(endpoint, factory, startImmediately);
        }

        @Override
        public void start() {
            Set<String> missing = new TreeSet<>(converted);
            missing.removeAll(seen);
            if (!missing.isEmpty()) {
                throw new IllegalStateException("jago: the Go binary runs Kafka listeners the Java service has no endpoint for: " + missing);
            }
            super.start();
        }
    }

    /** A method as the Go binary names it: class#name(parameter types). */
    static String key(Method m) {
        return m.getDeclaringClass().getName() + "#" + m.getName() + "("
                + Arrays.stream(m.getParameterTypes()).map(Class::getName).collect(Collectors.joining(",")) + ")";
    }
}
