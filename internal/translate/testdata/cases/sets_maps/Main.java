package cases.sets_maps;

import java.util.AbstractMap;
import java.util.ArrayList;
import java.util.Collections;
import java.util.HashMap;
import java.util.HashSet;
import java.util.Iterator;
import java.util.LinkedHashMap;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.TreeMap;
import java.util.TreeSet;

public class Main {
    record Key(String a, int b) {
    }

    public static void main(String[] args) {
        Set<Integer> evens = new HashSet<>();
        Set<Integer> squares = new LinkedHashSet<>();
        for (int i = 0; i < 40; i++) {
            if (i % 2 == 0) {
                evens.add(i * 7 % 50);
            }
            squares.add(i * i % 31);
        }
        Set<Integer> union = new TreeSet<>(evens);
        union.addAll(squares);
        Set<Integer> inter = new HashSet<>(evens);
        inter.retainAll(squares);
        Set<Integer> diff = new LinkedHashSet<>(squares);
        diff.removeAll(evens);
        System.out.println(evens + " " + squares + " " + union + " " + inter + " " + diff + " " + evens.size() + squares.size() + " " + evens.containsAll(inter) + " " + Collections.disjoint(diff, evens) + " " + new HashSet<>(squares).equals(squares) + " " + squares.equals(new TreeSet<>(squares)) + " " + (evens.hashCode() == new TreeSet<>(evens).hashCode()) + " " + evens.add(0) + evens.add(-1) + evens.remove(-1) + evens.remove(-99) + " " + evens.contains(null));
        Set<String> words = new HashSet<>(List.of("delta", "alpha", "charlie", "bravo", "echo", "foxtrot", "golf", "hotel", "india", "juliet", "kilo", "lima", "mike"));
        Iterator<String> it = words.iterator();
        int removed = 0;
        while (it.hasNext()) {
            if (it.next().length() == 4) {
                it.remove();
                removed++;
            }
        }
        words.removeIf(w -> w.startsWith("f"));
        System.out.println(words + " " + removed + " " + words.stream().sorted().findFirst().get() + " " + Set.of(1).contains(1) + " " + Set.copyOf(List.of(1, 1, 2)).size() + " " + Collections.unmodifiableSet(words).size() + " " + Collections.emptySet().isEmpty() + " " + new TreeSet<>(words).first());

        Map<String, Integer> hm = new HashMap<>();
        Map<String, Integer> lhm = new LinkedHashMap<>();
        Map<String, Integer> tm = new TreeMap<>(Collections.reverseOrder());
        for (String w : "the quick brown fox jumps over the lazy dog and the cat".split(" ")) {
            hm.merge(w, 1, Integer::sum);
            lhm.merge(w, 1, Integer::sum);
            tm.merge(w, 1, Integer::sum);
        }
        System.out.println(hm + " " + lhm + " " + tm + " " + hm.equals(lhm) + lhm.equals(tm) + " " + (hm.hashCode() == tm.hashCode()) + " " + hm.keySet().equals(tm.keySet()) + " " + new ArrayList<>(lhm.values()) + " " + lhm.entrySet().iterator().next() + " " + hm.containsKey("fox") + hm.containsValue(3) + hm.containsValue(9));
        lhm.put("the", 99);
        lhm.remove("quick");
        lhm.put("quick", 1);
        lhm.putIfAbsent("zebra", 5);
        lhm.keySet().removeIf(k -> k.length() == 3 && !k.equals("the"));
        lhm.values().removeIf(v -> v == 5);
        lhm.entrySet().removeIf(e -> e.getKey().startsWith("j"));
        for (Map.Entry<String, Integer> e : lhm.entrySet()) {
            e.setValue(e.getValue() * 2);
        }
        lhm.replaceAll((k, v) -> k.length() + v);
        System.out.println(lhm + " " + lhm.getOrDefault("nope", -1) + " " + lhm.remove("the") + lhm.remove("the") + " " + lhm.keySet() + " " + lhm.values());
        Map<Key, List<String>> byKey = new HashMap<>();
        byKey.computeIfAbsent(new Key("a", 1), k -> new ArrayList<>()).add("first");
        byKey.computeIfAbsent(new Key("a", 1), k -> new ArrayList<>()).add("second");
        byKey.computeIfAbsent(new Key("b", 2), k -> new ArrayList<>()).add("third");
        byKey.computeIfPresent(new Key("b", 2), (k, v) -> v.isEmpty() ? null : List.of("replaced"));
        byKey.compute(new Key("c", 3), (k, v) -> v == null ? new ArrayList<>(List.of("new")) : v);
        byKey.computeIfPresent(new Key("zz", 0), (k, v) -> v);
        Map<String, Integer> sorted = new TreeMap<>();
        for (Map.Entry<Key, List<String>> e : byKey.entrySet()) {
            sorted.put(e.getKey().a() + e.getKey().b(), e.getValue().size());
        }
        Map.Entry<String, Integer> entry = Map.entry("k", 1);
        Map.Entry<String, Integer> simple = new AbstractMap.SimpleEntry<>("k", 1);
        Map<String, Integer> ofEntries = new TreeMap<>(Map.ofEntries(Map.entry("x", 1), Map.entry("y", 2)));
        Map<String, Integer> copy = Map.copyOf(ofEntries);
        System.out.println(sorted + " " + byKey.get(new Key("a", 1)) + " " + byKey.containsKey(new Key("a", 2)) + " " + entry + " " + entry.equals(simple) + " " + (entry.hashCode() == simple.hashCode()) + " " + entry.getKey() + entry.getValue() + " " + ofEntries + " " + copy.equals(ofEntries) + " " + Collections.unmodifiableMap(ofEntries).get("x") + " " + new HashMap<>(ofEntries).equals(ofEntries) + " " + Collections.singletonMap("s", 1) + " " + Map.of().isEmpty());
        for (String op : new String[] {"immutable put", "immutable remove", "entry set", "null key of", "unmodifiable", "treemap null"}) {
            try {
                switch (op) {
                    case "immutable put" -> Map.of("a", 1).put("b", 2);
                    case "immutable remove" -> copy.remove("x");
                    case "entry set" -> entry.setValue(5);
                    case "null key of" -> Map.of(null, 1);
                    case "unmodifiable" -> Collections.unmodifiableMap(hm).clear();
                    default -> new TreeMap<String, Integer>().put(null, 1);
                }
                System.out.println(op + ": ok");
            } catch (UnsupportedOperationException | NullPointerException e) {
                System.out.println(op + ": " + e.getClass().getSimpleName());
            }
        }
    }
}
