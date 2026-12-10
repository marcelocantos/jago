package cases.threads_basic;

import java.util.ArrayList;
import java.util.List;

public class Main {
    static class Counter {
        private int count;

        synchronized void inc() {
            count++;
        }

        synchronized int get() {
            return count;
        }
    }

    static class Worker extends Thread {
        private final Counter counter;
        private final int times;
        long local;

        Worker(String name, Counter counter, int times) {
            super(name);
            this.counter = counter;
            this.times = times;
        }

        @Override
        public void run() {
            for (int i = 0; i < times; i++) {
                counter.inc();
                local += i;
            }
        }
    }

    static volatile boolean ready;
    static volatile int published;
    static int plain;

    public static void main(String[] args) throws InterruptedException {
        Thread main = Thread.currentThread();
        System.out.println(main.getName() + " " + main.isAlive() + " " + main.isDaemon() + " " + (main == Thread.currentThread()));

        Counter counter = new Counter();
        List<Worker> workers = new ArrayList<>();
        for (int i = 0; i < 4; i++) {
            workers.add(new Worker("worker-" + i, counter, 5000));
        }
        System.out.println(workers.get(0).isAlive() + " " + workers.get(0).getName());
        for (Worker w : workers) {
            w.start();
        }
        long sum = 0;
        for (Worker w : workers) {
            w.join();
            sum += w.local;
        }
        System.out.println(counter.get() + " " + sum + " " + workers.get(3).isAlive());

        try {
            workers.get(0).start();
        } catch (IllegalThreadStateException e) {
            System.out.println("already started: " + e.getMessage());
        }

        // A lambda runs on the thread that calls it.
        String[] seen = new String[2];
        Thread named = new Thread(() -> seen[0] = Thread.currentThread().getName(), "lambda-thread");
        Thread anon = new Thread(new Runnable() {
            @Override
            public void run() {
                seen[1] = Thread.currentThread().getName() + "/" + (Thread.currentThread() != main);
            }
        });
        anon.setName("anon-thread");
        named.start();
        anon.start();
        named.join();
        anon.join();
        System.out.println(seen[0] + " " + seen[1] + " " + Thread.currentThread().getName());

        // volatile publication
        Thread reader = new Thread(() -> {
            while (!ready) {
                // (Thread.onSpinWait has no observable effect, so no
                // operation-level evidence, D82)
            }
            plain = published * 2;
        });
        reader.start();
        published = 21;
        ready = true;
        reader.join();
        System.out.println(plain + " " + published + " " + ready);

        // An uncaught exception ends its thread only.
        Thread failing = new Thread(() -> {
            throw new IllegalStateException("boom");
        }, "failing");
        failing.start();
        failing.join();
        System.out.println("after failing: " + failing.isAlive());

        // interrupt wakes a sleeper
        Thread sleeper = new Thread(() -> {
            try {
                Thread.sleep(60_000);
                System.out.println("slept");
            } catch (InterruptedException e) {
                System.out.println("interrupted: " + e.getMessage() + " " + Thread.currentThread().isInterrupted());
            }
        });
        sleeper.start();
        sleeper.interrupt();
        sleeper.join();

        Thread self = Thread.currentThread();
        self.interrupt();
        System.out.println(self.isInterrupted() + " " + Thread.interrupted() + " " + Thread.interrupted());
        try {
            self.interrupt();
            Thread.sleep(10);
        } catch (InterruptedException e) {
            System.out.println("main interrupted: " + e.getMessage());
        }

        // The JVM waits for threads that are not daemons.
        Thread late = new Thread(() -> {
            try {
                Thread.sleep(50);
            } catch (InterruptedException e) {
                return;
            }
            System.out.println("late thread done");
        });
        late.start();
        System.out.println("main done");
    }
}
