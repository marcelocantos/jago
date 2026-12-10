package cases.r2_clinit_cycle_fail;

/** A static cycle, then a failed initialiser and the retry's cause chain. */
public class Main {
    static class A {
        static int a = B.b + 1;
        static { System.out.println("A"); }
    }
    static class B {
        static int b = A.a + 1;
        static { System.out.println("B"); }
    }
    static class Bad {
        static { if (true) throw new IllegalStateException("boom"); }
        static int v = 1;
    }
    interface BadI {
        int X = boom();
        static int boom() { throw new ArithmeticException("iface"); }
    }

    static String chain(Throwable t) {
        StringBuilder sb = new StringBuilder();
        while (t != null) {
            if (sb.length() > 0) sb.append(">");
            sb.append(t.getClass().getName());
            t = t.getCause();
        }
        return sb.toString();
    }

    public static void main(String[] args) {
        System.out.println("cycle " + A.a + " " + B.b);
        try {
            System.out.println(Bad.v);
        } catch (Throwable t) {
            System.out.println("first " + chain(t));
        }
        try {
            System.out.println(Bad.v);
        } catch (Throwable t) {
            System.out.println("second " + chain(t));
        }
        try {
            System.out.println(BadI.X);
        } catch (Throwable t) {
            System.out.println("iface1 " + chain(t));
        }
        try {
            System.out.println(BadI.X);
        } catch (Throwable t) {
            System.out.println("iface2 " + chain(t));
        }
    }
}
