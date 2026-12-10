package cases.dec_d13_cf_edge;

import java.util.*;
import java.util.concurrent.*;

public class Main {
    public static void main(String[] args) {
        // 1. Nested dependents postComplete ordering
        List<String> log = new ArrayList<>();
        CompletableFuture<String> root = new CompletableFuture<>();
        CompletableFuture<Void> a = root.thenRun(() -> log.add("A"));
        a.thenRun(() -> log.add("A1"));
        a.thenRun(() -> log.add("A2"));
        CompletableFuture<Void> b = root.thenRun(() -> log.add("B"));
        b.thenRun(() -> log.add("B1"));
        root.complete("x");
        System.out.println("nestedOrder=" + log);

        // 2. whenComplete: does NOT swallow exception, and if action throws, original exception wins!
        CompletableFuture<String> f = CompletableFuture.<String>failedFuture(new IllegalStateException("orig"))
            .whenComplete((v, ex) -> {
                log.add("wc:" + ex.getClass().getSimpleName());
                throw new IllegalArgumentException("wc-err");
            });
        try {
            f.join();
        } catch (CompletionException e) {
            System.out.println("wc-both: cause=" + e.getCause().getClass().getSimpleName() + ":" + e.getCause().getMessage()
                + " sup=" + e.getCause().getSuppressed().length);
        }

        // 3. completeExceptionally with already-wrapped CompletionException -> join does NOT double-wrap!
        CompletableFuture<String> fce = new CompletableFuture<>();
        fce.completeExceptionally(new CompletionException("outer", new IllegalStateException("inner")));
        try {
            fce.join();
        } catch (CompletionException e) {
            System.out.println("no-double-wrap: msg=" + e.getMessage() + " cause=" + e.getCause().getClass().getSimpleName());
        }

        // 4. thenCompose returning failed future
        try {
            CompletableFuture.completedFuture("ok")
                .thenCompose(s -> CompletableFuture.<String>failedFuture(new IllegalArgumentException("composed-fail")))
                .join();
        } catch (CompletionException e) {
            System.out.println("thenCompose-fail: cause=" + e.getCause().getClass().getSimpleName() + ":" + e.getCause().getMessage());
        }
    }
}
