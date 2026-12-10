package cases.r2_col_listof_copyof;

import java.util.ArrayList;
import java.util.List;

/** List.of and List.copyOf reject null and mutation. */
public class Main {
    static String ex(Runnable r) {
        try {
            r.run();
            return "ok";
        } catch (Throwable t) {
            String msg = t.getMessage();
            return t.getClass().getName() + ":" + (msg == null ? "" : msg);
        }
    }

    public static void main(String[] args) {
        List<String> of = List.of("a", "b");
        System.out.println(of);
        System.out.println(ex(() -> of.set(0, "z")));
        System.out.println(ex(() -> of.add("c")));
        System.out.println(ex(() -> List.of("a", null)));
        List<String> withNull = new ArrayList<>();
        withNull.add("a");
        withNull.add(null);
        System.out.println(ex(() -> List.copyOf(withNull)));
        System.out.println(ex(() -> List.copyOf(null)));
        List<String> src = new ArrayList<>(List.of("x", "y"));
        List<String> copy = List.copyOf(src);
        src.set(0, "z");
        System.out.println(copy + " " + src);
        System.out.println(ex(() -> copy.add("q")));
    }
}
