package cases.atomics_locks;

import java.util.ArrayList;
import java.util.List;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.Semaphore;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicBoolean;
import java.util.concurrent.atomic.AtomicInteger;
import java.util.concurrent.atomic.AtomicIntegerArray;
import java.util.concurrent.atomic.AtomicLong;
import java.util.concurrent.atomic.AtomicReference;
import java.util.concurrent.atomic.LongAdder;
import java.util.concurrent.locks.Condition;
import java.util.concurrent.locks.Lock;
import java.util.concurrent.locks.ReadWriteLock;
import java.util.concurrent.locks.ReentrantLock;
import java.util.concurrent.locks.ReentrantReadWriteLock;

public class Main {
    static class BoundedBuffer {
        private final Lock lock = new ReentrantLock();
        private final Condition notEmpty = lock.newCondition();
        private final Condition notFull = lock.newCondition();
        private final int[] items = new int[4];
        private int head, size;

        void put(int v) throws InterruptedException {
            lock.lock();
            try {
                while (size == items.length) {
                    notFull.await();
                }
                items[(head + size++) % items.length] = v;
                notEmpty.signal();
            } finally {
                lock.unlock();
            }
        }

        int take() throws InterruptedException {
            lock.lock();
            try {
                while (size == 0) {
                    notEmpty.await();
                }
                int v = items[head];
                head = (head + 1) % items.length;
                size--;
                notFull.signal();
                return v;
            } finally {
                lock.unlock();
            }
        }
    }

    static class Cache {
        private final ReadWriteLock rw = new ReentrantReadWriteLock();
        private final List<String> values = new ArrayList<>();

        void add(String v) {
            rw.writeLock().lock();
            try {
                values.add(v);
            } finally {
                rw.writeLock().unlock();
            }
        }

        int size() {
            rw.readLock().lock();
            try {
                return values.size();
            } finally {
                rw.readLock().unlock();
            }
        }
    }

    public static void main(String[] args) throws InterruptedException {
        AtomicInteger ai = new AtomicInteger();
        AtomicLong al = new AtomicLong(10);
        AtomicBoolean flag = new AtomicBoolean();
        AtomicReference<String> ref = new AtomicReference<>("a");
        LongAdder adder = new LongAdder();
        AtomicIntegerArray arr = new AtomicIntegerArray(3);
        System.out.println(ai.incrementAndGet() + " " + ai.getAndIncrement() + " " + ai.get() + " " + ai.addAndGet(5) + " " + ai.getAndAdd(-2) + " " + ai.decrementAndGet() + " " + ai.compareAndSet(4, 40) + " " + ai.compareAndSet(4, 41) + " " + ai.updateAndGet(x -> x * 2) + " " + ai.getAndUpdate(x -> x + 1) + " " + ai.accumulateAndGet(9, Math::max) + " " + ai.getAndSet(-1) + " " + ai + " " + ai.intValue());
        System.out.println(al.incrementAndGet() + " " + al.getAndAdd(5) + " " + al.get() + " " + al.compareAndSet(16, 1L << 40) + " " + al + " " + al.updateAndGet(x -> x / 3) + " " + al.accumulateAndGet(2, (a, b) -> a * b) + " " + al.decrementAndGet() + " " + al.intValue());
        System.out.println(flag.get() + " " + flag.compareAndSet(false, true) + " " + flag.getAndSet(false) + " " + flag + " " + ref.get() + " " + ref.compareAndSet("a", "b") + " " + ref.compareAndSet("a", "c") + " " + ref.getAndSet("z") + " " + ref.updateAndGet(s -> s + "!") + " " + ref.accumulateAndGet("?", String::concat) + " " + ref);
        adder.add(5);
        adder.increment();
        adder.decrement();
        arr.set(0, 7);
        System.out.println(adder.sum() + " " + adder + " " + adder.sumThenReset() + " " + adder.sum() + " " + arr.incrementAndGet(0) + " " + arr.getAndAdd(1, 3) + " " + arr.addAndGet(1, 3) + " " + arr.compareAndSet(2, 0, 9) + " " + arr + " " + arr.length());

        // Contended counters.
        int threads = 4, per = 5000;
        CountDownLatch start = new CountDownLatch(1);
        CountDownLatch done = new CountDownLatch(threads);
        ReentrantLock lock = new ReentrantLock();
        long[] guarded = new long[1];
        Cache cache = new Cache();
        for (int t = 0; t < threads; t++) {
            new Thread(() -> {
                try {
                    start.await();
                    for (int i = 0; i < per; i++) {
                        ai.incrementAndGet();
                        al.addAndGet(2);
                        adder.increment();
                        lock.lock();
                        try {
                            guarded[0] += 3;
                        } finally {
                            lock.unlock();
                        }
                        if (i % 1000 == 0) {
                            cache.add("v" + i);
                        }
                    }
                } catch (InterruptedException e) {
                    throw new IllegalStateException(e);
                } finally {
                    done.countDown();
                }
            }).start();
        }
        System.out.println(done.getCount() + " " + start.getCount());
        start.countDown();
        System.out.println(done.await(30, TimeUnit.SECONDS) + " " + done.getCount());
        System.out.println(ai.get() + " " + al.get() + " " + adder.sum() + " " + guarded[0] + " " + cache.size());

        // Re-entrancy and ownership.
        System.out.println(lock.isLocked() + " " + lock.isHeldByCurrentThread() + " " + lock.getHoldCount());
        lock.lock();
        lock.lock();
        System.out.println(lock.isLocked() + " " + lock.isHeldByCurrentThread() + " " + lock.getHoldCount() + " " + lock.tryLock());
        boolean[] other = new boolean[2];
        Thread prober = new Thread(() -> {
            other[0] = lock.tryLock();
            try {
                other[1] = lock.tryLock(20, TimeUnit.MILLISECONDS);
            } catch (InterruptedException e) {
                other[1] = true;
            }
        });
        prober.start();
        prober.join();
        System.out.println(other[0] + " " + other[1]);
        lock.unlock();
        lock.unlock();
        lock.unlock();
        try {
            lock.unlock();
        } catch (IllegalMonitorStateException e) {
            System.out.println("not owner: " + e.getMessage());
        }

        // Condition variables.
        BoundedBuffer buffer = new BoundedBuffer();
        long[] total = new long[1];
        Thread consumer = new Thread(() -> {
            try {
                for (int i = 0; i < 200; i++) {
                    total[0] += buffer.take();
                }
            } catch (InterruptedException e) {
                total[0] = -1;
            }
        });
        consumer.start();
        for (int i = 1; i <= 200; i++) {
            buffer.put(i);
        }
        consumer.join();
        System.out.println(total[0]);

        // Semaphore.
        Semaphore permits = new Semaphore(2);
        AtomicInteger inside = new AtomicInteger();
        AtomicInteger max = new AtomicInteger();
        CountDownLatch all = new CountDownLatch(6);
        for (int t = 0; t < 6; t++) {
            new Thread(() -> {
                try {
                    permits.acquire();
                    max.accumulateAndGet(inside.incrementAndGet(), Math::max);
                    Thread.sleep(5);
                    inside.decrementAndGet();
                    permits.release();
                } catch (InterruptedException e) {
                    Thread.currentThread().interrupt();
                } finally {
                    all.countDown();
                }
            }).start();
        }
        all.await();
        System.out.println((max.get() <= 2) + " " + permits.availablePermits() + " " + permits.tryAcquire() + " " + permits.tryAcquire() + " " + permits.tryAcquire() + " " + permits.tryAcquire(10, TimeUnit.MILLISECONDS));

        System.out.println(TimeUnit.SECONDS.toMillis(3) + " " + TimeUnit.MILLISECONDS.toSeconds(3999) + " " + TimeUnit.HOURS.toMinutes(2) + " " + TimeUnit.DAYS.toHours(1) + " " + TimeUnit.MINUTES.convert(7200, TimeUnit.SECONDS) + " " + TimeUnit.NANOSECONDS.toMicros(1500) + " " + TimeUnit.DAYS.toNanos(Long.MAX_VALUE) + " " + TimeUnit.valueOf("HOURS") + " " + TimeUnit.SECONDS.ordinal() + " " + TimeUnit.values().length);
    }
}
