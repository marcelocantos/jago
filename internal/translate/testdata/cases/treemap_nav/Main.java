package cases.treemap_nav;

import java.util.Comparator;
import java.util.Map;
import java.util.NavigableMap;
import java.util.NavigableSet;
import java.util.SortedMap;
import java.util.TreeMap;
import java.util.TreeSet;

public class Main {
    public static void main(String[] args) {
        TreeMap<Integer, String> m = new TreeMap<>();
        for (int k : new int[] {50, 20, 80, 10, 30, 70, 90, 60}) {
            m.put(k, "v" + k);
        }
        System.out.println(m + " " + m.firstKey() + " " + m.lastKey() + " " + m.firstEntry() + " " + m.lastEntry().getValue() + " " + m.floorKey(55) + " " + m.ceilingKey(55) + " " + m.lowerKey(50) + " " + m.higherKey(50) + " " + m.floorKey(5) + " " + m.ceilingKey(95) + " " + m.floorEntry(50) + " " + m.higherEntry(90) + " " + m.lowerEntry(10) + " " + m.ceilingEntry(61).getKey());
        System.out.println(m.headMap(50) + " " + m.headMap(50, true) + " " + m.tailMap(70) + " " + m.tailMap(70, false) + " " + m.subMap(20, 70) + " " + m.subMap(20, false, 70, true) + " " + m.descendingMap() + " " + m.descendingKeySet() + " " + m.navigableKeySet().first() + " " + m.keySet() + " " + m.values());
        SortedMap<Integer, String> head = m.headMap(40);
        NavigableMap<Integer, String> desc = m.descendingMap();
        System.out.println(head.size() + " " + head.firstKey() + " " + head.lastKey() + " " + desc.firstKey() + " " + desc.headMap(60) + " " + desc.firstEntry() + " " + m.pollFirstEntry() + " " + m.pollLastEntry() + " " + m.size() + " " + m.containsKey(10) + " " + m.get(90) + " " + m.remove(50) + " " + m.remove(51) + " " + m);
        m.putIfAbsent(55, "new");
        m.merge(55, "!", String::concat);
        m.compute(60, (k, v) -> v + k);
        m.computeIfAbsent(65, k -> "c" + k);
        m.replaceAll((k, v) -> v.toUpperCase());
        StringBuilder sb = new StringBuilder();
        for (Map.Entry<Integer, String> e : m.entrySet()) {
            sb.append(e.getKey()).append('=').append(e.getValue()).append(';');
            if (e.getKey() == 60) {
                e.setValue("set");
            }
        }
        m.entrySet().removeIf(e -> e.getKey() % 20 == 0);
        m.keySet().remove(30);
        System.out.println(sb + " " + m + " " + m.equals(new TreeMap<>(m)) + " " + m.hashCode());

        TreeMap<String, Integer> byLength = new TreeMap<>(Comparator.comparing(String::length).thenComparing(Comparator.reverseOrder()));
        for (String w : "pear fig apple kiwi date banana plum".split(" ")) {
            byLength.put(w, w.length());
        }
        System.out.println(byLength + " " + byLength.firstKey() + " " + byLength.headMap("kiwi") + " " + byLength.ceilingKey("zzzz") + " " + byLength.comparator().compare("a", "bb"));
        TreeMap<String, Integer> ci = new TreeMap<>(String.CASE_INSENSITIVE_ORDER);
        ci.put("Key", 1);
        ci.put("KEY", 2);
        ci.put("other", 3);
        System.out.println(ci + " " + ci.get("key") + " " + ci.containsKey("OTHER") + " " + ci.size());
        try {
            new TreeMap<String, Integer>().put(null, 1);
        } catch (NullPointerException e) {
            System.out.println("null key");
        }
        try {
            new TreeMap<Integer, String>().firstKey();
        } catch (java.util.NoSuchElementException e) {
            System.out.println("empty " + e.getMessage() + " " + new TreeMap<Integer, String>().firstEntry() + " " + new TreeMap<Integer, String>().floorKey(1));
        }

        TreeSet<Integer> set = new TreeSet<>(java.util.List.of(5, 1, 9, 3, 7));
        NavigableSet<Integer> down = set.descendingSet();
        System.out.println(set + " " + set.first() + set.last() + " " + set.floor(4) + set.ceiling(4) + set.lower(1) + set.higher(9) + " " + set.headSet(5) + set.headSet(5, true) + set.tailSet(5) + set.tailSet(5, false) + set.subSet(3, 9) + set.subSet(3, true, 9, true) + " " + down + " " + down.first() + " " + set.pollFirst() + set.pollLast() + " " + set + " " + set.add(3) + set.add(4) + set.remove(7) + set.contains(4) + " " + set);
        TreeSet<String> words = new TreeSet<>(Comparator.comparing(String::length));
        words.add("ccc");
        words.add("a");
        words.add("bb");
        System.out.println(words + " " + words.add("xx") + " " + words.contains("zz") + " " + words.ceiling("12") + " " + words.descendingSet() + " " + words.descendingIterator().next());
        StringBuilder walk = new StringBuilder();
        for (Integer v = m.firstKey(); v != null; v = m.higherKey(v)) {
            walk.append(v).append('>');
        }
        System.out.println(walk);
    }
}
