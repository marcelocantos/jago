package cases.r2_cc_latch;

import java.util.concurrent.CountDownLatch;
import java.util.concurrent.CyclicBarrier;
import java.util.concurrent.Semaphore;

/** Latch, barrier and semaphore hand-offs with a joined thread. */
public class Main {
    public static void main(String[] args) throws Exception {
        CountDownLatch ready = new CountDownLatch(1);
        CountDownLatch done = new CountDownLatch(1);
        Thread t = new Thread(() -> {
            ready.countDown();
            try {
                done.await();
            } catch (InterruptedException e) {
                throw new IllegalStateException(e);
            }
        });
        t.start();
        ready.await();
        done.countDown();
        t.join();
        System.out.println("latch " + done.getCount());

        int[] hit = {0};
        CyclicBarrier barrier = new CyclicBarrier(2, () -> hit[0]++);
        Thread b = new Thread(() -> {
            try {
                barrier.await();
            } catch (Exception e) {
                throw new IllegalStateException(e);
            }
        });
        b.start();
        barrier.await();
        b.join();
        System.out.println("barrier " + hit[0]);

        Semaphore sem = new Semaphore(1);
        sem.acquire();
        System.out.println("permits " + sem.availablePermits());
        sem.release();
        System.out.println("permits " + sem.availablePermits());
    }
}
