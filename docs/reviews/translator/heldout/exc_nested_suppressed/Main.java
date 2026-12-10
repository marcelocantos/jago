package cases.exc_nested_suppressed;

import java.util.*;

public class Main {
    static final List<String> LOG = new ArrayList<>();

    static class Res implements AutoCloseable {
        final String name;
        final boolean throwOnClose;
        Res(String name, boolean throwOnInit, boolean throwOnClose) {
            this.name = name;
            this.throwOnClose = throwOnClose;
            LOG.add("open:" + name);
            if (throwOnInit) throw new IllegalStateException("init:" + name);
        }
        @Override public void close() {
            LOG.add("close:" + name);
            if (throwOnClose) throw new IllegalArgumentException("close:" + name);
        }
    }

    static String describe(Throwable t) {
        StringBuilder sb = new StringBuilder();
        sb.append(t.getClass().getSimpleName()).append("(").append(t.getMessage()).append(")");
        Throwable[] sup = t.getSuppressed();
        if (sup.length > 0) {
            sb.append("[sup:");
            for (int i = 0; i < sup.length; i++) {
                if (i > 0) sb.append(",");
                sb.append(sup[i].getClass().getSimpleName()).append("(").append(sup[i].getMessage()).append(")");
            }
            sb.append("]");
        }
        return sb.toString();
    }

    public static void main(String[] args) {
        // 1. 3 resources reverse close order + body & close suppressed exceptions
        LOG.clear();
        try (Res r1 = new Res("r1", false, true);
             Res r2 = new Res("r2", false, false);
             Res r3 = new Res("r3", false, true)) {
            LOG.add("body");
            throw new RuntimeException("bodyErr");
        } catch (RuntimeException e) {
            System.out.println("twr1: " + describe(e) + " log=" + LOG);
        }

        // 2. Resource #2 fails during init -> only r1 is closed, close exception suppressed
        LOG.clear();
        try (Res r1 = new Res("r1", false, true);
             Res r2 = new Res("r2", true, true)) {
            LOG.add("unreachable");
        } catch (RuntimeException e) {
            System.out.println("twr2: " + describe(e) + " log=" + LOG);
        }

        // 3. Null resource in try-with-resources: must NOT call close, no NPE
        LOG.clear();
        try (Res r1 = null; Res r2 = new Res("r2", false, false)) {
            LOG.add("nullResBody");
        }
        System.out.println("twr3: log=" + LOG);

        // 4. Multi-catch and nested rethrow
        for (int k = 0; k < 2; k++) {
            try {
                try {
                    if (k == 0) throw new IllegalArgumentException("ia");
                    throw new IllegalStateException("is");
                } catch (IllegalArgumentException | IllegalStateException e) {
                    System.out.println("multi(" + k + "): " + e.getClass().getSimpleName() + ":" + e.getMessage());
                    throw e;
                } finally {
                    System.out.println("inner-finally(" + k + ")");
                }
            } catch (RuntimeException e) {
                System.out.println("outer-catch(" + k + "): " + e.getMessage());
            }
        }
    }
}
