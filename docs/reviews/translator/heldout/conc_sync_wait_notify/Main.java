package cases.conc_sync_wait_notify;

import java.util.*;

public class Main {
    static final Object LOCK = new Object();
    static int turn = 0;
    static final List<String> LOG = new ArrayList<>();

    static synchronized int reentrant(int depth) {
        if (depth == 0) return 0;
        return depth + reentrant(depth - 1);
    }

    public static void main(String[] args) throws Exception {
        // Re-entrancy & holdsLock
        System.out.println("reentrant=" + reentrant(5));
        System.out.println("before holdsLock=" + Thread.holdsLock(LOCK));
        synchronized (LOCK) {
            System.out.println("outer holdsLock=" + Thread.holdsLock(LOCK));
            synchronized (LOCK) {
                System.out.println("inner holdsLock=" + Thread.holdsLock(LOCK));
            }
            System.out.println("after inner holdsLock=" + Thread.holdsLock(LOCK));
        }
        System.out.println("after outer holdsLock=" + Thread.holdsLock(LOCK));

        // IllegalMonitorStateException outside synchronized
        try {
            LOCK.notify();
        } catch (IllegalMonitorStateException e) {
            System.out.println("notify outside sync: " + e.getClass().getSimpleName());
        }
        try {
            LOCK.wait(1);
        } catch (IllegalMonitorStateException e) {
            System.out.println("wait outside sync: " + e.getClass().getSimpleName());
        }

        // Deterministic ping-pong hand-off via wait/notify
        Thread ping = new Thread(() -> {
            synchronized (LOCK) {
                for (int i = 0; i < 4; i++) {
                    while (turn != 0) {
                        try { LOCK.wait(); } catch (InterruptedException e) { return; }
                    }
                    LOG.add("ping-" + i);
                    turn = 1;
                    LOCK.notifyAll();
                }
            }
        });
        Thread pong = new Thread(() -> {
            synchronized (LOCK) {
                for (int i = 0; i < 4; i++) {
                    while (turn != 1) {
                        try { LOCK.wait(); } catch (InterruptedException e) { return; }
                    }
                    LOG.add("pong-" + i);
                    turn = 0;
                    LOCK.notifyAll();
                }
            }
        });
        ping.start();
        pong.start();
        ping.join();
        pong.join();
        System.out.println("pingpong=" + LOG);
    }
}
