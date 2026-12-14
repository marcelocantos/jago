package cases.atomic_join;

// Thread.join must observe and clear an interrupt when the target is alive.
// Joining the current thread removes the race with the target exiting.
public class Main {
    public static void main(String[] args) {
        Thread self = Thread.currentThread();
        self.interrupt();
        try {
            self.join();
            System.out.println("returned");
        } catch (InterruptedException expected) {
            System.out.println("interrupted");
        }
        System.out.println(Thread.interrupted());
    }
}
