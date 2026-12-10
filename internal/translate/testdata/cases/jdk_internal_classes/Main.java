package cases.jdk_internal_classes;

import java.util.*;
import java.util.concurrent.*;
import java.util.stream.*;
import java.math.*;

// Round 3, maps 112: a ClassCastException named a runtime struct by its Go
// type. The class of every JDK-internal object the runtime hands out
// (iterators, entries, stream stages), as getClass().getName() and as a
// ClassCastException's message names it.
public class Main {
    static void p(String what, Object o) { System.out.println(what + " " + o.getClass().getName()); }

    static void cce(String what, Runnable r) {
        try {
            r.run();
            System.out.println(what + " no exception");
        } catch (ClassCastException e) {
            System.out.println(what + " " + e.getMessage());
        }
    }

    public static void main(String[] a) {
        List<Integer> al = new ArrayList<>(List.of(1,2,3));
        p("ArrayList.iterator", al.iterator()); p("ArrayList.listIterator", al.listIterator());
        p("ArrayList.subList.iterator", al.subList(0,2).iterator()); p("ArrayList.subList.listIterator", al.subList(0,2).listIterator());
        LinkedList<Integer> ll = new LinkedList<>(al);
        p("LinkedList.iterator", ll.iterator()); p("LinkedList.listIterator", ll.listIterator()); p("LinkedList.descendingIterator", ll.descendingIterator());
        p("LinkedList.subList.iterator", ll.subList(0,2).iterator()); p("LinkedList.subList.listIterator", ll.subList(0,2).listIterator());
        p("LinkedList.reversed.iterator", ll.reversed().iterator());
        ArrayDeque<Integer> ad = new ArrayDeque<>(al);
        p("ArrayDeque.iterator", ad.iterator()); p("ArrayDeque.descendingIterator", ad.descendingIterator()); p("ArrayDeque.reversed.iterator", ad.reversed().iterator());
        Map<Integer,Integer> hm = new HashMap<>(Map.of(1,2));
        p("HashMap.keySet.iterator", hm.keySet().iterator()); p("HashMap.values.iterator", hm.values().iterator()); p("HashMap.entrySet.iterator", hm.entrySet().iterator());
        p("HashMap.entry", hm.entrySet().iterator().next());
        LinkedHashMap<Integer,Integer> lhm = new LinkedHashMap<>(hm);
        p("LinkedHashMap.keySet.iterator", lhm.keySet().iterator()); p("LinkedHashMap.values.iterator", lhm.values().iterator()); p("LinkedHashMap.entrySet.iterator", lhm.entrySet().iterator());
        p("LinkedHashMap.entry", lhm.entrySet().iterator().next());
        p("LinkedHashMap.reversed.keySet.iterator", lhm.reversed().keySet().iterator()); p("LinkedHashMap.reversed.entrySet.iterator", lhm.reversed().entrySet().iterator());
        p("LinkedHashMap.sequencedKeySet.reversed.iterator", lhm.sequencedKeySet().reversed().iterator());
        TreeMap<Integer,Integer> tm = new TreeMap<>(hm);
        p("TreeMap.keySet.iterator", tm.keySet().iterator()); p("TreeMap.values.iterator", tm.values().iterator()); p("TreeMap.entrySet.iterator", tm.entrySet().iterator());
        p("TreeMap.entry", tm.entrySet().iterator().next()); p("TreeMap.firstEntry", tm.firstEntry());
        p("TreeMap.descendingKeySet.iterator", tm.descendingKeySet().iterator()); p("TreeMap.descendingMap.entrySet.iterator", tm.descendingMap().entrySet().iterator());
        p("TreeMap.headMap.keySet.iterator", tm.headMap(5).keySet().iterator()); p("TreeMap.headMap.entrySet.iterator", tm.headMap(5).entrySet().iterator()); p("TreeMap.headMap.values.iterator", tm.headMap(5).values().iterator());
        p("TreeMap.descendingMap.keySet.iterator", tm.descendingMap().keySet().iterator()); p("TreeMap.descendingMap.values.iterator", tm.descendingMap().values().iterator());
        p("TreeMap.headMap.descendingKeySet.iterator", tm.headMap(5, false).descendingKeySet().iterator());
        p("HashSet.iterator", new HashSet<>(al).iterator()); p("LinkedHashSet.iterator", new LinkedHashSet<>(al).iterator()); p("LinkedHashSet.reversed.iterator", new LinkedHashSet<>(al).reversed().iterator());
        TreeSet<Integer> ts = new TreeSet<>(al);
        p("TreeSet.iterator", ts.iterator()); p("TreeSet.descendingIterator", ts.descendingIterator()); p("TreeSet.headSet.iterator", ts.headSet(2).iterator()); p("TreeSet.descendingSet.iterator", ts.descendingSet().iterator());
        enum C { X, Y }
        EnumMap<C,Integer> em = new EnumMap<>(C.class); em.put(C.X, 1);
        p("EnumMap.keySet.iterator", em.keySet().iterator()); p("EnumMap.values.iterator", em.values().iterator()); p("EnumMap.entrySet.iterator", em.entrySet().iterator());
        p("EnumMap.entry", em.entrySet().iterator().next());
        p("EnumSet.iterator", EnumSet.allOf(C.class).iterator());
        p("List.of.iterator", List.of(1,2).iterator()); p("List.of.listIterator", List.of(1,2).listIterator()); p("List.of1.iterator", List.of(1).iterator());
        p("List.of.subList.iterator", List.of(1,2,3).subList(0,2).iterator());
        p("Set.of.iterator", Set.of(1,2,3).iterator()); p("Set.of1.iterator", Set.of(1).iterator());
        p("Map.of.entrySet.iterator", Map.of(1,2,3,4).entrySet().iterator()); p("Map.of.keySet.iterator", Map.of(1,2,3,4).keySet().iterator()); p("Map.of.values.iterator", Map.of(1,2,3,4).values().iterator());
        p("Map.of1.entrySet.iterator", Map.of(1,2).entrySet().iterator());
        p("Map.of.entry", Map.of(1,2,3,4).entrySet().iterator().next()); p("Map.of1.entry", Map.of(1,2).entrySet().iterator().next());
        p("Map.entry", Map.entry(1,2)); p("SimpleEntry", new AbstractMap.SimpleEntry<>(1,2));
        p("Collections.unmodifiableList.iterator", Collections.unmodifiableList(al).iterator()); p("Collections.unmodifiableList.listIterator", Collections.unmodifiableList(al).listIterator());
        p("Collections.unmodifiableList(LL).listIterator", Collections.unmodifiableList(ll).listIterator());
        p("Collections.unmodifiableCollection.iterator", Collections.unmodifiableCollection(al).iterator()); p("Collections.unmodifiableSet.iterator", Collections.unmodifiableSet(new HashSet<>(al)).iterator());
        p("Collections.unmodifiableMap.entrySet.iterator", Collections.unmodifiableMap(hm).entrySet().iterator());
        p("Collections.unmodifiableMap.entry", Collections.unmodifiableMap(hm).entrySet().iterator().next());
        p("Collections.unmodifiableMap.keySet.iterator", Collections.unmodifiableMap(hm).keySet().iterator());
        p("Collections.emptyList.iterator", Collections.emptyList().iterator()); p("Collections.emptySet.iterator", Collections.emptySet().iterator());
        p("Collections.emptyMap.entrySet.iterator", Collections.emptyMap().entrySet().iterator());
        p("Collections.singletonList.iterator", Collections.singletonList(1).iterator()); p("Collections.singleton.iterator", Collections.singleton(1).iterator());
        p("Collections.singletonMap.entrySet.iterator", Collections.singletonMap(1,2).entrySet().iterator());
        p("Collections.singletonList.listIterator", Collections.singletonList(1).listIterator());
        p("Arrays.asList.iterator", Arrays.asList(1,2).iterator()); p("Arrays.asList.listIterator", Arrays.asList(1,2).listIterator());
        p("ArrayList.reversed.iterator", al.reversed().iterator()); p("ArrayList.reversed.listIterator", al.reversed().listIterator());
        ConcurrentHashMap<Integer,Integer> chm = new ConcurrentHashMap<>(hm);
        p("CHM.keySet.iterator", chm.keySet().iterator()); p("CHM.values.iterator", chm.values().iterator()); p("CHM.entrySet.iterator", chm.entrySet().iterator());
        p("CHM.entry", chm.entrySet().iterator().next());
        p("COWSet.iterator", new CopyOnWriteArraySet<>(al).iterator()); p("LBQ.iterator", new LinkedBlockingQueue<>(al).iterator());
        p("Stream.iterator", Stream.of(1).iterator());
        p("MathContext", MathContext.DECIMAL32);
        p("Stream.of", Stream.of(1,2)); p("Stream.of1", Stream.of(1)); p("Stream.map", Stream.of(1).map(x->x)); p("Stream.filter", Stream.of(1).filter(x->true));
        p("Stream.sorted", Stream.of(1).sorted()); p("Stream.distinct", Stream.of(1).distinct()); p("Stream.limit", Stream.of(1).limit(1)); p("Stream.skip", Stream.of(1).skip(1));
        p("Stream.peek", Stream.of(1).peek(x->{})); p("Stream.flatMap", Stream.of(1).flatMap(x->Stream.of(x)));
        p("Stream.mapToInt", Stream.of(1).mapToInt(x->x)); p("IntStream.boxed", IntStream.of(1).boxed()); p("IntStream.of", IntStream.of(1)); p("IntStream.range", IntStream.range(0,2));
        p("Collection.stream", al.stream()); p("Stream.empty", Stream.empty()); p("Stream.iterate", Stream.iterate(1, x->x)); p("Stream.generate", Stream.generate(()->1));
        p("Stream.takeWhile", Stream.of(1).takeWhile(x->true)); p("Stream.dropWhile", Stream.of(1).dropWhile(x->true));
        p("Stream.concat", Stream.concat(Stream.of(1), Stream.of(2)));
        p("LinkedHashMap.firstEntry", lhm.firstEntry()); p("LinkedHashMap.pollFirstEntry", new LinkedHashMap<>(hm).pollFirstEntry());
        p("HashMap.keySet", hm.keySet()); p("TreeMap.keySet", tm.keySet()); p("TreeMap.navigableKeySet", tm.navigableKeySet()); p("TreeMap.descendingKeySet", tm.descendingKeySet());
        Map<String, String> base = new HashMap<>();
        base.put("k", "v");
        cce("TreeSet(unmodifiable entries)", () -> new TreeSet<Object>(Collections.unmodifiableMap(base).entrySet()));
        cce("TreeSet(entries)", () -> new TreeSet<Object>(base.entrySet()));
        cce("TreeSet(iterator)", () -> new TreeSet<Object>(List.of(List.of(1).iterator(), List.of(2).iterator())));
        cce("TreeSet(Map.entry)", () -> new TreeSet<Object>(List.of(Map.entry(1, 2), Map.entry(3, 4))));
        cce("TreeSet(streams)", () -> new TreeSet<Object>(List.of(Stream.of(1), Stream.of(2))));
    }
}
