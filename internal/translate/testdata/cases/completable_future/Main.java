package cases.completable_future;

import java.util.ArrayList;
import java.util.List;
import java.util.concurrent.CancellationException;
import java.util.concurrent.CompletableFuture;
import java.util.concurrent.CompletionException;
import java.util.concurrent.ExecutionException;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.TimeoutException;

public class Main {
    static String describe(Throwable t) {
        return t.getClass().getSimpleName() + "(" + t.getMessage() + ")" + (t.getCause() == null ? "" : " <- " + describe(t.getCause()));
    }

    public static void main(String[] args) throws Exception {
        ExecutorService pool = Executors.newFixedThreadPool(3);

        CompletableFuture<Integer> base = CompletableFuture.supplyAsync(() -> 6, pool);
        CompletableFuture<String> chained = base.thenApply(x -> x * 7).thenApply(x -> "answer=" + x);
        System.out.println(chained.get() + " " + chained.join() + " " + chained.isDone() + " " + chained.isCompletedExceptionally() + " " + base.getNow(-1));

        CompletableFuture<Integer> a = CompletableFuture.supplyAsync(() -> 20, pool);
        CompletableFuture<Integer> b = CompletableFuture.supplyAsync(() -> 22, pool);
        System.out.println(a.thenCombine(b, Integer::sum).get() + " " + a.thenCompose(x -> CompletableFuture.supplyAsync(() -> x + 1, pool)).join());

        List<String> log = new ArrayList<>();
        CompletableFuture<Void> all = CompletableFuture.allOf(a, b, base);
        all.join();
        System.out.println(all.isDone() + " " + all.get() + " " + CompletableFuture.anyOf(CompletableFuture.completedFuture("first")).get());

        // Dependents of an incomplete future run when it completes, the
        // most recently added first.
        CompletableFuture<String> manual = new CompletableFuture<>();
        manual.thenAccept(v -> log.add("one:" + v));
        manual.thenAccept(v -> log.add("two:" + v));
        manual.thenRun(() -> log.add("three"));
        CompletableFuture<Integer> length = manual.thenApply(String::length);
        length.thenAccept(n -> log.add("len:" + n));
        System.out.println(manual.isDone() + " " + manual.getNow("absent") + " " + log);
        System.out.println(manual.complete("value") + " " + manual.complete("again") + " " + manual.get() + " " + length.get());
        System.out.println(log);
        // Added after completion: runs at once.
        manual.thenAccept(v -> log.add("late:" + v));
        System.out.println(log.get(log.size() - 1));

        // Exceptions.
        CompletableFuture<Integer> failed = CompletableFuture.supplyAsync(() -> {
            if (true) {
                throw new IllegalStateException("boom");
            }
            return 1;
        }, pool);
        try {
            failed.join();
        } catch (CompletionException e) {
            System.out.println("join: " + describe(e));
        }
        try {
            failed.get();
        } catch (ExecutionException e) {
            System.out.println("get: " + describe(e));
        }
        System.out.println(failed.isCompletedExceptionally() + " " + failed.isDone() + " " + failed.isCancelled());
        System.out.println(failed.exceptionally(t -> -1).get() + " " + failed.handle((v, t) -> v + "/" + describe(t)).get());
        CompletableFuture<Integer> downstream = failed.thenApply(x -> x + 1).thenApply(x -> x * 2);
        try {
            downstream.join();
        } catch (CompletionException e) {
            System.out.println("downstream: " + describe(e));
        }
        System.out.println(downstream.exceptionally(t -> describe(t).length()).get());

        CompletableFuture<String> direct = new CompletableFuture<>();
        direct.completeExceptionally(new IllegalArgumentException("direct"));
        try {
            direct.join();
        } catch (CompletionException e) {
            System.out.println("direct join: " + describe(e));
        }
        try {
            direct.get();
        } catch (ExecutionException e) {
            System.out.println("direct get: " + describe(e));
        }
        System.out.println(direct.exceptionally(t -> describe(t)).get());
        System.out.println(direct.thenApply(s -> s + "!").exceptionally(t -> describe(t)).get());

        List<String> seen = new ArrayList<>();
        CompletableFuture<Integer> observed = CompletableFuture.completedFuture(5).whenComplete((v, t) -> seen.add(v + "/" + t));
        CompletableFuture<Integer> observedFailure = CompletableFuture.<Integer>failedFuture(new RuntimeException("f")).whenComplete((v, t) -> seen.add(v + "/" + describe(t)));
        System.out.println(observed.get() + " " + seen + " " + observedFailure.isCompletedExceptionally());
        CompletableFuture<Integer> throwsInStage = CompletableFuture.completedFuture(1).thenApply(x -> x / 0);
        System.out.println(throwsInStage.handle((v, t) -> describe(t)).get());

        CompletableFuture<String> cancelled = new CompletableFuture<>();
        System.out.println(cancelled.cancel(true) + " " + cancelled.isCancelled() + " " + cancelled.isCompletedExceptionally() + " " + cancelled.isDone());
        try {
            cancelled.join();
        } catch (CancellationException e) {
            System.out.println("cancelled join");
        }
        try {
            cancelled.get();
        } catch (CancellationException e) {
            System.out.println("cancelled get");
        }

        CompletableFuture<String> never = new CompletableFuture<>();
        try {
            never.get(20, TimeUnit.MILLISECONDS);
        } catch (TimeoutException e) {
            System.out.println("timeout " + never.isDone());
        }
        System.out.println(never.completeOnTimeout("fallback", 10, TimeUnit.MILLISECONDS).get());
        CompletableFuture<String> timed = new CompletableFuture<String>().orTimeout(10, TimeUnit.MILLISECONDS);
        try {
            timed.join();
        } catch (CompletionException e) {
            System.out.println("orTimeout: " + e.getCause().getClass().getSimpleName());
        }

        // Async stages run on pool threads; the main thread waits.
        CompletableFuture<String> where = CompletableFuture.supplyAsync(() -> Thread.currentThread().getName().startsWith("pool-"), pool)
                .thenApplyAsync(onPool -> onPool + "/" + Thread.currentThread().getName().startsWith("pool-"), pool);
        System.out.println(where.get());
        CompletableFuture<Boolean> common = CompletableFuture.supplyAsync(() -> Thread.currentThread().isDaemon());
        System.out.println(common.get());
        CompletableFuture<Void> ran = CompletableFuture.runAsync(() -> log.add("ran"), pool);
        ran.join();
        System.out.println(log.contains("ran") + " " + ran.get());

        long sum = 0;
        List<CompletableFuture<Integer>> many = new ArrayList<>();
        for (int i = 0; i < 50; i++) {
            final int n = i;
            many.add(CompletableFuture.supplyAsync(() -> n * 2, pool).thenApply(x -> x + 1));
        }
        CompletableFuture.allOf(many.toArray(new CompletableFuture[0])).join();
        for (CompletableFuture<Integer> f : many) {
            sum += f.join();
        }
        System.out.println(sum);
        pool.shutdown();
    }
}
