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
                        Runnable runnable = handle.getTask().getRunnable();
                        // Spring 6.2+ puts this private wrapper between Task
                        // and its callback. Only unwrap that exact layout.
                        Class<?> type = runnable.getClass();
                        if (type.getName().equals("org.springframework.scheduling.config.Task$OutcomeTrackingRunnable")
                                && type.getEnclosingClass() == org.springframework.scheduling.config.Task.class) {
                            var delegate = type.getDeclaredField("runnable");
                            delegate.setAccessible(true);
                            runnable = (Runnable) delegate.get(runnable);
                        }
                        if (runnable.getClass() != ScheduledMethodRunnable.class) {
                            problems.add(name + ": opaque scheduled runnable");
                            continue;
                        }
                        var callback = (ScheduledMethodRunnable) runnable;
                        Method method = callback.getMethod();
                        Class<?> host = AopProxyUtils.ultimateTargetClass(callback.getTarget());
                        var row = new TreeMap<String, String>();
                        row.put("holder", name);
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
