package cases.dec_d7_lambda_thread;

import java.util.concurrent.*;

public class Main {
    static final Object LOCK = new Object();
    static final ThreadLocal<String> TL = ThreadLocal.withInitial(() -> "default");

    static void checkFromMethodRef(String[] out) {
        out[0] = Thread.currentThread().getName() + ":" + TL.get() + ":" + Thread.holdsLock(LOCK);
    }

    public static void main(String[] args) throws Exception {
        TL.set("main-tl");

        // 1. Lambda created on main, run on worker thread WHILE main holds LOCK!
        // Worker MUST see worker's thread name, worker's ThreadLocal ("default"), holdsLock=false,
        // and MUST block on synchronized(LOCK) until main releases LOCK!
        CountDownLatch workerStarted = new CountDownLatch(1);
        CountDownLatch workerGotLock = new CountDownLatch(1);
        final String[] lamRes = new String[2];
        final boolean[] raced = {false};

        Runnable lam = () -> {
            lamRes[0] = Thread.currentThread().getName() + ":" + TL.get() + ":" + Thread.holdsLock(LOCK);
            workerStarted.countDown();
            synchronized (LOCK) {
                if (raced[0]) {
                    lamRes[1] = "RACE_BUG";
                } else {
                    lamRes[1] = "ACQUIRED_AFTER_MAIN:" + Thread.holdsLock(LOCK);
                }
                workerGotLock.countDown();
            }
        };

        Thread t1 = new Thread(lam, "worker-lam");
        synchronized (LOCK) {
            raced[0] = true;
            t1.start();
            workerStarted.await();
            Thread.sleep(30); // give worker chance to erroneously re-enter if it used main's token!
            raced[0] = false;
        }
        workerGotLock.await();
        t1.join();
        System.out.println("lambda: " + lamRes[0] + " | " + lamRes[1]);

        // 2. Anonymous Runnable created on main (D9 capTh), run on worker thread WHILE main holds LOCK!
        CountDownLatch anonStarted = new CountDownLatch(1);
        CountDownLatch anonGotLock = new CountDownLatch(1);
        final String[] anonRes = new String[2];
        Runnable anon = new Runnable() {
            @Override public void run() {
                anonRes[0] = Thread.currentThread().getName() + ":" + TL.get() + ":" + Thread.holdsLock(LOCK);
                anonStarted.countDown();
                synchronized (LOCK) {
                    if (raced[0]) {
                        anonRes[1] = "RACE_BUG";
                    } else {
                        anonRes[1] = "ACQUIRED_AFTER_MAIN:" + Thread.holdsLock(LOCK);
                    }
                    anonGotLock.countDown();
                }
            }
        };
        Thread t2 = new Thread(anon, "worker-anon");
        synchronized (LOCK) {
            raced[0] = true;
            t2.start();
            anonStarted.await();
            Thread.sleep(30);
            raced[0] = false;
        }
        anonGotLock.await();
        t2.join();
        System.out.println("anon: " + anonRes[0] + " | " + anonRes[1]);

        // 3. Method reference created on main, run on worker thread
        final String[] mrOut = new String[1];
        java.util.function.Consumer<String[]> mr = Main::checkFromMethodRef;
        Thread t3 = new Thread(() -> mr.accept(mrOut), "worker-mr");
        synchronized (LOCK) {
            t3.start();
            t3.join();
        }
        System.out.println("methodRef: " + mrOut[0]);
    }
}
