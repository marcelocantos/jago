// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package jago.witness;

import java.lang.invoke.MethodType;
import java.lang.reflect.Method;
import java.util.ArrayList;
import java.util.Collections;
import java.util.IdentityHashMap;
import java.util.TreeMap;
import org.springframework.aop.framework.AopProxyUtils;
import org.springframework.beans.factory.config.ConfigurableListableBeanFactory;
import org.springframework.scheduling.annotation.ScheduledAnnotationBeanPostProcessor;
import org.springframework.scheduling.config.ScheduledTask;
import org.springframework.scheduling.config.ScheduledTaskHolder;
import org.springframework.scheduling.config.ScheduledTaskRegistrar;
import org.springframework.scheduling.support.ScheduledMethodRunnable;
import org.springframework.util.ClassUtils;

// Read existing registrations at readiness. Never run a task, instantiate
// a lazy holder or call an application's implementation of getScheduledTasks.
final class Schedules {
    // An interval registration can be copied into another Task. Each
    // constructor can add a tracker. Only Spring's exact tracker is transparent.
    private static Runnable unwrap(Runnable task) throws ReflectiveOperationException {
        var seen = Collections.newSetFromMap(new IdentityHashMap<Runnable, Boolean>());
        while (true) {
            Class<?> type = task.getClass();
            if (!type.getName().equals("org.springframework.scheduling.config.Task$OutcomeTrackingRunnable")
                    || type.getEnclosingClass() != org.springframework.scheduling.config.Task.class
                    || type.getClassLoader() != org.springframework.scheduling.config.Task.class.getClassLoader()) {
                return task;
            }
            if (!seen.add(task)) throw new IllegalStateException("cycle in scheduled task");
            var delegate = type.getDeclaredField("runnable");
            delegate.setAccessible(true);
            task = (Runnable) delegate.get(task);
        }
    }

    static void write(StringBuilder out, ConfigurableListableBeanFactory factory) {
        var holders = new ArrayList<String>();
        var problems = new ArrayList<String>();
        var tasks = new ArrayList<String>();
        var seen = Collections.newSetFromMap(new IdentityHashMap<ScheduledTask, Boolean>());
        var names = factory.getSingletonNames();
        java.util.Arrays.sort(names);
        for (String name : names) {
            try {
                if (!(factory.getSingleton(name) instanceof ScheduledTaskHolder holder)) continue;
                holders.add(name);
                if (holder.getClass() != ScheduledAnnotationBeanPostProcessor.class
                        && holder.getClass() != ScheduledTaskRegistrar.class) {
                    problems.add(name + ": unsupported scheduled task holder");
                    continue;
                }
                for (ScheduledTask handle : holder.getScheduledTasks()) {
                    if (!seen.add(handle)) continue;
                    try {
                        Runnable runnable = unwrap(handle.getTask().getRunnable());
                        var row = new TreeMap<String, String>();
                        row.put("holder", name);
                        Class<?> type = runnable.getClass();
                        if (type != ScheduledMethodRunnable.class) {
                            // An application callback is a registration in its
                            // own right. Never infer its callee from its fields.
                            if (runnable instanceof ScheduledMethodRunnable) {
                                problems.add(name + ": unsupported scheduled method subclass");
                                continue;
                            }
                            if (type.isAnonymousClass()) {
                                row.put("kind", "anonymous-runnable");
                            } else if (type.isHidden() && type.isSynthetic()) {
                                row.put("kind", "synthetic-runnable");
                            } else {
                                problems.add(name + ": opaque scheduled runnable");
                                continue;
                            }
                            tasks.add(Json.write(row));
                            continue;
                        }
                        var callback = (ScheduledMethodRunnable) runnable;
                        Method method = callback.getMethod();
                        Class<?> host = AopProxyUtils.ultimateTargetClass(callback.getTarget());
                        row.put("class", ClassUtils.getUserClass(host).getName());
                        row.put("method", method.getName());
                        row.put("descriptor", MethodType.methodType(method.getReturnType(),
                                method.getParameterTypes()).toMethodDescriptorString());
                        tasks.add(Json.write(row));
                    } catch (ReflectiveOperationException | RuntimeException | LinkageError e) {
                        problems.add(name + ": scheduled task: " + e.getClass().getName());
                    }
                }
            } catch (RuntimeException | LinkageError e) {
                problems.add(name + ": scheduled holder: " + e.getClass().getName());
            }
        }
        // Different triggers may share a method. Sort without coalescing.
        Collections.sort(tasks);
        Collections.sort(problems);
        out.append("\"scheduled\":{\"holders\":");
        Json.write(out, holders);
        out.append(",\"tasks\":[").append(String.join(",", tasks)).append("],\"problems\":");
        Json.write(out, problems);
        out.append('}');
    }
}
