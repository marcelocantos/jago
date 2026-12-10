package cases.r2_cc_threadlocal;

/** A child thread does not see the parent's ThreadLocal, and remove clears it. */
public class Main {
    public static void main(String[] args) throws Exception {
        ThreadLocal<String> tl = new ThreadLocal<>();
        tl.set("main");
        String[] child = {"unset"};
        Thread t = new Thread(() -> {
            Object v = tl.get();
            child[0] = v == null ? "null" : v.toString();
            tl.set("child");
        });
        t.start();
        t.join();
        System.out.println("child " + child[0] + " main " + tl.get());
        tl.remove();
        System.out.println("removed " + tl.get());
        ThreadLocal<String> init = ThreadLocal.withInitial(() -> "seed");
        System.out.println("seed " + init.get());
    }
}
