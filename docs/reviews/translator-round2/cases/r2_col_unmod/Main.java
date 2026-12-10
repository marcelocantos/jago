package cases.r2_col_unmod;

import java.util.ArrayList;
import java.util.Collections;
import java.util.List;
import java.util.Map;
import java.util.TreeMap;

/** Unmodifiable wrappers reject writes and follow later changes to the backing collection. */
public class Main {
    static String ex(Runnable r) {
        try { r.run(); return "ok"; }
        catch (Throwable t) { return t.getClass().getName(); }
    }

    public static void main(String[] args) {
        List<String> src = new ArrayList<>(List.of("a", "b"));
        List<String> u = Collections.unmodifiableList(src);
        System.out.println(u);
        System.out.println(ex(() -> u.add("c")));
        src.add("c");
        System.out.println("followed " + u);
        Map<String, Integer> tm = new TreeMap<>();
        tm.put("a", 1);
        Map<String, Integer> um = Collections.unmodifiableMap(tm);
        System.out.println(ex(() -> um.put("b", 2)));
        tm.put("b", 2);
        System.out.println("map " + um);
    }
}
