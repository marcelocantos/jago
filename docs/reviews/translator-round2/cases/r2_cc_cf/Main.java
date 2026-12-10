package cases.r2_cc_cf;

import java.util.concurrent.CompletableFuture;

/** thenCombine, handle, exceptionally and allOf on already-completed futures. */
public class Main {
    public static void main(String[] args) {
        CompletableFuture<Integer> a = CompletableFuture.completedFuture(2);
        CompletableFuture<Integer> b = CompletableFuture.completedFuture(3);
        System.out.println("sum " + a.thenCombine(b, (x, y) -> x + y).join());
        CompletableFuture<Integer> bad = new CompletableFuture<>();
        bad.completeExceptionally(new IllegalStateException("x"));
        String handled = bad.handle((v, e) -> {
            if (e == null) {
                return "v";
            }
            Throwable c = e.getCause() == null ? e : e.getCause();
            return e.getClass().getSimpleName() + "/" + c.getClass().getSimpleName() + ":" + c.getMessage();
        }).join();
        System.out.println("handle " + handled);
        System.out.println("ex " + bad.exceptionally(e -> -1).join());
        System.out.println("all " + (CompletableFuture.allOf(a, b).join() == null));
        System.out.println("apply " + a.thenApply(n -> n * 5).join());
    }
}
