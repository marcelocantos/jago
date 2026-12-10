package cases.r2_fmt_index_bad;

/** Argument indexes, the previous-argument flag, and bad format strings. */
public class Main {
    static String ex(Runnable r) {
        try { r.run(); return "ok"; }
        catch (Throwable t) {
            String m = t.getMessage();
            return t.getClass().getName() + ":" + (m == null ? "" : m);
        }
    }

    public static void main(String[] args) {
        System.out.println(String.format("%2$s %1$s %<s", "a", "b"));
        System.out.println(String.format("%1$d %1$d", 7));
        System.out.println(ex(() -> String.format("%")));
        System.out.println(ex(() -> String.format("%d", "a")));
        System.out.println(ex(() -> String.format("%2$d", 1)));
        System.out.println(ex(() -> String.format("%.", "a")));
        System.out.println(ex(() -> String.format("%c", -1)));
        System.out.println(ex(() -> String.format("%c", Integer.MAX_VALUE)));
    }
}
