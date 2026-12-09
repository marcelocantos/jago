package cases.exceptions_finally;

import java.util.ArrayList;
import java.util.List;

public class Main {
    static List<String> log = new ArrayList<>();

    static class Resource implements AutoCloseable {
        final String name;
        final boolean failOnClose;

        Resource(String name, boolean failOnClose) {
            this.name = name;
            this.failOnClose = failOnClose;
            log.add("open " + name);
        }

        void use(boolean fail) {
            log.add("use " + name);
            if (fail) {
                throw new IllegalStateException("use failed: " + name);
            }
        }

        @Override
        public void close() {
            log.add("close " + name);
            if (failOnClose) {
                throw new IllegalArgumentException("close failed: " + name);
            }
        }
    }

    static String twr(boolean failUse, boolean failClose) {
        try (Resource a = new Resource("a", false); Resource b = new Resource("b", failClose)) {
            a.use(false);
            b.use(failUse);
            return "done";
        } catch (IllegalStateException e) {
            String s = "caught " + e.getMessage();
            for (Throwable sup : e.getSuppressed()) {
                s += " suppressed " + sup.getMessage();
            }
            return s;
        } catch (IllegalArgumentException e) {
            return "close error " + e.getMessage() + " suppressed=" + e.getSuppressed().length;
        } finally {
            log.add("finally");
        }
    }

    static int order() {
        int x = 1;
        try {
            x = 2;
            return x;
        } finally {
            x = 3;
            log.add("finally x=" + x);
        }
    }

    static int[] orderRef() {
        int[] x = {1};
        try {
            x[0] = 2;
            return x;
        } finally {
            x[0] = 3;
        }
    }

    static String nestedFinally() {
        StringBuilder sb = new StringBuilder();
        try {
            try {
                sb.append("a");
                throw new RuntimeException("inner");
            } finally {
                sb.append("b");
                try {
                    sb.append("c");
                } finally {
                    sb.append("d");
                }
            }
        } catch (RuntimeException e) {
            sb.append("e:").append(e.getMessage());
        } finally {
            sb.append("f");
        }
        return sb.toString();
    }

    static String finallyThrows() {
        try {
            try {
                throw new IllegalStateException("first");
            } finally {
                throw new IllegalArgumentException("second");
            }
        } catch (RuntimeException e) {
            return e.getClass().getSimpleName() + ":" + e.getMessage();
        }
    }

    static String catchThrows() {
        try {
            try {
                throw new IllegalStateException("first");
            } catch (IllegalStateException e) {
                throw new UnsupportedOperationException("from catch: " + e.getMessage());
            } finally {
                log.add("after catch throw");
            }
        } catch (UnsupportedOperationException e) {
            return e.getMessage();
        }
    }

    static int loopFlow() {
        int sum = 0;
        outer:
        for (int i = 0; i < 4; i++) {
            for (int j = 0; j < 4; j++) {
                try {
                    if (j == 1) continue;
                    if (j == 3) continue outer;
                    if (i == 3) break outer;
                    sum += 10 * i + j;
                } finally {
                    sum += 1000;
                }
            }
        }
        return sum;
    }

    static String multiCatch(int kind) {
        try {
            switch (kind) {
                case 0: throw new IllegalStateException("state");
                case 1: throw new IllegalArgumentException("arg");
                case 2: throw new ArithmeticException("arith");
                default: return "none";
            }
        } catch (IllegalStateException | IllegalArgumentException e) {
            return "multi " + e.getMessage() + " " + (e instanceof RuntimeException);
        } catch (RuntimeException e) {
            return "runtime " + e.getMessage();
        }
    }

    static void checked() throws Exception {
        throw new java.io.IOException("io");
    }

    static String wrap() {
        try {
            checked();
            return "no";
        } catch (java.io.IOException e) {
            return "io:" + e.getMessage();
        } catch (Exception e) {
            return "other";
        }
    }

    static int deep(int n) {
        try {
            if (n == 0) {
                throw new IllegalStateException("bottom");
            }
            return deep(n - 1) + 1;
        } finally {
            log.add("unwind " + n);
        }
    }

    public static void main(String[] args) {
        System.out.println(twr(false, false));
        System.out.println(twr(true, false));
        System.out.println(twr(true, true));
        System.out.println(twr(false, true));
        System.out.println(log);
        log.clear();
        System.out.println(order() + " " + orderRef()[0]);
        System.out.println(nestedFinally());
        System.out.println(finallyThrows());
        System.out.println(catchThrows());
        System.out.println(loopFlow());
        System.out.println(multiCatch(0) + "|" + multiCatch(1) + "|" + multiCatch(2) + "|" + multiCatch(3));
        System.out.println(wrap());
        try {
            deep(3);
        } catch (IllegalStateException e) {
            System.out.println(e.getMessage());
        }
        System.out.println(log);
        Throwable t = new RuntimeException("top", new IllegalStateException("mid", new Error("root")));
        while (t != null) {
            System.out.println(t);
            t = t.getCause();
        }
        Exception ex = new Exception("with suppressed");
        ex.addSuppressed(new RuntimeException("s1"));
        ex.addSuppressed(new RuntimeException("s2"));
        System.out.println(ex.getSuppressed().length + " " + ex.getSuppressed()[1].getMessage());
        try {
            throw new Error("an error");
        } catch (Throwable th) {
            System.out.println(th + " " + (th instanceof Exception));
        }
        try {
            try {
                throw new RuntimeException("original");
            } catch (RuntimeException e) {
                throw e;
            }
        } catch (RuntimeException e) {
            System.out.println("rethrown " + e.getMessage());
        }
        try (Resource only = new Resource("only", false)) {
            only.use(false);
        }
        try (Resource n = null) {
            log.add("null resource body");
        }
        System.out.println(log);
    }
}
