// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jago.cut;

import java.util.Arrays;
import java.util.Set;
import java.util.TreeSet;
import java.util.concurrent.ConcurrentHashMap;
import java.util.function.BiConsumer;
import java.util.function.Consumer;

import io.temporal.common.WorkflowExecutionHistory;
import io.temporal.worker.Worker;
import io.temporal.worker.WorkerFactory;
import io.temporal.worker.WorkerFactoryOptions;
import io.temporal.worker.WorkerOptions;
import io.temporal.worker.WorkerPlugin;
import org.springframework.context.ApplicationContextInitializer;
import org.springframework.context.ConfigurableApplicationContext;

/**
 * The Java side of a hybrid deployment's Temporal cut
 * (docs/design/temporal.md, "Hybrid deployment"): a task queue the Go
 * binary serves gets no polling worker in the Java service. jago converts
 * a workflow or activity only when every type on its task queues converts
 * (🎯T39, 🎯T40), so the binary's worker is the queue's only one, and the
 * cut is the whole queue: whatever the starter registers on it,
 * workflows found by its class path scan and activity beans alike.
 *
 * <p>Registered through META-INF/spring.factories; enabled by the system
 * property {@code jago.cut.temporal-queues}, the queue names separated by
 * semicolons. It adds a {@link WorkerPlugin} singleton, which the
 * starter's root namespace passes to its WorkerFactory; the factory
 * starts each worker through its plugins, and this one does not start
 * the worker of a cut queue. The worker is still created, with its
 * registrations, and never polls. A cut queue for which the starter
 * creates no worker stops the service when the factory starts: the Go
 * binary and the Java service disagree about the application.
 */
public final class TemporalCut implements ApplicationContextInitializer<ConfigurableApplicationContext> {
    public static final String PROPERTY = "jago.cut.temporal-queues";

    @Override
    public void initialize(ConfigurableApplicationContext ctx) {
        String spec = System.getProperty(PROPERTY, "");
        if (spec.isBlank()) {
            return;
        }
        Set<String> cut = new TreeSet<>(Arrays.asList(spec.split(";")));
        ctx.getBeanFactory().registerSingleton("jagoTemporalCut", new Plugin(cut));
    }

    static final class Plugin implements WorkerPlugin {
        private final Set<String> cut;
        private final Set<String> seen = ConcurrentHashMap.newKeySet();

        Plugin(Set<String> cut) {
            this.cut = cut;
        }

        @Override
        public String getName() {
            return "jago.cut";
        }

        @Override
        public void configureWorkerFactory(WorkerFactoryOptions.Builder builder) {}

        @Override
        public void configureWorker(String taskQueue, WorkerOptions.Builder builder) {}

        @Override
        public void initializeWorker(String taskQueue, Worker worker) {
            seen.add(taskQueue);
        }

        @Override
        public void startWorker(String taskQueue, Worker worker, BiConsumer<String, Worker> next) {
            if (cut.contains(taskQueue)) {
                System.err.println("jago: Temporal task queue " + taskQueue
                        + " runs in the Go binary; the Java service does not poll it");
                return;
            }
            next.accept(taskQueue, worker);
        }

        @Override
        public void shutdownWorker(String taskQueue, Worker worker, BiConsumer<String, Worker> next) {
            next.accept(taskQueue, worker);
        }

        @Override
        public void startWorkerFactory(WorkerFactory factory, Consumer<WorkerFactory> next) {
            Set<String> missing = new TreeSet<>(cut);
            missing.removeAll(seen);
            if (!missing.isEmpty()) {
                throw new IllegalStateException("jago: the Go binary serves Temporal task queues " + missing
                        + ", for which the Java service creates no worker; the binary and the Java service disagree about the application");
            }
            next.accept(factory);
        }

        @Override
        public void shutdownWorkerFactory(WorkerFactory factory, Consumer<WorkerFactory> next) {
            next.accept(factory);
        }

        @Override
        public void replayWorkflowExecution(Worker worker, WorkflowExecutionHistory history, ReplayCallback callback)
                throws Exception {
            callback.replay(worker, history);
        }
    }
}
