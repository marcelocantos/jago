package cases.tree_entry_type;

import java.util.Collections;
import java.util.HashMap;
import java.util.Map;
import java.util.TreeSet;

public class Main {
    public static void main(String[] args) {
        Map<String, String> base = new HashMap<>();
        base.put("a", "b");
        try {
            new TreeSet<>(Collections.unmodifiableMap(base).entrySet());
        } catch (ClassCastException e) {
            System.out.println(e.getMessage());
        }
    }
}
