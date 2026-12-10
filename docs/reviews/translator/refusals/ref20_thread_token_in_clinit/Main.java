package cases.ref20_thread_token_in_clinit;
public class Main {
    static final Object LOCK = new Object();
    static int x;
    static {
        synchronized (LOCK) {
            x = 42;
        }
    }
    public static void main(String[] args) { System.out.println(x); }
}
