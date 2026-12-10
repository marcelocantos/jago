package cases.synchronized_blocks;

import java.util.ArrayList;
import java.util.List;

public class Main {
    static final Object LOCK = new Object();
    static int shared;
    static int staticCount;

    static synchronized void staticInc() {
        staticCount++;
    }

    static class Account {
        private long balance;
        private final List<String> log = new ArrayList<>();

        void deposit(long amount) {
            synchronized (this) {
                balance += amount;
                if (amount == 7) {
                    log.add("seven");
                    return;
                }
            }
            synchronized (log) {
                if (log.size() < 3) {
                    log.add("d" + amount);
                }
            }
        }

        synchronized long balance() {
            return balance;
        }

        // Re-entrant: a synchronized method calling another.
        synchronized long doubled() {
            return balance() + balance();
        }

        synchronized void failing() {
            throw new IllegalStateException("inside monitor");
        }
    }

    static class Channel {
        private final List<Integer> items = new ArrayList<>();
        private boolean closed;

        synchronized void put(int v) {
            items.add(v);
            notifyAll();
        }

        synchronized void close() {
            closed = true;
            notifyAll();
        }

        synchronized Integer take() throws InterruptedException {
            while (items.isEmpty() && !closed) {
                wait();
            }
            return items.isEmpty() ? null : items.remove(0);
        }
    }

    static int loopWithJumps(Object lock, int n) {
        int total = 0;
        outer:
        for (int i = 0; i < n; i++) {
            synchronized (lock) {
                if (i == 2) {
                    continue;
                }
                for (int j = 0; j < 3; j++) {
                    if (j == 2) {
                        continue outer;
                    }
                    if (i == 5) {
                        break outer;
                    }
                    total += i * 10 + j;
                }
            }
        }
        return total;
    }

    public static void main(String[] args) throws InterruptedException {
        Account account = new Account();
        Thread[] threads = new Thread[4];
        for (int t = 0; t < threads.length; t++) {
            final int id = t;
            threads[t] = new Thread(() -> {
                for (int i = 0; i < 2000; i++) {
                    account.deposit(1);
                    synchronized (LOCK) {
                        shared += id;
                    }
                    staticInc();
                }
            });
            threads[t].start();
        }
        for (Thread t : threads) {
            t.join();
        }
        account.deposit(7);
        System.out.println(account.balance() + " " + account.doubled() + " " + shared + " " + staticCount + " " + account.log.size() + " " + account.log.contains("seven"));

        try {
            account.failing();
        } catch (IllegalStateException e) {
            System.out.println(e.getMessage());
        }
        // The monitor was released by the exception.
        Thread probe = new Thread(() -> System.out.println("probe " + account.balance()));
        probe.start();
        probe.join();

        System.out.println(loopWithJumps(new Object(), 8));
        System.out.println(Thread.holdsLock(LOCK));
        synchronized (LOCK) {
            synchronized (LOCK) {
                System.out.println(Thread.holdsLock(LOCK));
            }
            System.out.println(Thread.holdsLock(LOCK));
        }
        System.out.println(Thread.holdsLock(LOCK));

        Channel channel = new Channel();
        long[] sum = new long[1];
        Thread consumer = new Thread(() -> {
            try {
                Integer v;
                while ((v = channel.take()) != null) {
                    sum[0] += v;
                }
            } catch (InterruptedException e) {
                sum[0] = -1;
            }
        });
        consumer.start();
        for (int i = 1; i <= 100; i++) {
            channel.put(i);
        }
        channel.close();
        consumer.join();
        System.out.println(sum[0]);

        Object none = null;
        try {
            synchronized (none) {
                System.out.println("unreachable");
            }
        } catch (NullPointerException e) {
            System.out.println(e.getMessage());
        }
        try {
            LOCK.notify();
        } catch (IllegalMonitorStateException e) {
            System.out.println("notify: " + e.getMessage());
        }
        try {
            LOCK.wait(10);
        } catch (IllegalMonitorStateException e) {
            System.out.println("wait: " + e.getMessage());
        }
        synchronized (LOCK) {
            LOCK.wait(20);
            System.out.println("timed wait returned");
        }
        String text = "lock on a string";
        synchronized (text) {
            System.out.println(Thread.holdsLock(text));
        }
    }
}
