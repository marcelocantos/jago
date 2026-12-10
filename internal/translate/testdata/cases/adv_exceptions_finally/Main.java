package cases.adv_exceptions_finally;

// try/finally: a return in finally discards the exception; a finally that
// throws replaces the original; try-with-resources closes in reverse order
// and suppresses close's exceptions; a catch that rethrows runs finally.
public class Main {
    static StringBuilder log = new StringBuilder();
    @SuppressWarnings("finally")
    static int swallow() { try { throw new RuntimeException("lost"); } finally { return 3; } }
    static void replace() { try { throw new RuntimeException("first"); } finally { throw new IllegalStateException("second"); } }
    static class Res implements AutoCloseable {
        final String n; final boolean fail;
        Res(String n, boolean fail) { this.n = n; this.fail = fail; log.append("open " + n + " "); }
        public void close() { log.append("close " + n + " "); if (fail) throw new IllegalArgumentException("close " + n); }
    }
    static int counter() {
        int i = 0;
        try { i = 1; return i; } finally { i = 99; log.append("finally sees " + i + " "); }
    }

    public static void main(String[] args) {
        System.out.println(swallow());
        try { replace(); } catch (RuntimeException e) { System.out.println(e.getMessage()); }
        try (Res a = new Res("a", true); Res b = new Res("b", true)) {
            throw new UnsupportedOperationException("body");
        } catch (UnsupportedOperationException e) {
            System.out.println(log + "| " + e.getMessage() + " suppressed " + e.getSuppressed().length + " " + e.getSuppressed()[0].getMessage() + " " + e.getSuppressed()[1].getMessage());
        }
        log.setLength(0);
        try (Res a = new Res("x", true)) {
            log.append("body ");
        } catch (IllegalArgumentException e) {
            System.out.println(log + "| " + e.getMessage());
        }
        log.setLength(0);
        System.out.println(counter() + " " + log);
        outer:
        for (int i = 0; i < 3; i++) {
            try { if (i == 1) continue outer; if (i == 2) break outer; } finally { System.out.print("f" + i + " "); }
        }
        System.out.println();
    }
}
