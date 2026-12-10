package cases.r2_col_map_views;

import java.util.LinkedHashMap;
import java.util.Map;

/** keySet and values removal, entry setValue, and an entry after the map changes. */
public class Main {
    public static void main(String[] args) {
        Map<String, Integer> m = new LinkedHashMap<>();
        m.put("a", 1);
        m.put("b", 2);
        m.put("c", 3);
        m.keySet().remove("b");
        System.out.println("keys " + m);
        m.values().remove(1);
        System.out.println("values " + m);
        var e = m.entrySet().iterator().next();
        Object prev = e.setValue(9);
        System.out.println("setValue " + prev + " " + m.get(e.getKey()) + " " + m);
        m.put("c", 4);
        System.out.println("after-put " + e.getKey() + "=" + e.getValue());
        m.remove("c");
        try {
            System.out.println("removed " + e.getValue());
        } catch (Throwable t) {
            System.out.println("removed " + t.getClass().getName());
        }
    }
}
