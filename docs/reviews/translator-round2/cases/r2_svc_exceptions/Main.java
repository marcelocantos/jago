package cases.r2_svc_exceptions;

/** Cause, suppressed, and a checked exception thrown from a lambda. */
public class Main {
    static class AppEx extends Exception {
        AppEx(String m, Throwable c) { super(m, c); }
        AppEx(String m) { super(m); }
    }
    interface Work { int run() throws AppEx; }

    public static void main(String[] args) {
        try {
            throw new IllegalStateException("outer", new IllegalArgumentException("inner"));
        } catch (IllegalStateException e) {
            System.out.println(e.getMessage() + " " + e.getCause().getClass().getSimpleName() + " " + e.getCause().getMessage());
        }
        Exception e = new Exception("main");
        e.addSuppressed(new IllegalStateException("sup"));
        System.out.println(e.getSuppressed().length + " " + e.getSuppressed()[0].getMessage());
        Work w = () -> { throw new AppEx("from-lambda", new IllegalStateException("why")); };
        try {
            System.out.println(w.run());
        } catch (AppEx ex) {
            System.out.println(ex.getMessage() + " " + ex.getCause().getMessage());
        }
    }
}
