package cases.col_immutable_of;

import java.util.*;

public class Main {
    static void expect(String label, Runnable r) {
        try {
            r.run();
            System.out.println(label + ": NO THROW");
        } catch (Throwable t) {
            System.out.println(label + ": " + t.getClass().getSimpleName());
        }
    }

    public static void main(String[] args) {
        List<String> list = List.of("a", "b", "c");
        Set<String> set = Set.of("x", "y");
        Map<String, Integer> map = Map.of("k1", 1, "k2", 2);

        System.out.println("list=" + list + " size=" + list.size() + " containsNull=" + list.contains(null));
        System.out.println("set size=" + set.size() + " containsX=" + set.contains("x"));
        System.out.println("map size=" + map.size() + " getK1=" + map.get("k1"));

        // Null checks on contains/get in Set.of and Map.of (JVM throws NPE!)
        expect("set.contains(null)", () -> set.contains(null));
        expect("map.containsKey(null)", () -> map.containsKey(null));
        expect("map.containsValue(null)", () -> map.containsValue(null));
        expect("map.get(null)", () -> map.get(null));

        // Null elements/keys/values on construction
        expect("List.of(null)", () -> List.of((String) null));
        expect("Set.of(null)", () -> Set.of((String) null));
        expect("Map.of(null,1)", () -> Map.of(null, 1));
        expect("Map.of(k,null)", () -> Map.of("k", null));

        // Duplicate elements/keys
        expect("Set.of(dup)", () -> Set.of("a", "a"));
        expect("Map.of(dup)", () -> Map.of("k", 1, "k", 2));

        // Mutation attempts
        expect("list.add", () -> list.add("d"));
        expect("list.set", () -> list.set(0, "z"));
        expect("list.remove", () -> list.remove(0));
        expect("list.sort", () -> list.sort(null));
        expect("set.add", () -> set.add("z"));
        expect("set.clear", () -> set.clear());
        expect("map.put", () -> map.put("k3", 3));
        expect("map.remove", () -> map.remove("k1"));

        // copyOf
        List<String> src = new ArrayList<>(Arrays.asList("p", "q"));
        List<String> cp = List.copyOf(src);
        src.add("r");
        System.out.println("copyOf isolated=" + cp);
        expect("copyOf.add", () -> cp.add("s"));
    }
}
