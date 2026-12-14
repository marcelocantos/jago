package cases.dispatch_reps;

import java.time.Clock;
import java.time.Instant;
import java.time.ZoneOffset;
import java.util.Objects;
import java.util.concurrent.atomic.AtomicInteger;
import java.util.concurrent.atomic.AtomicLong;
import java.util.concurrent.locks.ReentrantReadWriteLock;

public class Main {
    static int €total = 3;
    static int é() { return 4; }

    public boolean equals(Object other) {
        throw new IllegalStateException("called");
    }

    public static void main(String[] args) {
        Main obj = new Main();
        System.out.println(Objects.equals(obj, obj));
        System.out.println(€total + é());
        System.out.println(Clock.systemUTC().getClass().getName());
        System.out.println(Clock.fixed(Instant.EPOCH, ZoneOffset.UTC).getClass().getName());
        ReentrantReadWriteLock lock = new ReentrantReadWriteLock();
        System.out.println(lock.readLock().getClass().getName());
        System.out.println(lock.writeLock().getClass().getName());
        System.out.println(lock.readLock() == lock.readLock());
        Number i = new AtomicInteger(-3);
        Number l = new AtomicLong(4000000001L);
        System.out.println(i.longValue() + ":" + l.longValue());
        int n = 1;
        System.out.println(new int[n][n = 0].length);
        try {
            System.out.println(new int[0][-2].length);
        } catch (NegativeArraySizeException e) {
            System.out.println(e);
        }
    }
}
