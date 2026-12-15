// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jago.witness;

import java.lang.ref.WeakReference;
import java.lang.reflect.Field;
import java.lang.reflect.Method;
import java.lang.reflect.Proxy;
import java.util.Collection;
import java.util.HashMap;
import java.util.List;
import java.util.Map;
import java.util.TreeMap;
import java.util.TreeSet;
import java.util.concurrent.ConcurrentHashMap;
import org.springframework.aop.framework.AopProxyUtils;
import org.springframework.aop.support.AopUtils;
import org.springframework.beans.factory.DisposableBean;
import org.springframework.beans.factory.InitializingBean;
import org.springframework.beans.factory.annotation.InitDestroyAnnotationBeanPostProcessor;
import org.springframework.beans.factory.config.BeanPostProcessor;
import org.springframework.beans.factory.config.ConfigurableListableBeanFactory;
import org.springframework.beans.factory.support.AbstractBeanFactory;
import org.springframework.beans.factory.support.RootBeanDefinition;
import org.springframework.util.ClassUtils;

/**
 * Container state at ApplicationReadyEvent. These are registrations,
 * not a trace of invocations. Never ask the context to create a bean.
 */
final class Lifecycle {
    private final Map<String, Map<String, String>> rows = new TreeMap<>();
    private final TreeSet<String> problems = new TreeSet<>();

    // Installed before autodetected post-processors. The observation is
    // local to one factory, makes no bean lookups and retains no targets.
    // A FactoryBean product can receive after without before, so it must
    // never supply a new observation by itself.
    static final class InitTrace implements BeanPostProcessor {
        private enum State { BEFORE, PAIRED, CHANGED }
        private record Observation(WeakReference<Object> ref, State state) {}
        private final Map<String, Observation> observations = new ConcurrentHashMap<>();

        @Override
        public Object postProcessBeforeInitialization(Object bean, String name) {
            observations.put(name, new Observation(new WeakReference<>(bean), State.BEFORE));
            return bean;
        }

        @Override
        public Object postProcessAfterInitialization(Object bean, String name) {
            observations.computeIfPresent(name, (key, seen) -> {
                if (seen.state() != State.BEFORE) return seen;
                return new Observation(seen.ref(), seen.ref().get() == bean ? State.PAIRED : State.CHANGED);
            });
            return bean;
        }

        String origin(String name, Object exposed, Class<?> host, boolean registeredClass) {
            Observation seen = observations.get(name);
            if (seen == null) return "missing-init-observation";
            if (seen.state() == State.CHANGED) return "init-identity-changed";
            if (seen.state() != State.PAIRED) return "incomplete-init-observation";
            Object initialized = seen.ref().get();
            if (initialized == null) return "cleared-init-observation";
            if (!AopUtils.isAopProxy(exposed)) {
                if (initialized != exposed) return "exposed-identity-changed";
                if (host == exposed.getClass() && !Proxy.isProxyClass(host)
                        && (ClassUtils.getUserClass(host) == host || registeredClass)) {
                    return "observed-singleton";
                }
                return "proxy-target";
            }
            Object target = AopProxyUtils.getSingletonTarget(exposed);
            if (target == initialized && target.getClass() == host
                    && !AopUtils.isAopProxy(target) && !Proxy.isProxyClass(host)
                    && ClassUtils.getUserClass(host) == host) return "observed-target";
            return "proxy-target";
        }
    }

    static void write(StringBuilder out, ConfigurableListableBeanFactory factory) {
        Lifecycle state = new Lifecycle();
        state.collect(factory);
        out.append("\"lifecycle\":{\"callbacks\":");
        Json.write(out, state.rows.values());
        out.append(",\"problems\":");
        Json.write(out, state.problems);
        out.append('}');
    }

    private void add(String bean, Class<?> host, String phase, String method, String source) {
        add(bean, host, phase, method, source, null, null);
    }

    private void add(String bean, Class<?> host, String phase, String method, String source,
                     String initOrigin, String annotation) {
        Map<String, String> row = new TreeMap<>();
        row.put("bean", bean);
        row.put("class", ClassUtils.getUserClass(host).getName());
        row.put("phase", phase);
        row.put("method", method);
        row.put("source", source);
        if (initOrigin != null) row.put("init_origin", initOrigin);
        if (annotation != null) row.put("annotation", annotation);
        StringBuilder key = new StringBuilder();
        Json.write(key, row);
        rows.put(key.toString(), row);
    }

    // Checked methods are retained without the annotation that selected
    // them. Require exactly one annotation enabled by this processor.
    private static String annotation(Object processor, String phase, Method method) throws ReflectiveOperationException {
        Collection<?> enabled;
        try {
            enabled = (Collection<?>) field(processor, phase + "AnnotationTypes");
        } catch (NoSuchFieldException olderSpring) {
            Object type = field(processor, phase + "AnnotationType");
            if (type == null) return null;
            enabled = List.of(type);
        }
        String role = null;
        for (var a : method.getDeclaredAnnotations()) {
            if (!enabled.contains(a.annotationType())) continue;
            if (role != null) return null;
            role = a.annotationType().getName();
        }
        return role;
    }

    // The disposal adapters and checked annotation methods are the
    // container's decisions. Scanning methods by name here would just
    // reproduce the static sweep's guesses. Record incompatible layouts.
    private static Object field(Object obj, String name) throws ReflectiveOperationException {
        for (Class<?> type = obj.getClass(); type != null; type = type.getSuperclass()) {
            try {
                Field f = type.getDeclaredField(name);
                f.setAccessible(true);
                return f.get(obj);
            } catch (NoSuchFieldException ignored) {
                // Continue up the hierarchy.
            }
        }
        throw new NoSuchFieldException(obj.getClass().getName() + "." + name);
    }

    // A private @PostConstruct may be registered as ClassName.method.
    // Ask the same package-private predicate Spring uses when deciding
    // whether to invoke a second, explicitly named initialization hook.
    private static boolean managed(RootBeanDefinition bd, String method) throws ReflectiveOperationException {
        try {
            Method check = RootBeanDefinition.class.getDeclaredMethod("hasAnyExternallyManagedInitMethod", String.class);
            check.setAccessible(true);
            return (boolean) check.invoke(bd, method);
        } catch (NoSuchMethodException olderSpring) {
            return bd.isExternallyManagedInitMethod(method);
        }
    }

    private void collect(ConfigurableListableBeanFactory factory) {
        if (!(factory instanceof AbstractBeanFactory bf)) {
            problems.add("unsupported factory " + factory.getClass().getName());
            return;
        }
        InitTrace trace = null;
        for (Object processor : bf.getBeanPostProcessors()) {
            if (processor instanceof InitTrace observer) trace = observer;
        }
        Map<Class<?>, String> annotationOrigins = new HashMap<>();
        for (String name : factory.getBeanDefinitionNames()) {
            try {
                Object bean = bf.getSingleton(name);
                if (bean == null) continue;
                RootBeanDefinition bd = (RootBeanDefinition) bf.getMergedBeanDefinition(name);
                // Identical proxies can be returned from the factory or
                // installed after init. At readiness we cannot recover
                // which object Spring initialized from the target alone.
                Class<?> host = AopProxyUtils.ultimateTargetClass(bean);
                // A configuration subclass can itself be the class the
                // container registered and initialized. Require its exact
                // definition, as well as identity with the exposed class.
                boolean registeredClass = bd.getFactoryMethodName() == null
                        && bd.hasBeanClass() && bd.getBeanClass() == host;
                String origin = trace == null ? "missing-init-observer"
                        : trace.origin(name, bean, host, registeredClass);
                // Class-scoped annotation metadata cannot select among
                // multiple beans. Never borrow another instance's proof.
                annotationOrigins.merge(host, origin, (a, b) -> "ambiguous-init-observation");
                boolean initializing = InitializingBean.class.isAssignableFrom(host);
                if (initializing && !managed(bd, "afterPropertiesSet")) {
                    add(name, host, "init", "afterPropertiesSet", "interface", origin, null);
                } else if (!initializing && bean instanceof InitializingBean) {
                    // An introduction on the wrapper says nothing about
                    // the target's contract at initialization time.
                    add(name, host, "init", "afterPropertiesSet", "interface", "wrapper-interface", null);
                }
                String[] names;
                try {
                    names = (String[]) RootBeanDefinition.class.getMethod("getInitMethodNames").invoke(bd);
                } catch (NoSuchMethodException olderSpring) {
                    names = new String[]{bd.getInitMethodName()};
                }
                if (names == null) continue;
                for (String method : names) {
                    if (method == null || method.isEmpty() || managed(bd, method)) continue;
                    if (initializing && method.equals("afterPropertiesSet")) continue;
                    add(name, host, "init", method, "definition", origin, null);
                }
            } catch (ReflectiveOperationException | RuntimeException | LinkageError e) {
                problems.add("init " + name + ": " + e);
            }
        }
        for (Object processor : bf.getBeanPostProcessors()) {
            if (!(processor instanceof InitDestroyAnnotationBeanPostProcessor)) continue;
            try {
                Map<?, ?> cache = (Map<?, ?>) field(processor, "lifecycleMetadataCache");
                for (var entry : cache.entrySet()) {
                    for (String phase : List.of("init", "destroy")) {
                        String key = phase.equals("init") ? "checkedInitMethods" : "checkedDestroyMethods";
                        var checked = (Collection<?>) field(entry.getValue(), key);
                        if (checked == null) continue;
                        for (Object item : checked) {
                            Method method = (Method) field(item, "method");
                            // Spring keeps this metadata per class, not per bean.
                            Class<?> host = (Class<?>) entry.getKey();
                            String origin = phase.equals("init")
                                    ? annotationOrigins.getOrDefault(host, "missing-init-observation") : null;
                            add("", host, phase, method.getName(), "annotation",
                                    origin, annotation(processor, phase, method));
                        }
                    }
                }
            } catch (ReflectiveOperationException | RuntimeException | LinkageError e) {
                problems.add("annotations " + processor.getClass().getName() + ": " + e);
            }
        }
        try {
            Map<?, ?> adapters = (Map<?, ?>) field(bf, "disposableBeans");
            for (var entry : adapters.entrySet()) {
                String name = (String) entry.getKey();
                try {
                    disposal(name, entry.getValue());
                } catch (ReflectiveOperationException | RuntimeException | LinkageError e) {
                    problems.add("disposal " + name + ": " + e);
                }
            }
        } catch (ReflectiveOperationException | RuntimeException | LinkageError e) {
            problems.add("disposal: " + e);
        }
    }

    private void disposal(String name, Object adapter) throws ReflectiveOperationException {
        if (!adapter.getClass().getName().equals("org.springframework.beans.factory.support.DisposableBeanAdapter")) {
            if (adapter instanceof DisposableBean) {
                add(name, adapter.getClass(), "destroy", "destroy", "interface");
            } else {
                problems.add("unsupported disposal entry " + name + " of type " + adapter.getClass().getName());
            }
            return;
        }
        Class<?> host = field(adapter, "bean").getClass();
        if ((boolean) field(adapter, "invokeDisposableBean")) add(name, host, "destroy", "destroy", "interface");
        String[] names;
        try {
            names = (String[]) field(adapter, "destroyMethodNames");
        } catch (NoSuchFieldException spring5) {
            String method = (String) field(adapter, "destroyMethodName");
            try {
                if ((boolean) field(adapter, "invokeAutoCloseable")) method = "close";
            } catch (NoSuchFieldException spring51) {
                // close is included in the single destroyMethodName.
            }
            if (method != null) add(name, host, "destroy", method, "adapter");
            return;
        }
        if ((boolean) field(adapter, "invokeAutoCloseable")) add(name, host, "destroy", "close", "adapter");
        if (names != null) {
            for (String method : names) add(name, host, "destroy", method, "adapter");
        }
    }
}
