package cases.maps_ordered;

import java.util.Comparator;
import java.util.LinkedHashMap;
import java.util.LinkedHashSet;
import java.util.Map;
import java.util.Set;
import java.util.TreeMap;
import java.util.TreeSet;

public class Main {
    public static void main(String[] args) {
        Map<String, Integer> lhm = new LinkedHashMap<>();
        lhm.put("zeta", 1);
        lhm.put("alpha", 2);
        lhm.put("mid", 3);
        lhm.put("zeta", 4);
        lhm.remove("alpha");
        lhm.put("alpha", 5);
        lhm.putIfAbsent("mid", 9);
        lhm.computeIfAbsent("new", k -> 6);
        lhm.merge("mid", 10, Integer::sum);
        System.out.println(lhm);
        System.out.println(lhm.keySet() + " " + lhm.values() + " " + lhm.entrySet());
        lhm.entrySet().removeIf(e -> e.getValue() > 10);
        System.out.println(lhm);
        lhm.replaceAll((k, v) -> v * k.length());
        System.out.println(lhm);
        lhm.forEach((k, v) -> System.out.print(k + "=" + v + ";"));
        System.out.println();
        System.out.println(lhm.getOrDefault("nope", -1) + " " + lhm.containsValue(20) + " " + lhm.containsKey("new"));
        Set<String> lhs = new LinkedHashSet<>();
        lhs.add("c");
        lhs.add("a");
        lhs.add("b");
        lhs.add("a");
        lhs.remove("c");
        lhs.add("c");
        System.out.println(lhs);
        TreeMap<String, Integer> tm = new TreeMap<>();
        tm.put("pear", 1);
        tm.put("apple", 2);
        tm.put("zebra", 3);
        tm.put("mango", 4);
        System.out.println(tm);
        System.out.println(tm.firstKey() + " " + tm.lastKey() + " " + tm.floorKey("n") + " " + tm.ceilingKey("n") + " " + tm.lowerKey("apple") + " " + tm.higherKey("zebra"));
        System.out.println(tm.headMap("mango") + " " + tm.tailMap("mango") + " " + tm.subMap("b", "q"));
        System.out.println(tm.firstEntry().getValue() + " " + tm.lastEntry().getKey() + " " + tm.descendingMap());
        System.out.println(tm.pollFirstEntry() + " " + tm);
        Map<String, Integer> byLength = new TreeMap<>(Comparator.comparing(String::length).thenComparing(Comparator.reverseOrder()));
        byLength.put("ccc", 1);
        byLength.put("a", 2);
        byLength.put("bb", 3);
        byLength.put("b", 4);
        byLength.put("aaa", 5);
        System.out.println(byLength);
        Map<Integer, String> ints = new TreeMap<>(Comparator.reverseOrder());
        ints.put(5, "five");
        ints.put(50, "fifty");
        ints.put(-5, "minus");
        System.out.println(ints);
        TreeSet<Integer> ts = new TreeSet<>();
        for (int v : new int[] {5, 1, 9, 3, 7, 3}) {
            ts.add(v);
        }
        System.out.println(ts + " " + ts.first() + " " + ts.last() + " " + ts.floor(4) + " " + ts.ceiling(4) + " " + ts.headSet(5) + " " + ts.tailSet(5) + " " + ts.descendingSet());
        try {
            tm.put(null, 1);
        } catch (NullPointerException e) {
            System.out.println("null key rejected");
        }
        try {
            new TreeMap<Object, Integer>().put(new Object(), 1);
        } catch (ClassCastException e) {
            System.out.println("not comparable");
        }
        Map<String, Integer> copy = new TreeMap<>(lhm);
        System.out.println(copy + " " + copy.equals(lhm) + " " + (copy.hashCode() == lhm.hashCode()));
    }
}
