package cases.r2_cc_exec;

import java.util.concurrent.ExecutionException;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.Future;

/** A single thread runs tasks in submit order. shutdown so the process can exit. */
public class Main {
    public static void main(String[] args) throws Exception {
        ExecutorService ex = Executors.newSingleThreadExecutor();
        Future<Integer> f1 = ex.submit(() -> 1);
        Future<Integer> f2 = ex.submit(() -> 2);
        System.out.println(f1.get() + "," + f2.get());
        Future<Integer> bad = ex.submit(() -> { throw new IllegalStateException("no"); });
        try {
            bad.get();
            System.out.println("no-throw");
        } catch (ExecutionException e) {
            System.out.println(e.getClass().getSimpleName() + ":" + e.getCause().getClass().getSimpleName() + ":" + e.getCause().getMessage());
        }
        ex.shutdown();
        System.out.println("down " + ex.isShutdown());
    }
}
