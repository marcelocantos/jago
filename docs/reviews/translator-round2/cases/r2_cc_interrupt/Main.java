package cases.r2_cc_interrupt;

/** interrupt unblocks sleep; join waits for that thread. */
public class Main {
    public static void main(String[] args) throws Exception {
        String[] got = {""};
        Thread t = new Thread(() -> {
            try {
                Thread.sleep(30_000);
                got[0] = "slept";
            } catch (InterruptedException e) {
                got[0] = "interrupted";
            }
        });
        t.start();
        while (!t.isAlive()) {
            Thread.onSpinWait();
        }
        t.interrupt();
        t.join();
        System.out.println(got[0] + " alive=" + t.isAlive());
    }
}
