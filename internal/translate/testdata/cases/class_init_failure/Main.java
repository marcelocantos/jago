package cases.class_init_failure;

/** A class whose static initialiser fails: the first and every later use. */
public class Main {
    static class BadRuntime {
        static int VAL = fail();
        static int fail() { throw new IllegalStateException("clinit boom"); }
        static int other = 5;
        static void touch() { System.out.println("touched"); }
        int field = 3;
    }

    static class BadError {
        static int VAL;
        static { if (true) throw new AssertionError("an error"); }
    }

    static class BadChecked {
        static Object o;
        static {
            if (true) {
                try {
                    throw new Exception("checked");
                } catch (Exception e) {
                    throw new RuntimeException("wrapped", e);
                }
            }
        }
    }

    static class BadNpe {
        static String s = null;
        static int n = s.length();
    }

    static class Dependent {
        static int d = BadRuntime.VAL + 1;
    }

    static class Fine {
        static int ok = 1;
    }

    enum BadEnum {
        A, B;
        static final int X = Integer.parseInt("not a number");
    }

    static String chain(Throwable t) {
        StringBuilder sb = new StringBuilder();
        for (Throwable c = t; c != null; c = c.getCause()) {
            if (sb.length() > 0) sb.append(" <- ");
            sb.append(c.getClass().getName()).append("(").append(c.getMessage()).append(")");
        }
        return sb.toString();
    }

    static void attempt(String label, Runnable r) {
        try {
            r.run();
            System.out.println(label + ": ok");
        } catch (Throwable t) {
            System.out.println(label + ": " + chain(t));
        }
    }

    public static void main(String[] args) {
        attempt("runtime-1", () -> System.out.println(BadRuntime.VAL));
        attempt("runtime-2", () -> System.out.println(BadRuntime.VAL));
        attempt("runtime-static-call", BadRuntime::touch);
        attempt("runtime-new", () -> new BadRuntime());
        attempt("runtime-other-field", () -> System.out.println(BadRuntime.other));
        attempt("error-1", () -> System.out.println(BadError.VAL));
        attempt("error-2", () -> System.out.println(BadError.VAL));
        attempt("checked-1", () -> System.out.println(BadChecked.o));
        attempt("checked-2", () -> System.out.println(BadChecked.o));
        attempt("npe-1", () -> System.out.println(BadNpe.n));
        attempt("npe-2", () -> System.out.println(BadNpe.n));
        attempt("dependent-1", () -> System.out.println(Dependent.d));
        attempt("dependent-2", () -> System.out.println(Dependent.d));
        attempt("fine", () -> System.out.println(Fine.ok));
        attempt("enum-1", () -> System.out.println(BadEnum.A));
        attempt("enum-2", () -> System.out.println(BadEnum.B));
        attempt("enum-values", () -> System.out.println(BadEnum.values().length));
        Thread t = new Thread(() -> attempt("other-thread", () -> System.out.println(BadRuntime.VAL)), "worker-1");
        t.start();
        try { t.join(); } catch (InterruptedException e) { }
        try {
            System.out.println(BadRuntime.VAL);
        } catch (Throwable e) {
            System.out.println("main-again: " + e.getClass().getName() + " hasCause=" + (e.getCause() != null));
            System.out.println("cause class=" + e.getCause().getClass().getName());
            System.out.println("cause msg=" + e.getCause().getMessage());
            System.out.println("cause cause=" + e.getCause().getCause());
        }
    }
}
