package cases.executors_futures;

import java.util.ArrayList;
import java.util.List;
import java.util.concurrent.Callable;
import java.util.concurrent.CancellationException;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.ExecutionException;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.Future;
import java.util.concurrent.RejectedExecutionException;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.TimeoutException;
import java.util.concurrent.atomic.AtomicInteger;

public class Main {
    static int fib(int n) {
        return n < 2 ? n : fib(n - 1) + fib(n - 2);
    }

    static class Job implements Callable<String> {
        final int id;

        Job(int id) {
            this.id = id;
        }

        @Override
        public String call() {
            return "job-" + id + "@" + Thread.currentThread().getName();
        }
    }

    public static void main(String[] args) throws Exception {
        ExecutorService single = Executors.newSingleThreadExecutor();
        Future<Integer> f1 = single.submit(() -> fib(20));
        Future<String> f2 = single.submit(new Job(7));
        Future<?> f3 = single.submit(() -> System.out.println("runnable on " + Thread.currentThread().getName()));
        Future<String> f4 = single.submit(() -> {
        }, "done-marker");
        System.out.println(f1.get() + " " + f2.get() + " " + f3.get() + " " + f4.get() + " " + f1.isDone() + " " + f1.isCancelled());

        Future<Object> failing = single.submit(() -> {
            throw new IllegalArgumentException("bad input");
        });
        try {
            failing.get();
        } catch (ExecutionException e) {
            System.out.println(e.getMessage() + " | " + e.getCause().getClass().getSimpleName() + " | " + e.getCause().getMessage());
        }

        CountDownLatch gate = new CountDownLatch(1);
        Future<String> slow = single.submit(() -> {
            gate.await();
            return "slow";
        });
        Future<String> queued = single.submit(() -> "queued");
        try {
            slow.get(20, TimeUnit.MILLISECONDS);
        } catch (TimeoutException e) {
            System.out.println("timeout " + e.getMessage() + " " + slow.isDone());
        }
        System.out.println(queued.cancel(false) + " " + queued.isCancelled() + " " + queued.isDone() + " " + queued.cancel(true));
        try {
            queued.get();
        } catch (CancellationException e) {
            System.out.println("cancelled");
        }
        gate.countDown();
        System.out.println(slow.get() + " " + slow.cancel(true));

        single.shutdown();
        System.out.println(single.isShutdown() + " " + single.awaitTermination(10, TimeUnit.SECONDS) + " " + single.isTerminated());
        try {
            single.submit(() -> 1);
        } catch (RejectedExecutionException e) {
            System.out.println("rejected");
        }

        ExecutorService pool = Executors.newFixedThreadPool(4);
        List<Future<Long>> parts = new ArrayList<>();
        for (int p = 0; p < 8; p++) {
            final int from = p * 1000;
            parts.add(pool.submit(() -> {
                long sum = 0;
                for (int i = from; i < from + 1000; i++) {
                    sum += i;
                }
                return sum;
            }));
        }
        long total = 0;
        for (Future<Long> part : parts) {
            total += part.get();
        }
        System.out.println(total);

        List<Callable<Integer>> calls = new ArrayList<>();
        for (int i = 1; i <= 5; i++) {
            final int n = i;
            calls.add(() -> n * n);
        }
        StringBuilder squares = new StringBuilder();
        for (Future<Integer> r : pool.invokeAll(calls)) {
            squares.append(r.get()).append(r.isDone() ? "," : "?");
        }
        System.out.println(squares);

        AtomicInteger executed = new AtomicInteger();
        CountDownLatch ran = new CountDownLatch(20);
        for (int i = 0; i < 20; i++) {
            pool.execute(() -> {
                executed.incrementAndGet();
                ran.countDown();
            });
        }
        ran.await();
        System.out.println(executed.get());

        // Thread names of a fixed pool: threads are created as tasks arrive.
        ExecutorService two = Executors.newFixedThreadPool(2);
        CountDownLatch hold = new CountDownLatch(1);
        Future<String> n1 = two.submit(() -> {
            hold.await();
            return Thread.currentThread().getName();
        });
        Future<String> n2 = two.submit(() -> {
            hold.await();
            return Thread.currentThread().getName();
        });
        hold.countDown();
        System.out.println(n1.get() + " " + n2.get());
        List<Runnable> never = two.shutdownNow();
        System.out.println(never.size() + " " + two.isShutdown());

        // shutdownNow interrupts the running task and returns the queued ones.
        ExecutorService one = Executors.newSingleThreadExecutor();
        CountDownLatch started = new CountDownLatch(1);
        Future<String> blocked = one.submit(() -> {
            started.countDown();
            try {
                Thread.sleep(60_000);
                return "woke";
            } catch (InterruptedException e) {
                return "interrupted";
            }
        });
        one.submit(() -> "never runs");
        one.execute(() -> System.out.println("never printed"));
        started.await();
        System.out.println(one.shutdownNow().size() + " " + blocked.get() + " " + one.awaitTermination(10, TimeUnit.SECONDS));

        try (ExecutorService scoped = Executors.newCachedThreadPool()) {
            Future<Integer> a = scoped.submit(() -> 40);
            Future<Integer> b = scoped.submit(() -> 2);
            System.out.println(a.get() + b.get());
        }
        pool.shutdown();
        System.out.println(pool.awaitTermination(10, TimeUnit.SECONDS));
    }
}
