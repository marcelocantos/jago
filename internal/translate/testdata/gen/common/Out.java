package gen.common;

/**
 * The trace. Every operation is a line "#n name args"; what it
 * returned is "  -> value", what it threw is "  !! class: message",
 * the state after it "  = state". The Go test reports the first line
 * where the translated program's trace leaves the JVM's, with the
 * operation line above it.
 */
public final class Out {
    private static int count;
    private static final StringBuilder buf = new StringBuilder();

    private Out() {
    }

    public static void op(String what) {
        // Flushed at every operation, so that a translated program that
        // dies on something that is not a Java exception still shows
        // where.
        flush();
        count++;
        line("#" + count + " " + what);
    }

    public static void val(Object v) {
        line("  -> " + v);
    }

    public static void val(String label, Object v) {
        line("  " + label + " " + v);
    }

    public static void ex(Throwable t) {
        line("  !! " + t.getClass().getName() + ": " + t.getMessage());
    }

    public static void state(Object s) {
        line("  = " + s);
    }

    public static void line(String s) {
        buf.append(s).append('\n');
        if (buf.length() > 1 << 16) {
            flush();
        }
    }

    public static void flush() {
        System.out.print(buf.toString());
        buf.setLength(0);
    }
}
