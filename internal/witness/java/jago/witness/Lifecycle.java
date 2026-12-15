// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jago.witness;

import java.lang.reflect.Field;
import java.lang.reflect.Method;
import java.util.Collection;
import java.util.List;
import java.util.Map;
import java.util.TreeMap;
import java.util.TreeSet;
import org.springframework.aop.framework.AopProxyUtils;
import org.springframework.beans.factory.DisposableBean;
import org.springframework.beans.factory.InitializingBean;
import org.springframework.beans.factory.annotation.InitDestroyAnnotationBeanPostProcessor;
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
        Map<String, String> row = new TreeMap<>();
        row.put("bean", bean);
        row.put("class", ClassUtils.getUserClass(host).getName());
        row.put("phase", phase);
        row.put("method", method);
        row.put("source", source);
        StringBuilder key = new StringBuilder();
        Json.write(key, row);
        rows.put(key.toString(), row);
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
        for (String name : factory.getBeanDefinitionNames()) {
            try {
                Object bean = bf.getSingleton(name);
                if (bean == null) continue;
                RootBeanDefinition bd = (RootBeanDefinition) bf.getMergedBeanDefinition(name);
                // getSingleton returns the exposed object. A JDK proxy
                // need not expose the target's initialization interfaces.
                Class<?> host = AopProxyUtils.ultimateTargetClass(bean);
                boolean initializing = InitializingBean.class.isAssignableFrom(host);
                if (initializing && !managed(bd, "afterPropertiesSet")) {
                    add(name, host, "init", "afterPropertiesSet", "interface");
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
                    add(name, host, "init", method, "definition");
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
                            add("", (Class<?>) entry.getKey(), phase, method.getName(), "annotation");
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
                Object adapter = entry.getValue();
                String name = (String) entry.getKey();
                if (!adapter.getClass().getName().equals("org.springframework.beans.factory.support.DisposableBeanAdapter")) {
                    if (adapter instanceof DisposableBean) {
                        add(name, adapter.getClass(), "destroy", "destroy", "interface");
                    } else {
                        problems.add("unsupported disposal entry " + name + " of type " + adapter.getClass().getName());
                    }
                    continue;
                }
                Class<?> host = field(adapter, "bean").getClass();
                if ((boolean) field(adapter, "invokeDisposableBean")) add(name, host, "destroy", "destroy", "interface");
                if ((boolean) field(adapter, "invokeAutoCloseable")) add(name, host, "destroy", "close", "adapter");
                String[] names = (String[]) field(adapter, "destroyMethodNames");
                if (names != null) {
                    for (String method : names) add(name, host, "destroy", method, "adapter");
                }
            }
        } catch (ReflectiveOperationException | RuntimeException | LinkageError e) {
            problems.add("disposal: " + e);
        }
    }
}
