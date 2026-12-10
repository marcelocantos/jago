package cases.r2_model_conc_stream;

import java.util.List;
import java.util.concurrent.CompletableFuture;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicInteger;
import java.util.concurrent.locks.ReentrantLock;
import java.util.stream.Collectors;
import java.util.stream.IntStream;

/** Model sample, concurrent and stream members round 1 did not call. */
public class Main {
    public static void main(String[] args) {
        AtomicInteger ai = new AtomicInteger(1);
        System.out.println("ai " + ai.getAndIncrement() + " " + ai.addAndGet(4) + " " + ai.compareAndSet(5, 9) + " " + ai.get());
        System.out.println("tu " + TimeUnit.SECONDS.toMillis(2) + " " + TimeUnit.MINUTES.toSeconds(3));
        ReentrantLock lock = new ReentrantLock();
        lock.lock();
        System.out.println("locked " + lock.isLocked() + " " + lock.isHeldByCurrentThread());
        lock.unlock();
        System.out.println("unlocked " + lock.isLocked());
        CompletableFuture<String> cf = new CompletableFuture<>();
        cf.complete("ok");
        System.out.println("cf " + cf.join());
        CountDownLatch latch = new CountDownLatch(2);
        latch.countDown();
        System.out.println("latch " + latch.getCount());
        ConcurrentHashMap<String, Integer> m = new ConcurrentHashMap<>();
        m.putIfAbsent("a", 1);
        m.putIfAbsent("a", 2);
        System.out.println("pia " + m.get("a"));
        System.out.println("range " + IntStream.range(1, 5).sum());
        int[] seen = {0};
        int sum = List.of(1, 2, 2, 3).stream().peek(n -> seen[0]++).filter(n -> n > 1).distinct().sorted().mapToInt(n -> n).sum();
        System.out.println("sum " + sum + " seen " + seen[0]);
        System.out.println("first " + List.of("b", "a").stream().sorted().findFirst().orElse("none"));
        System.out.println("count " + List.of(1, 2, 3).stream().collect(Collectors.counting()));
        System.out.println("join " + List.of("a", "b").stream().collect(Collectors.joining("-", "<", ">")));
        System.out.println("drop " + List.of(1, 2, 3, 2).stream().dropWhile(n -> n < 3).toList());
        System.out.println("take " + List.of(1, 2, 4, 1).stream().takeWhile(n -> n < 3).toList());
        System.out.println("red " + List.of(1, 2, 3).stream().reduce(0, Integer::sum));
    }
}
