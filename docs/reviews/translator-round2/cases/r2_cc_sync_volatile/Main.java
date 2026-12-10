package cases.r2_cc_sync_volatile;

/** synchronized increments and a volatile hand-off. */
public class Main {
    static int n;
    static volatile int flag;
    static int payload;

    static void bump() {
        synchronized (Main.class) {
            n++;
        }
    }

    public static void main(String[] args) throws Exception {
        Thread a = new Thread(() -> { for (int i = 0; i < 1000; i++) bump(); });
        Thread b = new Thread(() -> { for (int i = 0; i < 1000; i++) bump(); });
        a.start();
        b.start();
        a.join();
        b.join();
        System.out.println("n " + n);

        Thread writer = new Thread(() -> {
            payload = 7;
            flag = 1;
        });
        writer.start();
        while (flag == 0) {
            Thread.onSpinWait();
        }
        writer.join();
        System.out.println("flag " + flag + " payload " + payload);
    }
}
