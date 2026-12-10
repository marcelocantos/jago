package cases.fair_locks;

import java.util.concurrent.Semaphore;
import java.util.concurrent.locks.ReentrantLock;
import java.util.concurrent.locks.ReentrantReadWriteLock;

/** Fair locks and semaphores are refused; the constant false and the default are not (D60). */
public class Main {
    static final boolean FAIR = true;
    static final boolean UNFAIR = false;

    static void refused(boolean runtime) {
        new ReentrantLock(true);
        new ReentrantReadWriteLock(true);
        new Semaphore(2, true);
        new ReentrantLock(FAIR);
        new ReentrantLock(runtime);
        new Semaphore(1, runtime);
    }

    static void accepted() {
        new ReentrantLock();
        new ReentrantLock(false);
        new ReentrantLock(UNFAIR);
        new ReentrantReadWriteLock(false);
        new ReentrantReadWriteLock();
        new Semaphore(2, false);
        new Semaphore(2);
    }

    public static void main(String[] args) {
        accepted();
        System.out.println("accepted");
    }
}
