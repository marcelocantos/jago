package cases.exceptions_more;

import java.util.ArrayList;
import java.util.List;

public class Main {
    static class AppException extends Exception {
        final int code;

        AppException(String message, int code) {
            super(message);
            this.code = code;
        }

        AppException(String message, Throwable cause) {
            super(message, cause);
            this.code = -1;
        }
    }

    static class NotFound extends AppException {
        NotFound(String what) {
            super(what + " not found", 404);
        }

        @Override
        public String getMessage() {
            return "[" + code + "] " + super.getMessage();
        }
    }

    static class Fatal extends RuntimeException {
        Fatal(Throwable cause) {
            super(cause);
        }
    }

    static class Resource implements AutoCloseable {
        final String name;
        final List<String> log;
        final boolean failOnClose;

        Resource(String name, List<String> log, boolean failOnClose) {
            this.name = name;
            this.log = log;
            this.failOnClose = failOnClose;
            log.add("open " + name);
        }

        void use(boolean fail) throws AppException {
            log.add("use " + name);
            if (fail) {
                throw new AppException("use failed: " + name, 500);
            }
        }

        @Override
        public void close() throws AppException {
            log.add("close " + name);
            if (failOnClose) {
                throw new AppException("close failed: " + name, 501);
            }
        }
    }

    static int finallyOverrides() {
        try {
            throw new IllegalStateException("lost");
        } finally {
            return 7;
        }
    }

    static int finallyOrder(List<String> log) {
        int x = 1;
        try {
            log.add("try");
            return x;
        } finally {
            x = 99;
            log.add("finally " + x);
        }
    }

    static String nested(int mode, List<String> log) {
        try {
            try {
                if (mode == 1) {
                    throw new NotFound("thing");
                }
                if (mode == 2) {
                    throw new ArithmeticException("math");
                }
                if (mode == 3) {
                    Object o = "s";
                    Integer i = (Integer) o;
                    log.add("cast ok " + i);
                }
                return "none";
            } catch (NotFound e) {
                log.add("inner caught " + e.code);
                throw new Fatal(e);
            } finally {
                log.add("inner finally");
            }
        } catch (Fatal e) {
            return "fatal<-" + e.getCause().getMessage() + " / " + e.getMessage();
        } catch (ArithmeticException | ClassCastException e) {
            return "multi:" + e.getClass().getSimpleName();
        } catch (Exception e) {
            return "other";
        } finally {
            log.add("outer finally " + mode);
        }
    }

    static void resources(boolean failUse, boolean failCloseA, boolean failCloseB, List<String> log) {
        try (Resource a = new Resource("a", log, failCloseA); Resource b = new Resource("b", log, failCloseB)) {
            a.use(false);
            b.use(failUse);
            log.add("body done");
        } catch (AppException e) {
            StringBuilder sb = new StringBuilder("caught " + e.getMessage() + " code=" + e.code);
            for (Throwable s : e.getSuppressed()) {
                sb.append(" suppressed=").append(s.getMessage());
            }
            log.add(sb.toString());
        } finally {
            log.add("finally");
        }
    }

    static int depth(int n) {
        try {
            if (n == 0) {
                throw new UnsupportedOperationException("bottom");
            }
            return depth(n - 1) + 1;
        } finally {
            if (n == 2) {
                trace.add("unwinding 2");
            }
        }
    }

    static final List<String> trace = new ArrayList<>();

    static void rethrow(Exception e) throws Exception {
        try {
            throw e;
        } catch (RuntimeException r) {
            trace.add("runtime:" + r.getMessage());
            throw r;
        } catch (Exception x) {
            trace.add("checked:" + x.getMessage());
            throw new AppException("wrapped", x);
        }
    }

    public static void main(String[] args) {
        List<String> log = new ArrayList<>();
        System.out.println(finallyOverrides() + " " + finallyOrder(log) + " " + log);
        for (int mode = 0; mode <= 3; mode++) {
            log.clear();
            System.out.println(nested(mode, log) + " " + log);
        }
        boolean[][] combos = {{false, false, false}, {true, false, false}, {false, true, false}, {true, true, true}, {false, true, true}};
        for (boolean[] c : combos) {
            log.clear();
            resources(c[0], c[1], c[2], log);
            System.out.println(log);
        }
        try {
            depth(4);
        } catch (UnsupportedOperationException e) {
            System.out.println(e.getMessage() + " " + trace);
        }
        trace.clear();
        for (Exception e : new Exception[] {new IllegalArgumentException("iae"), new AppException("app", 1), new NotFound("x")}) {
            try {
                rethrow(e);
            } catch (AppException a) {
                System.out.println("app: " + a.getMessage() + " cause=" + (a.getCause() == null ? null : a.getCause().getMessage()) + " code=" + a.code + " " + (a.getCause() == e));
            } catch (Exception other) {
                System.out.println("other: " + other.getMessage() + " " + (other == e));
            }
        }
        System.out.println(trace);
        Throwable chain = new Fatal(new AppException("middle", new IllegalStateException("root")));
        StringBuilder sb = new StringBuilder();
        for (Throwable t = chain; t != null; t = t.getCause()) {
            sb.append(t.getClass().getSimpleName()).append('(').append(t.getMessage()).append(")>");
        }
        Exception withCause = new Exception("late");
        withCause.initCause(new Error("an error"));
        RuntimeException suppressing = new RuntimeException("main");
        suppressing.addSuppressed(new Exception("s1"));
        suppressing.addSuppressed(new Exception("s2"));
        System.out.println(sb + " " + chain + " | " + withCause.getCause() + " | " + suppressing.getSuppressed().length + suppressing.getSuppressed()[1].getMessage() + " | " + new NotFound("z") + " | " + new NotFound("z").getLocalizedMessage() + " | " + new Exception().getMessage() + " " + new Exception((String) null) + " " + new RuntimeException(new Exception("inner")).getMessage() + " " + (chain instanceof RuntimeException) + (chain.getCause() instanceof Exception));
        try {
            Object o = null;
            synchronized (Main.class) {
                o.hashCode();
            }
        } catch (NullPointerException e) {
            System.out.println("npe in synchronized");
        }
        try {
            throw new Error("custom error");
        } catch (Throwable t) {
            System.out.println(t + " " + (t instanceof Exception));
        }
        int[] data = {1, 2, 3};
        int i = 0;
        try {
            while (true) {
                data[i++] *= 2;
            }
        } catch (ArrayIndexOutOfBoundsException e) {
            System.out.println(i + " " + data[2] + " " + e.getMessage());
        }
        try {
            System.out.println(10 / (data.length - 3));
        } catch (ArithmeticException e) {
            System.out.println(e.getMessage() + " " + (5 % 3) + " " + (5.0 / 0));
        }
        try {
            throw null;
        } catch (NullPointerException e) {
            System.out.println("throw null: " + e.getMessage());
        }
        try {
            throw new ClassCastException("explicit " + data.length);
        } catch (ClassCastException e) {
            System.out.println(e.getMessage() + " | " + e);
        }
    }
}
