package cases.sequenced_collections;

import java.util.ArrayDeque;
import java.util.ArrayList;
import java.util.Deque;
import java.util.LinkedHashMap;
import java.util.LinkedHashSet;
import java.util.LinkedList;
import java.util.List;
import java.util.Map;
import java.util.NavigableSet;
import java.util.NoSuchElementException;
import java.util.SequencedCollection;
import java.util.SequencedMap;
import java.util.SequencedSet;
import java.util.TreeMap;
import java.util.TreeSet;
import java.util.function.Supplier;

// Sequenced collections (Java 21): getFirst, getLast, removeFirst,
// removeLast, addFirst, addLast and reversed on lists, deques, linked and
// sorted sets; putFirst, putLast, firstEntry, lastEntry, pollFirstEntry,
// pollLastEntry, reversed and the sequenced views on linked and sorted
// maps; through the interfaces and through the classes.
public class Main {
    static String attempt(Supplier<Object> s) {
        try {
            return String.valueOf(s.get());
        } catch (RuntimeException e) {
            return e.getClass().getSimpleName() + (e.getMessage() == null ? "" : ": " + e.getMessage());
        }
    }

    static void lists() {
        List<String> list = new ArrayList<>(List.of("a", "b", "c"));
        System.out.println(list.getFirst() + list.getLast() + " " + list.reversed() + " " + list.reversed().reversed());
        list.addFirst("z");
        list.addLast("y");
        System.out.println(list + " " + list.removeFirst() + list.removeLast() + " " + list);
        List<String> rev = list.reversed();
        rev.add("end");
        rev.addFirst("last");
        System.out.println(list + " " + rev + " " + rev.getFirst() + rev.getLast());
        LinkedList<Integer> ll = new LinkedList<>(List.of(1, 2, 3));
        System.out.println(ll.reversed() + " " + ll.getFirst() + ll.getLast());
        System.out.println(attempt(() -> new ArrayList<String>().getFirst()) + " | " + attempt(() -> new ArrayList<String>().removeLast()) + " | " + attempt(() -> List.of().reversed().getFirst()));
        System.out.println(attempt(() -> List.of(1).removeFirst()) + " | " + attempt(() -> List.of(1, 2).reversed().getFirst()));
    }

    static void deques() {
        Deque<Integer> d = new ArrayDeque<>(List.of(1, 2, 3));
        Deque<Integer> r = d.reversed();
        System.out.println(r + " " + r.peekFirst() + r.peekLast() + " " + r.getFirst() + r.getLast());
        r.addFirst(9);
        r.addLast(0);
        r.push(7);
        System.out.println(d + " " + r + " " + r.pop() + " " + r.pollLast() + " " + d + " " + r.size() + r.contains(2));
        r.removeIf(x -> x == 2);
        System.out.println(d + " " + r.reversed() + " " + (r.reversed() == d));
        int sum = 0;
        for (int x : r) {
            sum = sum * 10 + x;
        }
        System.out.println(sum + " " + d.descendingIterator().next() + r.iterator().next());
    }

    static void linkedSets() {
        LinkedHashSet<String> s = new LinkedHashSet<>(List.of("b", "a", "c"));
        System.out.println(s.getFirst() + s.getLast() + " " + s.reversed() + " " + s);
        s.addFirst("c");
        s.addFirst("z");
        s.addLast("b");
        s.addLast("q");
        System.out.println(s + " " + s.reversed());
        SequencedSet<String> r = s.reversed();
        r.addFirst("front");
        r.addLast("back");
        System.out.println(s + " " + r + " " + r.getFirst() + r.getLast() + " " + r.reversed().equals(s));
        System.out.println(s.removeFirst() + s.removeLast() + " " + r.removeFirst() + r.removeLast() + " " + s + " " + r.size() + r.contains("a"));
        r.remove("a");
        r.add("new");
        System.out.println(s + " " + r + " " + r.equals(s) + " " + s.hashCode() + " " + r.hashCode());
        System.out.println(java.util.Arrays.toString(r.toArray()) + r.stream().toList());
        SequencedCollection<String> sc = s;
        System.out.println(sc.getFirst() + sc.getLast() + sc.reversed());
        System.out.println(attempt(() -> new LinkedHashSet<String>().getFirst()) + " | " + attempt(() -> new LinkedHashSet<String>().removeLast()) + " | " + attempt(() -> new LinkedHashSet<String>().reversed().getLast()));
    }

    static void linkedMaps() {
        LinkedHashMap<String, Integer> m = new LinkedHashMap<>();
        m.put("a", 1);
        m.put("b", 2);
        m.put("c", 3);
        System.out.println(m.firstEntry() + " " + m.lastEntry() + " " + m.reversed() + " " + m);
        System.out.println(m.putFirst("c", 30) + " " + m + " " + m.putLast("c", 31) + " " + m + " " + m.putFirst("z", 0) + " " + m + " " + m.putLast("y", 9) + " " + m);
        System.out.println(attempt(() -> {
            Map.Entry<String, Integer> e = m.firstEntry();
            e.setValue(5);
            return e;
        }));
        System.out.println(m.pollFirstEntry() + " " + m.pollLastEntry() + " " + m);
        System.out.println(m.sequencedKeySet() + " " + m.sequencedValues() + " " + m.sequencedEntrySet());
        SequencedMap<String, Integer> r = m.reversed();
        r.put("w", 8);
        r.putLast("v", 7);
        r.putFirst("u", 6);
        System.out.println(m + " " + r + " " + r.firstEntry() + " " + r.lastEntry() + " " + r.keySet() + r.values() + r.entrySet());
        System.out.println(m.sequencedKeySet().getFirst() + m.sequencedKeySet().getLast() + " " + m.sequencedKeySet().reversed() + " " + m.sequencedValues().reversed() + " " + m.sequencedEntrySet().reversed());
        System.out.println(m.sequencedKeySet().removeFirst() + " " + m.sequencedValues().removeLast() + " " + m);
        System.out.println(r.pollFirstEntry() + " " + r.pollLastEntry() + " " + m + " " + r.size() + r.containsKey("a") + r.get("c"));
        System.out.println(attempt(() -> { m.sequencedKeySet().addFirst("n"); return 1; }) + " | " + attempt(() -> { m.sequencedValues().addLast(4); return 1; }));
        System.out.println(attempt(() -> new LinkedHashMap<String, String>().firstEntry()) + " | " + attempt(() -> new LinkedHashMap<String, String>().pollLastEntry()) + " | " + attempt(() -> new LinkedHashMap<String, String>().sequencedKeySet().getFirst()) + " | " + attempt(() -> new LinkedHashMap<String, String>().sequencedValues().removeFirst()));
        StringBuilder order = new StringBuilder();
        r.forEach((k, v) -> order.append(k).append(v));
        System.out.println(order);
        SequencedMap<String, Integer> sm = m;
        System.out.println(sm.firstEntry() + " " + sm.reversed());
        // the constructor's copy keeps the order
        LinkedHashMap<String, Integer> copy = new LinkedHashMap<>(m.reversed());
        System.out.println(copy);
    }

    static void sorted() {
        TreeSet<Integer> t = new TreeSet<>(List.of(5, 1, 3));
        System.out.println(t.getFirst() + " " + t.getLast() + " " + t.reversed() + " " + t.reversed().getFirst());
        System.out.println(t.removeFirst() + " " + t.removeLast() + " " + t);
        System.out.println(attempt(() -> {
            t.addFirst(0);
            return t;
        }) + " | " + attempt(() -> {
            t.addLast(9);
            return t;
        }) + " | " + attempt(() -> new TreeSet<Integer>().getFirst()) + " | " + attempt(() -> new TreeSet<Integer>().removeFirst()));
        NavigableSet<Integer> rv = t.reversed();
        t.add(10);
        System.out.println(rv + " " + rv.reversed());
        TreeMap<String, Integer> tm = new TreeMap<>(Map.of("a", 1, "b", 2, "c", 3));
        System.out.println(tm.reversed() + " " + tm.firstEntry() + " " + tm.lastEntry());
        SequencedMap<String, Integer> sm = tm;
        System.out.println(sm.firstEntry() + " " + sm.lastEntry() + " " + sm.reversed() + " " + sm.pollFirstEntry() + " " + sm.pollLastEntry() + " " + sm);
        System.out.println(attempt(() -> sm.putFirst("x", 1)) + " | " + attempt(() -> sm.putLast("x", 1)));
    }

    public static void main(String[] args) {
        lists();
        deques();
        linkedSets();
        linkedMaps();
        sorted();
    }
}
