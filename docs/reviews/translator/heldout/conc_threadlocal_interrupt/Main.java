package cases.conc_threadlocal_interrupt;

import java.util.concurrent.CountDownLatch;

public class Main {
    static final ThreadLocal<String> TL = ThreadLocal.withInitial(() -> "init");

    public static void main(String[] args) throws Exception {
        // ThreadLocal per logical thread
        System.out.println("main init=" + TL.get());
        TL.set("main-val");
        final String[] childRes = new String[3];
        Thread t1 = new Thread(() -> {
            childRes[0] = TL.get();
            TL.set("child-val");
            childRes[1] = TL.get();
            TL.remove();
            childRes[2] = TL.get();
        });
        t1.start();
        t1.join();
        System.out.println("child=" + childRes[0] + "," + childRes[1] + "," + childRes[2] + " mainAfter=" + TL.get());

        // InterruptedException on already-interrupted thread across sleep, wait, latch.await
        // Verify interrupt flag is CLEARED upon InterruptedException!
        Thread.currentThread().interrupt();
        System.out.println("isInt before sleep=" + Thread.currentThread().isInterrupted());
        try {
            Thread.sleep(1000);
            System.out.println("ERROR: sleep did not throw");
        } catch (InterruptedException e) {
            System.out.println("sleep IE, flagCleared=" + !Thread.currentThread().isInterrupted());
        }

        Object lock = new Object();
        Thread.currentThread().interrupt();
        synchronized (lock) {
            try {
                lock.wait(1000);
                System.out.println("ERROR: wait did not throw");
            } catch (InterruptedException e) {
                System.out.println("wait IE, flagCleared=" + !Thread.currentThread().isInterrupted());
            }
        }

        CountDownLatch latch = new CountDownLatch(1);
        Thread.currentThread().interrupt();
        try {
            latch.await();
            System.out.println("ERROR: latch did not throw");
        } catch (InterruptedException e) {
            System.out.println("latch IE, flagCleared=" + !Thread.currentThread().isInterrupted());
        }

        // Thread.interrupted() checks and clears
        Thread.currentThread().interrupt();
        System.out.println("interrupted1=" + Thread.interrupted() + " interrupted2=" + Thread.interrupted());

        // Uncaught exception in a spawned thread (does not crash main thread)
        Thread bad = new Thread(() -> {
            throw new RuntimeException("child-boom");
        }, "worker-bad");
        bad.start();
        bad.join();
        System.out.println("after bad thread join: alive=" + bad.isAlive());
    }
}
