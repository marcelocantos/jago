package cases.col_linked_hashmap;

import java.util.*;

public class Main {
    public static void main(String[] args) {
        // Insertion order: re-inserting existing key does NOT move it
        LinkedHashMap<String, Integer> ins = new LinkedHashMap<>();
        ins.put("c", 1);
        ins.put("a", 2);
        ins.put("b", 3);
        ins.put("a", 20);
        System.out.println("ins=" + ins);
        ins.remove("a");
        ins.put("a", 200);
        System.out.println("ins-readd=" + ins);

        // Access order: get, put (update), getOrDefault, compute move entry to end
        LinkedHashMap<String, Integer> acc = new LinkedHashMap<>(16, 0.75f, true);
        acc.put("a", 1);
        acc.put("b", 2);
        acc.put("c", 3);
        acc.put("d", 4);
        System.out.println("acc-init=" + acc);
        acc.get("b");
        System.out.println("acc-get(b)=" + acc);
        acc.put("a", 10);
        System.out.println("acc-put(a)=" + acc);
        acc.getOrDefault("c", 0);
        System.out.println("acc-getOrDef(c)=" + acc);
        acc.compute("d", (k, v) -> v + 1);
        System.out.println("acc-compute(d)=" + acc);
        acc.containsKey("b"); // containsKey does NOT reorder!
        System.out.println("acc-containsKey(b)=" + acc);

        // LinkedHashSet
        LinkedHashSet<String> lhs = new LinkedHashSet<>();
        lhs.add("z"); lhs.add("a"); lhs.add("m"); lhs.add("a");
        System.out.println("lhs=" + lhs);
    }
}
