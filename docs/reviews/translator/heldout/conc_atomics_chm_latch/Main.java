package cases.conc_atomics_chm_latch;

import java.util.*;
import java.util.concurrent.*;
import java.util.concurrent.atomic.*;

public class Main {
    public static void main(String[] args) throws Exception {
        // AtomicInteger & AtomicReference & LongAdder
        AtomicInteger ai = new AtomicInteger(10);
        System.out.println("ai: gni=" + ai.getAndIncrement() + " casF=" + ai.compareAndSet(10, 20) + " casT=" + ai.compareAndSet(11, 20)
            + " upd=" + ai.updateAndGet(x -> x * 3) + " acc=" + ai.accumulateAndGet(5, Integer::sum));

        AtomicReference<String> ar = new AtomicReference<>("init");
        System.out.println("ar: " + ar.compareAndSet("init", "next") + " " + ar.getAndSet("final") + " " + ar.get());

        LongAdder adder = new LongAdder();
        CountDownLatch start = new CountDownLatch(1);
        CountDownLatch done = new CountDownLatch(4);
        ConcurrentHashMap<String, Integer> chm = new ConcurrentHashMap<>();

        for (int t = 0; t < 4; t++) {
            final int tid = t;
            new Thread(() -> {
                try {
                    start.await();
                    for (int i = 0; i < 100; i++) {
                        adder.add(1);
                        chm.compute("total", (k, v) -> v == null ? 1 : v + 1);
                        chm.merge("t" + tid, 1, Integer::sum);
                    }
                } catch (InterruptedException e) {
                    Thread.currentThread().interrupt();
                } finally {
                    done.countDown();
                }
            }).start();
        }
        start.countDown();
        done.await();

        System.out.println("adder sum=" + adder.sum() + " reset=" + adder.sumThenReset() + " after=" + adder.sum());
        System.out.println("chm total=" + chm.get("total") + " t0=" + chm.get("t0") + " t3=" + chm.get("t3"));

        // CHM computeIfAbsent, putIfAbsent, replace, null NPE
        System.out.println("cia=" + chm.computeIfAbsent("k", k -> 99) + " cia2=" + chm.computeIfAbsent("k", k -> 0));
        System.out.println("pia=" + chm.putIfAbsent("k", 1) + " rep=" + chm.replace("k", 99, 100) + " val=" + chm.get("k"));
        try {
            chm.put("bad", null);
        } catch (NullPointerException e) {
            System.out.println("chm null val: " + e.getClass().getSimpleName());
        }
        try {
            chm.put(null, 1);
        } catch (NullPointerException e) {
            System.out.println("chm null key: " + e.getClass().getSimpleName());
        }
    }
}
