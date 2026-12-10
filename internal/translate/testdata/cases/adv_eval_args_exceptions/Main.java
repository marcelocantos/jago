package cases.adv_eval_args_exceptions;

// An exception in a later argument: the earlier arguments were evaluated,
// the method is not called, and a null receiver is found only after the
// arguments (JLS 15.12.4).
public class Main {
    static StringBuilder log = new StringBuilder();
    String name = "o";
    String m(int a, int b) { log.append("call"); return name + a + b; }
    static int ok(int v) { log.append("ok" + v + " "); return v; }
    static int boom() { log.append("boom "); throw new IllegalStateException("boom"); }

    public static void main(String[] args) {
        Main o = new Main();
        try { o.m(ok(1), boom()); } catch (IllegalStateException e) { System.out.println(log + e.getMessage()); }
        log.setLength(0);
        Main n = null;
        try { n.m(ok(1), ok(2)); } catch (NullPointerException e) { System.out.println(log + "NPE"); }
        log.setLength(0);
        try { System.out.println(ok(1) / (ok(0))); } catch (ArithmeticException e) { System.out.println(log + e.getMessage()); }
        log.setLength(0);
        int[] a = null;
        try { int x = a[ok(3)]; } catch (NullPointerException e) { System.out.println(log + "NPE array"); }
        log.setLength(0);
        Object s = "x";
        try { Integer i = (Integer) s; } catch (ClassCastException e) { System.out.println("CCE " + e.getMessage()); }
        try { new int[ok(-1)].clone(); } catch (NegativeArraySizeException e) { System.out.println(log + e.getMessage()); }
    }
}
