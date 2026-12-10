package cases.views_writethrough;

import java.util.*;

/** Views of collections write through, in both directions. */
public class Main {
    static void check(String name, Runnable r) {
        try {
            r.run();
        } catch (RuntimeException e) {
            System.out.println(name + ": " + e.getClass().getSimpleName() + " " + e.getMessage());
        }
    }

    public static void main(String[] args) {
        // Arrays.asList: a fixed-size window on the array.
        String[] arr = {"c", "a", "b"};
        List<String> al = Arrays.asList(arr);
        al.set(1, "A");
        System.out.println(Arrays.toString(arr) + " " + al);
        arr[2] = "B";
        System.out.println(al + " " + al.get(2) + " " + al.indexOf("B") + " " + al.contains("c"));
        Collections.sort(al);
        System.out.println(Arrays.toString(arr) + " " + al);
        Collections.reverse(al);
        System.out.println(Arrays.toString(arr) + " " + al);
        Collections.swap(al, 0, 2);
        System.out.println(Arrays.toString(arr));
        al.sort(Comparator.reverseOrder());
        System.out.println(Arrays.toString(arr));
        al.replaceAll(s -> s + s);
        System.out.println(Arrays.toString(arr) + " " + al.size());
        ListIterator<String> it = al.listIterator();
        while (it.hasNext()) { String s = it.next(); it.set(s.toUpperCase()); }
        System.out.println(Arrays.toString(arr));
        Collections.fill(al, "z");
        System.out.println(Arrays.toString(arr));
        al.subList(1, 3).set(0, "sub");
        System.out.println(Arrays.toString(arr));
        List<String> sub = al.subList(0, 2);
        arr[0] = "first";
        System.out.println(sub + " " + sub.size());
        check("asList-add", () -> al.add("x"));
        check("asList-add-at", () -> al.add(0, "x"));
        check("asList-remove-index", () -> al.remove(0));
        check("asList-remove-obj-present", () -> al.remove("first"));
        System.out.println("remove absent: " + al.remove("absent"));
        check("asList-clear", () -> al.clear());
        check("asList-addAll", () -> al.addAll(List.of("q")));
        System.out.println("addAll empty: " + al.addAll(List.of()));
        check("asList-removeAll", () -> al.removeAll(List.of("z")));
        System.out.println("removeAll none: " + al.removeAll(List.of("nothing")));
        check("asList-removeIf", () -> al.removeIf(s -> s.equals("z")));
        System.out.println("removeIf none: " + al.removeIf(s -> s.equals("nothing")));
        check("asList-retainAll", () -> al.retainAll(List.of("nothing")));
        System.out.println("retainAll all: " + al.retainAll(new ArrayList<>(al)));
        check("asList-iterator-remove", () -> { Iterator<String> i2 = al.iterator(); i2.next(); i2.remove(); });
        check("asList-set-wrong-type", () -> { List raw = al; raw.set(0, Integer.valueOf(5)); });
        check("asList-get-oob", () -> al.get(3));
        check("asList-set-oob", () -> al.set(-1, "x"));
        check("asList-sublist-bad", () -> al.subList(2, 5));
        System.out.println(al.equals(Arrays.asList(arr)) + " " + al.hashCode() + " " + al.toString() + " " + al.getClass().getName());
        System.out.println(Arrays.asList(1, 2, 3) + " " + Arrays.asList().size() + " " + Arrays.asList((Object) null));
        Integer[] boxes = {3, 1, 2};
        List<Integer> bl = Arrays.asList(boxes);
        Collections.sort(bl);
        boxes[0] = 99;
        System.out.println(bl + " " + Arrays.toString(boxes) + " " + bl.stream().mapToInt(Integer::intValue).sum());
        int[] prim = {1, 2};
        List<int[]> pl = Arrays.asList(prim);
        System.out.println(pl.size() + " " + (pl.get(0) == prim));
        Object[] objs = {"a", 1, null};
        List<Object> ol = Arrays.asList(objs);
        ol.set(2, "now");
        System.out.println(Arrays.toString(objs));
        objs[0] = 'c';
        System.out.println(ol);
        for (String s : al) System.out.print(s + ";");
        System.out.println();
        System.out.println(new ArrayList<>(al) + " " + List.copyOf(al) + " " + al.stream().count() + " " + String.join("+", al));
        Object[] copy = al.toArray();
        copy[0] = "changed";
        System.out.println(Arrays.toString(arr) + " " + Arrays.toString(copy));

        // ArrayList.subList: a live window.
        List<Integer> base = new ArrayList<>(List.of(0, 1, 2, 3, 4, 5, 6, 7));
        List<Integer> win = base.subList(2, 6);
        win.set(0, 20);
        base.set(3, 30);
        System.out.println(base + " " + win);
        win.add(99);
        win.remove(Integer.valueOf(4));
        System.out.println(base + " " + win);
        Collections.reverse(win);
        System.out.println(base);
        win.clear();
        System.out.println(base + " " + win);
        List<Integer> inner = base.subList(1, 3).subList(0, 1);
        inner.set(0, 11);
        System.out.println(base + " " + inner);
        base.add(100);
        check("sublist-cme", () -> win.size());
        check("sublist-cme2", () -> System.out.println(inner.get(0)));

        // Maps: keySet, values, entrySet write through.
        Map<String, Integer> hm = new HashMap<>(Map.of("a", 1, "b", 2, "c", 3));
        hm.keySet().remove("a");
        hm.values().remove(2);
        System.out.println(hm);
        hm.put("d", 4);
        for (Map.Entry<String, Integer> e : hm.entrySet()) e.setValue(e.getValue() * 10);
        System.out.println(hm);
        hm.entrySet().removeIf(e -> e.getValue() == 30);
        hm.keySet().retainAll(Set.of("d", "zz"));
        System.out.println(hm);
        Set<String> ks = hm.keySet();
        Collection<Integer> vs = hm.values();
        hm.put("e", 5);
        System.out.println(ks + " " + vs + " " + ks.size());
        check("keyset-add", () -> hm.keySet().add("q"));
        check("values-add", () -> hm.values().add(1));
        hm.values().removeIf(v -> v == 5);
        hm.keySet().clear();
        System.out.println(hm + " " + ks + " " + vs);
        TreeMap<Integer, String> tm = new TreeMap<>();
        for (int i = 1; i <= 6; i++) tm.put(i * 10, "v" + i);
        tm.keySet().remove(10);
        tm.values().remove("v2");
        for (Map.Entry<Integer, String> e : tm.entrySet()) e.setValue(e.getValue() + "!");
        System.out.println(tm);
        tm.entrySet().removeIf(e -> e.getKey() == 30);
        tm.navigableKeySet().remove(40);
        System.out.println(tm);

        // TreeMap sub-maps and sub-sets: live windows.
        TreeMap<Integer, String> t2 = new TreeMap<>();
        for (int i = 10; i <= 100; i += 10) t2.put(i, "v" + i);
        SortedMap<Integer, String> head = t2.headMap(40);
        NavigableMap<Integer, String> tail = t2.tailMap(70, false);
        NavigableMap<Integer, String> mid = t2.subMap(30, true, 60, true);
        System.out.println(head + " " + tail + " " + mid);
        t2.put(35, "v35");
        t2.put(5, "v5");
        t2.put(95, "v95");
        System.out.println(head + " " + tail + " " + mid + " " + mid.size());
        mid.put(31, "new31");
        mid.remove(40);
        head.remove(5);
        System.out.println(t2);
        check("submap-put-out", () -> mid.put(70, "bad"));
        check("headmap-put-out", () -> head.put(40, "bad"));
        check("tailmap-put-out", () -> tail.put(70, "bad"));
        System.out.println(mid.firstKey() + " " + mid.lastKey() + " " + mid.floorKey(45) + " " + mid.ceilingKey(45) + " " + mid.higherKey(60) + " " + mid.lowerKey(30)
                + " " + mid.firstEntry() + " " + mid.lastEntry() + " " + head.firstKey() + " " + tail.firstKey());
        System.out.println(mid.containsKey(31) + " " + mid.containsKey(10) + " " + mid.get(35) + " " + mid.get(10) + " " + mid.headMap(35) + " " + mid.tailMap(35, true) + " " + mid.subMap(31, 50));
        mid.clear();
        System.out.println(t2);
        mid.put(50, "back");
        System.out.println(t2 + " " + mid);
        Map.Entry<Integer, String> pf = tail.pollFirstEntry();
        System.out.println(pf + " " + t2);
        check("submap-bad-range", () -> t2.subMap(60, 30));
        check("submap-sub-out", () -> mid.subMap(10, 20));
        mid.keySet().remove(50);
        System.out.println(t2.keySet() + " " + mid.keySet() + " " + mid.values() + " " + mid.entrySet());
        TreeSet<Integer> ts = new TreeSet<>(List.of(1, 3, 5, 7, 9, 11));
        SortedSet<Integer> hs = ts.headSet(6);
        NavigableSet<Integer> ss = ts.subSet(3, true, 9, true);
        NavigableSet<Integer> tls = ts.tailSet(9, false);
        ts.add(4);
        ts.add(10);
        System.out.println(hs + " " + ss + " " + tls);
        ss.add(8);
        ss.remove(3);
        hs.remove(1);
        System.out.println(ts);
        check("subset-add-out", () -> ss.add(20));
        ts.clear();
        System.out.println(hs + " " + ss + " " + tls + " " + hs.isEmpty());
        // Descending views.
        TreeMap<Integer, String> t3 = new TreeMap<>();
        for (int i = 1; i <= 5; i++) t3.put(i * 10, "v" + i * 10);
        NavigableMap<Integer, String> dm = t3.descendingMap();
        System.out.println(dm + " " + dm.firstKey() + " " + dm.lastKey() + " " + dm.firstEntry() + " " + dm.floorKey(25) + " " + dm.ceilingKey(25) + " " + dm.higherKey(30) + " " + dm.lowerKey(30) + " " + dm.headMap(30) + " " + dm.tailMap(30) + " " + dm.subMap(40, 20));
        t3.put(35, "v35");
        dm.put(15, "v15");
        dm.remove(50);
        System.out.println(t3 + " " + dm + " " + dm.size() + " " + dm.get(35) + " " + dm.containsKey(50));
        dm.pollFirstEntry();
        dm.headMap(30).clear();
        System.out.println(t3 + " " + dm.keySet() + " " + dm.values() + " " + dm.entrySet() + " " + dm.comparator().compare(1, 2));
        NavigableMap<Integer, String> back = dm.descendingMap();
        back.put(1, "one");
        System.out.println(back + " " + t3);
        NavigableSet<Integer> dks = t3.descendingKeySet();
        t3.put(99, "v99");
        System.out.println(dks + " " + dks.first() + " " + dks.last() + " " + dks.headSet(30) + " " + dks.tailSet(30, true) + " " + dks.descendingSet());
        dks.remove(99);
        check("desc-keyset-add", () -> dks.add(100));
        TreeSet<String> ws = new TreeSet<>(List.of("b", "d", "f", "h"));
        NavigableSet<String> dws = ws.descendingSet();
        ws.add("e");
        dws.add("a");
        dws.remove("h");
        System.out.println(ws + " " + dws + " " + dws.first() + " " + dws.pollFirst() + " " + ws + " " + dws.headSet("d") + " " + dws.subSet("f", true, "b", false));
        Iterator<String> di = dws.iterator();
        di.next();
        di.remove();
        System.out.println(ws + " " + dws);
        NavigableMap<Integer, String> w3 = t3.subMap(10, true, 40, true);
        NavigableMap<Integer, String> dw3 = w3.descendingMap();
        t3.put(12, "v12");
        System.out.println(w3 + " " + dw3 + " " + dw3.firstKey());
        dw3.put(13, "v13");
        System.out.println(t3);
        check("desc-window-out", () -> dw3.put(70, "x"));
        // Unmodifiable views follow their backing collections.
        List<String> backing = new ArrayList<>(List.of("x", "y"));
        List<String> ul = Collections.unmodifiableList(backing);
        Collection<String> uc = Collections.unmodifiableCollection(backing);
        Set<String> bset = new TreeSet<>(List.of("p", "q"));
        Set<String> us = Collections.unmodifiableSet(bset);
        Map<String, Integer> bmap = new TreeMap<>(Map.of("k", 1));
        Map<String, Integer> um = Collections.unmodifiableMap(bmap);
        backing.add("z");
        bset.add("r");
        bmap.put("l", 2);
        System.out.println(ul + " " + uc + " " + us + " " + um + " " + ul.size() + " " + um.keySet() + " " + um.values() + " " + um.entrySet() + " " + ul.subList(1, 3));
        check("unmod-list-add", () -> ul.add("w"));
        check("unmod-list-set", () -> ul.set(0, "w"));
        check("unmod-set-add", () -> us.add("w"));
        check("unmod-map-put", () -> um.put("w", 1));
        check("unmod-keyset-remove", () -> um.keySet().remove("k"));
        check("unmod-entry-set", () -> um.entrySet().iterator().next().setValue(5));
        check("unmod-iterator-remove", () -> { Iterator<String> i3 = ul.iterator(); i3.next(); i3.remove(); });
        check("unmod-values-clear", () -> um.values().clear());
        check("unmod-sublist-set", () -> ul.subList(0, 1).set(0, "w"));
        System.out.println(ul.equals(backing) + " " + ul.hashCode() + " " + us.equals(bset) + " " + um.equals(bmap) + " " + ul.getClass().getName().endsWith("List") + " " + ul.contains("z") + " " + ul.indexOf("y"));
        // reversed(): a view in JDK 21.
        List<Integer> fw = new ArrayList<>(List.of(1, 2, 3));
        List<Integer> rv = fw.reversed();
        fw.add(4);
        rv.set(0, 40);
        System.out.println(fw + " " + rv);
        rv.addFirst(5);
        System.out.println(fw + " " + rv);
        // Immutable and singleton lists.
        List<Integer> imm = List.of(1, 2, 3);
        check("immutable-sublist-set", () -> imm.subList(0, 1).set(0, 5));
        check("immutable-sort", () -> imm.sort(null));
        check("nCopies-set", () -> Collections.nCopies(2, "a").set(0, "b"));
    }
}
