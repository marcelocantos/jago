package cases.conc_executor_future;

import java.util.*;
import java.util.concurrent.*;

public class Main {
    public static void main(String[] args) throws Exception {
        ExecutorService pool = Executors.newFixedThreadPool(3);
        try {
            // Ordered Future.get
            List<Future<Integer>> futs = new ArrayList<>();
            for (int i = 1; i <= 5; i++) {
                final int x = i;
                futs.add(pool.submit(() -> x * x));
            }
            List<Integer> vals = new ArrayList<>();
            for (Future<Integer> f : futs) vals.add(f.get());
            System.out.println("ordered=" + vals);

            // ExecutionException wrapping
            Future<String> failing = pool.submit(() -> {
                throw new IllegalArgumentException("bad task");
            });
            try {
                failing.get();
            } catch (ExecutionException e) {
                System.out.println("execEx cause=" + e.getCause().getClass().getSimpleName() + ":" + e.getCause().getMessage());
            }

            // TimeoutException and cancel -> CancellationException
            CountDownLatch gate = new CountDownLatch(1);
            Future<String> slow = pool.submit(() -> {
                gate.await();
                return "done";
            });
            try {
                slow.get(20, TimeUnit.MILLISECONDS);
            } catch (TimeoutException e) {
                System.out.println("timeout: " + e.getClass().getSimpleName());
            }
            boolean cancelled = slow.cancel(true);
            System.out.println("cancelled=" + cancelled + " isCancelled=" + slow.isCancelled() + " isDone=" + slow.isDone());
            try {
                slow.get();
            } catch (CancellationException e) {
                System.out.println("cancelEx: " + e.getClass().getSimpleName());
            }
            gate.countDown();

            // invokeAll
            List<Callable<String>> tasks = List.of(() -> "A", () -> "B", () -> "C");
            List<Future<String>> all = pool.invokeAll(tasks);
            List<String> res = new ArrayList<>();
            for (Future<String> f : all) res.add(f.get());
            System.out.println("invokeAll=" + res);
        } finally {
            pool.shutdown();
            boolean term = pool.awaitTermination(5, TimeUnit.SECONDS);
            System.out.println("terminated=" + term);
        }
    }
}
