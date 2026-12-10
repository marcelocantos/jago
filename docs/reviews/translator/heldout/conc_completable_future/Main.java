package cases.conc_completable_future;

import java.util.*;
import java.util.concurrent.*;

public class Main {
    public static void main(String[] args) throws Exception {
        // Basic chain: supplyAsync -> thenApply -> thenCompose -> thenCombine
        CompletableFuture<Integer> f1 = CompletableFuture.supplyAsync(() -> 10)
            .thenApply(x -> x + 5)
            .thenCompose(x -> CompletableFuture.completedFuture(x * 2));
        CompletableFuture<Integer> f2 = CompletableFuture.completedFuture(7);
        int combined = f1.thenCombine(f2, Integer::sum).join();
        System.out.println("combined=" + combined);

        // Exception propagation: join() wraps in CompletionException; get() wraps in ExecutionException
        CompletableFuture<String> failed = CompletableFuture.supplyAsync(() -> {
            throw new IllegalStateException("boom");
        });
        try {
            failed.join();
        } catch (CompletionException e) {
            System.out.println("join=" + e.getClass().getSimpleName() + " cause=" + e.getCause().getClass().getSimpleName() + ":" + e.getCause().getMessage());
        }
        try {
            failed.get();
        } catch (ExecutionException e) {
            System.out.println("get=" + e.getClass().getSimpleName() + " cause=" + e.getCause().getClass().getSimpleName() + ":" + e.getCause().getMessage());
        }

        // exceptionally sees the CompletionException when thrown in a stage, NOT double-wrapped!
        String recovered = CompletableFuture.<String>supplyAsync(() -> {
            throw new IllegalArgumentException("bad");
        }).exceptionally(ex -> ex.getClass().getSimpleName() + "/" + (ex.getCause() == null ? "null" : ex.getCause().getClass().getSimpleName())).join();
        System.out.println("exceptionally=" + recovered);

        // Already-failed with direct exception (failedFuture): exceptionally sees raw exception!
        String recoveredDirect = CompletableFuture.<String>failedFuture(new IllegalArgumentException("direct"))
            .exceptionally(ex -> ex.getClass().getSimpleName() + "/" + (ex.getCause() == null ? "null" : ex.getCause().getClass().getSimpleName())).join();
        System.out.println("failedFuture.exc=" + recoveredDirect);

        // handle & whenComplete
        String handled = CompletableFuture.completedFuture("ok")
            .handle((v, ex) -> v + ":" + (ex == null))
            .join();
        System.out.println("handled=" + handled);

        // Dependent execution order on incomplete future (stack / LIFO in JDK)
        CompletableFuture<String> root = new CompletableFuture<>();
        List<String> order = new ArrayList<>();
        root.thenRun(() -> order.add("first"));
        root.thenRun(() -> order.add("second"));
        root.thenRun(() -> order.add("third"));
        System.out.println("complete1=" + root.complete("go") + " complete2=" + root.complete("again"));
        System.out.println("order=" + order);

        // allOf
        CompletableFuture<String> a = CompletableFuture.completedFuture("A");
        CompletableFuture<String> b = CompletableFuture.completedFuture("B");
        CompletableFuture.allOf(a, b).join();
        System.out.println("allOf=" + a.join() + b.join());
    }
}
