package cases.r2_cc_lock;

import java.util.concurrent.CountDownLatch;
import java.util.concurrent.locks.ReentrantLock;

/** await/signal on a Condition, with the waiter parked before the signal. */
public class Main {
    public static void main(String[] args) throws Exception {
        ReentrantLock lock = new ReentrantLock();
        var cond = lock.newCondition();
        CountDownLatch ready = new CountDownLatch(1);
        int[] got = {0};
        Thread waiter = new Thread(() -> {
            lock.lock();
            try {
                ready.countDown();
                cond.await();
                got[0] = 1;
            } catch (InterruptedException e) {
                got[0] = -1;
            } finally {
                lock.unlock();
            }
        });
        waiter.start();
        ready.await();
        lock.lock();
        try {
            cond.signal();
        } finally {
            lock.unlock();
        }
        waiter.join();
        System.out.println("awoke " + got[0] + " held " + lock.isHeldByCurrentThread());
    }
}
