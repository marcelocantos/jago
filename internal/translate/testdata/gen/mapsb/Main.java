package gen.mapsb;

import gen.common.Out;
import gen.common.Rng;
import java.util.AbstractMap;
import java.util.ArrayList;
import java.util.Collection;
import java.util.Comparator;
import java.util.Iterator;
import java.util.Map;
import java.util.NavigableMap;
import java.util.NavigableSet;
import java.util.TreeMap;
import java.util.TreeSet;

/**
 * TreeMap and TreeSet below the surface (the clean-room tree of 🎯T36 was
 * written against this and the maps generator, with the JVM as the only
 * authority): what a program can see of the tree's shape and of how a view
 * reaches it.
 *
 * Entry identity: an entry kept from entrySet() is the tree's node itself,
 * so removing another key can change what a kept entry shows (a node with
 * two children is emptied into by its successor, and the successor's node
 * is the one unlinked). Every mutation prints the kept entries, which
 * therefore depend on the exact shape of the tree after every insertion,
 * removal and build from sorted input.
 *
 * Views: sub-maps, descending maps and key sets of both, nested, with
 * every kind of inclusive and exclusive bound, written through, cleared,
 * iterated with removal, and their sizes (which a sub-map counts once
 * per structural change, even when counting throws).
 *
 * Sorted sources: new TreeMap(SortedMap), putAll and addAll of a sorted
 * collection into an empty one (built in one pass) against one that
 * is not empty, and what a comparator is called with and how often.
 *
 * Arguments: seed, number of operations.
 */
public class Main {
    static Rng rng;
    static int calls;

    static final Comparator<Integer> COUNT = (a, b) -> {
        calls++;
        return Integer.compare(a, b);
    };
    static final Comparator<Integer> COUNT_BACK = (a, b) -> {
        calls++;
        return Integer.compare(b, a);
    };

    static final class Subject {
        final String name;
        final NavigableMap<Integer, Integer> map;
        final TreeMap<Integer, Integer> root; // the tree it is a view of, or itself
        final boolean counting;

        Subject(String name, NavigableMap<Integer, Integer> map, TreeMap<Integer, Integer> root, boolean counting) {
            this.name = name;
            this.map = map;
            this.root = root;
            this.counting = counting;
        }
    }

    static final ArrayList<Subject> subjects = new ArrayList<>();
    static final ArrayList<Map.Entry<Integer, Integer>> held = new ArrayList<>();
    static final ArrayList<String> heldNames = new ArrayList<>();
    static final ArrayList<Iterator<?>> iters = new ArrayList<>();
    static final ArrayList<String> iterNames = new ArrayList<>();
    static int made;
    static int counter;

    static int keyRange = 40;

    static int key() {
        return rng.nextInt(keyRange + 4) - 2;
    }

    static int value() {
        return counter++;
    }

    static Subject pick() {
        return subjects.get(rng.nextInt(subjects.size()));
    }

    static String newName(String p) {
        return p + (++made);
    }

    static void add(String name, NavigableMap<Integer, Integer> m, TreeMap<Integer, Integer> root, boolean counting) {
        if (subjects.size() >= 24) {
            // keep the first few roots; drop an old view
            int i = 3 + rng.nextInt(subjects.size() - 3);
            subjects.remove(i);
        }
        subjects.add(new Subject(name, m, root, counting));
    }

    static String show(Subject s) {
        try {
            return s.name + " " + s.map;
        } catch (Throwable t) {
            return s.name + " !! " + t.getClass().getName();
        }
    }

    static String showHeld() {
        StringBuilder b = new StringBuilder("[");
        for (int i = 0; i < held.size(); i++) {
            if (i > 0) {
                b.append(' ');
            }
            Map.Entry<Integer, Integer> e = held.get(i);
            b.append(e.getKey()).append('=').append(e.getValue());
        }
        return b.append(']').toString();
    }

    /** State after a mutation: the subject, its tree, and every kept entry. */
    static void state(Subject s) {
        Out.state(show(s) + " | " + (s.root == s.map ? "" : show(new Subject("root", s.root, s.root, false)) + " | ") + showHeld());
    }

    static void fill(TreeMap<Integer, Integer> m, int n) {
        for (int i = 0; i < n; i++) {
            m.put(key(), value());
        }
    }

    static void opNewRoot() {
        int k = rng.nextInt(9);
        String name = newName("t");
        TreeMap<Integer, Integer> m;
        switch (k) {
            case 0:
                Out.op("new TreeMap()");
                m = new TreeMap<>();
                fill(m, rng.nextInt(40));
                break;
            case 1:
                Out.op("new TreeMap(reverse comparator)");
                m = new TreeMap<>(Comparator.<Integer>reverseOrder());
                fill(m, rng.nextInt(40));
                break;
            case 2: {
                Subject src = pick();
                Out.op("new TreeMap(SortedMap " + src.name + ")");
                m = new TreeMap<>(src.map);
                break;
            }
            case 3: {
                Subject src = pick();
                Out.op("new TreeMap().putAll(" + src.name + ")");
                m = new TreeMap<>();
                m.putAll(src.map);
                break;
            }
            case 4:
                Out.op("new TreeMap(counting)");
                m = new TreeMap<>(COUNT);
                fill(m, rng.nextInt(30));
                break;
            case 5:
                Out.op("new TreeMap(counting reverse)");
                m = new TreeMap<>(COUNT_BACK);
                fill(m, rng.nextInt(30));
                break;
            case 6: {
                // sorted insertion: the worst case for a tree that does not rebalance
                Out.op("new TreeMap() filled in order");
                m = new TreeMap<>();
                int n = rng.nextInt(60);
                for (int i = 0; i < n; i++) {
                    m.put(rng.chance(50) ? i : n - i, value());
                }
                break;
            }
            case 7: {
                Subject src = pick();
                Out.op("new TreeMap(" + src.name + ".descendingMap())");
                m = new TreeMap<>(src.map.descendingMap());
                break;
            }
            default: {
                Out.op("new TreeMap(plain Map)");
                java.util.HashMap<Integer, Integer> h = new java.util.HashMap<>();
                int n = rng.nextInt(30);
                for (int i = 0; i < n; i++) {
                    h.put(key(), value());
                }
                m = new TreeMap<>(h);
                break;
            }
        }
        boolean counting = k == 4 || k == 5;
        add(name, m, m, counting);
        Out.state(name + " " + m);
    }

    static void opHold() {
        Subject s = pick();
        int k = rng.nextInt(4);
        int limit = 4 + rng.nextInt(40);
        String what;
        switch (k) {
            case 0: what = "entrySet"; break;
            case 1: what = "descendingMap().entrySet"; break;
            case 2: what = "headMap(max).entrySet"; break;
            default: what = "tailMap(min).entrySet"; break;
        }
        int bound = key();
        boolean inc = rng.chance(50);
        Out.op(s.name + " hold " + what + " up to " + limit);
        try {
            Iterator<Map.Entry<Integer, Integer>> it;
            switch (k) {
                case 0: it = s.map.entrySet().iterator(); break;
                case 1: it = s.map.descendingMap().entrySet().iterator(); break;
                case 2: it = s.map.headMap(bound, inc).entrySet().iterator(); break;
                default: it = s.map.tailMap(bound, inc).entrySet().iterator(); break;
            }
            if (rng.chance(60)) {
                held.clear();
                heldNames.clear();
            }
            int n = 0;
            while (it.hasNext() && n < limit) {
                if (held.size() >= 60) {
                    held.remove(rng.nextInt(held.size()));
                }
                held.add(it.next());
                n++;
            }
            Out.val(n + " " + showHeld());
        } catch (Throwable t) {
            Out.ex(t);
        }
    }

    static void opHeld() {
        if (held.isEmpty()) {
            return;
        }
        int i = rng.nextInt(held.size());
        Map.Entry<Integer, Integer> e = held.get(i);
        int k = rng.nextInt(4);
        try {
            switch (k) {
                case 0:
                    Out.op("held[" + i + "].getKey()/getValue()");
                    Out.val(e.getKey() + " " + e.getValue());
                    break;
                case 1: {
                    int v = value();
                    Out.op("held[" + i + "].setValue(" + v + ")");
                    Out.val(e.setValue(v));
                    Out.val(showHeld());
                    break;
                }
                case 2:
                    Out.op("held[" + i + "] toString/hashCode/equals");
                    Out.val(e + " " + e.hashCode() + " " + e.equals(new AbstractMap.SimpleEntry<>(e.getKey(), e.getValue())));
                    break;
                default:
                    Out.op("held entries");
                    Out.val(showHeld());
                    break;
            }
        } catch (Throwable t) {
            Out.ex(t);
        }
    }

    static void opMutate() {
        Subject s = pick();
        NavigableMap<Integer, Integer> m = s.map;
        int k = rng.nextInt(22);
        int x = key();
        int c0 = calls;
        try {
            switch (k) {
                case 0: case 1: case 2: {
                    int v = value();
                    Out.op(s.name + ".put(" + x + ", " + v + ")");
                    Out.val(m.put(x, v));
                    break;
                }
                case 3: case 4: case 5:
                    Out.op(s.name + ".remove(" + x + ")");
                    Out.val(m.remove(x));
                    break;
                case 6:
                    Out.op(s.name + ".pollFirstEntry()");
                    Out.val(m.pollFirstEntry());
                    break;
                case 7:
                    Out.op(s.name + ".pollLastEntry()");
                    Out.val(m.pollLastEntry());
                    break;
                case 8: {
                    Out.op(s.name + ".remove(" + x + ", value)");
                    Integer cur = m.get(x);
                    Out.val(m.remove(x, cur));
                    break;
                }
                case 9: {
                    int v = value();
                    Out.op(s.name + ".putIfAbsent(" + x + ", " + v + ")");
                    Out.val(m.putIfAbsent(x, v));
                    break;
                }
                case 10:
                    Out.op(s.name + ".compute(" + x + ", null when odd)");
                    Out.val(m.compute(x, (kk, vv) -> vv == null ? Integer.valueOf(value()) : (vv % 2 == 1 ? null : Integer.valueOf(vv + 1))));
                    break;
                case 11:
                    Out.op(s.name + ".computeIfPresent(" + x + ", null when divisible by 3)");
                    Out.val(m.computeIfPresent(x, (kk, vv) -> vv % 3 == 0 ? null : Integer.valueOf(vv + 100)));
                    break;
                case 12:
                    Out.op(s.name + ".computeIfAbsent(" + x + ")");
                    Out.val(m.computeIfAbsent(x, kk -> rng.chance(20) ? null : Integer.valueOf(value())));
                    break;
                case 13:
                    Out.op(s.name + ".merge(" + x + ", 7, null when sum is even)");
                    Out.val(m.merge(x, 7, (a, b) -> (a + b) % 2 == 0 ? null : Integer.valueOf(a + b)));
                    break;
                case 14:
                    Out.op(s.name + ".keySet().removeIf(odd)");
                    Out.val(m.keySet().removeIf(kk -> kk % 2 != 0));
                    break;
                case 15:
                    Out.op(s.name + ".values().removeIf(divisible by 3)");
                    Out.val(m.values().removeIf(vv -> vv % 3 == 0));
                    break;
                case 16:
                    Out.op(s.name + ".entrySet().removeIf(key+value even)");
                    Out.val(m.entrySet().removeIf(e -> (e.getKey() + e.getValue()) % 2 == 0));
                    break;
                case 17:
                    Out.op(s.name + ".clear()");
                    m.clear();
                    break;
                case 18: {
                    Out.op(s.name + ".entrySet().remove(entry " + x + ")");
                    Out.val(m.entrySet().remove(new AbstractMap.SimpleEntry<>(x, m.get(x))));
                    break;
                }
                case 19:
                    Out.op(s.name + ".values().remove(" + x + ")");
                    Out.val(m.values().remove(x));
                    break;
                case 20:
                    Out.op(s.name + ".keySet().remove(" + x + ")");
                    Out.val(m.keySet().remove(x));
                    break;
                default:
                    Out.op(s.name + ".replaceAll(v + 1)");
                    m.replaceAll((kk, vv) -> vv + 1);
                    break;
            }
        } catch (Throwable t) {
            Out.ex(t);
        }
        if (s.counting || s.root.comparator() == COUNT || s.root.comparator() == COUNT_BACK) {
            Out.val("comparator calls", calls - c0);
        }
        state(s);
    }

    static void opIter() {
        Subject s = pick();
        int k = rng.nextInt(6);
        int steps = rng.nextInt(12);
        String what;
        Iterator<?> it;
        NavigableMap<Integer, Integer> m = s.map;
        switch (k) {
            case 0: what = "entrySet"; it = m.entrySet().iterator(); break;
            case 1: what = "keySet"; it = m.keySet().iterator(); break;
            case 2: what = "values"; it = m.values().iterator(); break;
            case 3: what = "descendingKeySet"; it = m.descendingKeySet().iterator(); break;
            case 4: what = "navigableKeySet().descendingIterator"; it = m.navigableKeySet().descendingIterator(); break;
            default: what = "descendingMap().entrySet"; it = m.descendingMap().entrySet().iterator(); break;
        }
        Out.op(s.name + "." + what + " iterate " + steps + " then remove");
        try {
            for (int i = 0; i < steps && it.hasNext(); i++) {
                it.next();
            }
            if (rng.chance(85)) {
                it.remove();
            }
            // continue to the end, removing every third
            int n = 0;
            while (it.hasNext()) {
                Object o = it.next();
                if (n++ % 3 == 2) {
                    it.remove();
                }
                if (n > 80) {
                    break;
                }
            }
            Out.val("done " + n);
        } catch (Throwable t) {
            Out.ex(t);
        }
        state(s);
    }

    static void opLiveIter() {
        // an iterator left across other operations: fail-fast or not
        if (iters.size() < 6 || rng.chance(30)) {
            Subject s = pick();
            String name = newName("it");
            Iterator<?> it = rng.chance(50) ? s.map.entrySet().iterator() : s.map.keySet().iterator();
            Out.op(s.name + ".iterator() as " + name);
            iters.add(it);
            iterNames.add(name);
            return;
        }
        int i = rng.nextInt(iters.size());
        Iterator<?> it = iters.get(i);
        int k = rng.nextInt(3);
        try {
            switch (k) {
                case 0: Out.op(iterNames.get(i) + ".hasNext()"); Out.val(it.hasNext()); break;
                case 1: Out.op(iterNames.get(i) + ".next()"); Out.val(it.next()); break;
                default: Out.op(iterNames.get(i) + ".remove()"); it.remove(); break;
            }
        } catch (Throwable t) {
            Out.ex(t);
        }
        Out.state(showHeld());
    }

    static void opNav() {
        Subject s = pick();
        NavigableMap<Integer, Integer> m = s.map;
        int x = key();
        int c0 = calls;
        int k = rng.nextInt(16);
        try {
            switch (k) {
                case 0: Out.op(s.name + ".floorEntry(" + x + ")"); Out.val(m.floorEntry(x)); break;
                case 1: Out.op(s.name + ".ceilingEntry(" + x + ")"); Out.val(m.ceilingEntry(x)); break;
                case 2: Out.op(s.name + ".lowerEntry(" + x + ")"); Out.val(m.lowerEntry(x)); break;
                case 3: Out.op(s.name + ".higherEntry(" + x + ")"); Out.val(m.higherEntry(x)); break;
                case 4: Out.op(s.name + ".floorKey/ceilingKey(" + x + ")"); Out.val(m.floorKey(x) + " " + m.ceilingKey(x)); break;
                case 5: Out.op(s.name + ".lowerKey/higherKey(" + x + ")"); Out.val(m.lowerKey(x) + " " + m.higherKey(x)); break;
                case 6: Out.op(s.name + ".firstKey()/lastKey()"); Out.val(m.firstKey() + " " + m.lastKey()); break;
                case 7: Out.op(s.name + ".firstEntry()/lastEntry()"); Out.val(m.firstEntry() + " " + m.lastEntry()); break;
                case 8: Out.op(s.name + ".get(" + x + ")/containsKey"); Out.val(m.get(x) + " " + m.containsKey(x)); break;
                case 9: Out.op(s.name + ".size()/isEmpty()"); Out.val(m.size() + " " + m.isEmpty()); break;
                case 10: Out.op(s.name + ".keySet() navigation(" + x + ")"); {
                    NavigableSet<Integer> ks = m.navigableKeySet();
                    Out.val(ks.floor(x) + " " + ks.ceiling(x) + " " + ks.lower(x) + " " + ks.higher(x) + " " + ks.size());
                    break;
                }
                case 11: Out.op(s.name + ".toString()"); Out.val(m); break;
                case 12: Out.op(s.name + ".values()/keySet()/entrySet() toString"); Out.val(m.values() + " " + m.keySet() + " " + m.entrySet()); break;
                case 13: Out.op(s.name + ".containsValue(" + x + ")"); Out.val(m.containsValue(x)); break;
                case 14: Out.op(s.name + ".comparator()"); Out.val(m.comparator() == null ? "natural" : "comparator"); break;
                default: Out.op(s.name + ".hashCode()/equals(copy)"); Out.val(m.hashCode() + " " + m.equals(new TreeMap<>(m))); break;
            }
        } catch (Throwable t) {
            Out.ex(t);
        }
        if (calls != c0) {
            Out.val("comparator calls", calls - c0);
        }
    }

    static void opView() {
        Subject s = pick();
        NavigableMap<Integer, Integer> m = s.map;
        int a = key(), b = key();
        if (rng.chance(75) && a > b) {
            int t = a;
            a = b;
            b = t;
        }
        boolean ia = rng.chance(50), ib = rng.chance(50);
        int k = rng.nextInt(9);
        String name = newName("v");
        String what;
        NavigableMap<Integer, Integer> v;
        try {
            switch (k) {
                case 0: what = "subMap(" + a + ", " + ia + ", " + b + ", " + ib + ")"; Out.op(s.name + "." + what); v = m.subMap(a, ia, b, ib); break;
                case 1: what = "headMap(" + b + ", " + ib + ")"; Out.op(s.name + "." + what); v = m.headMap(b, ib); break;
                case 2: what = "tailMap(" + a + ", " + ia + ")"; Out.op(s.name + "." + what); v = m.tailMap(a, ia); break;
                case 3: what = "descendingMap()"; Out.op(s.name + "." + what); v = m.descendingMap(); break;
                case 4: what = "subMap(" + a + ", " + b + ")"; Out.op(s.name + "." + what); v = (NavigableMap<Integer, Integer>) m.subMap(a, b); break;
                case 5: what = "headMap(" + b + ")"; Out.op(s.name + "." + what); v = (NavigableMap<Integer, Integer>) m.headMap(b); break;
                case 6: what = "tailMap(" + a + ")"; Out.op(s.name + "." + what); v = (NavigableMap<Integer, Integer>) m.tailMap(a); break;
                case 7: what = "descendingMap().descendingMap()"; Out.op(s.name + "." + what); v = m.descendingMap().descendingMap(); break;
                default: {
                    what = "navigableKeySet().subSet(" + a + ", " + ia + ", " + b + ", " + ib + ") as a map view";
                    Out.op(s.name + "." + what);
                    Out.val(m.navigableKeySet().subSet(a, ia, b, ib));
                    return;
                }
            }
        } catch (Throwable t) {
            Out.ex(t);
            return;
        }
        add(name, v, s.root, s.counting);
        Out.val("made " + name + " " + v);
    }

    static void opSets() {
        Subject s = pick();
        int k = rng.nextInt(10);
        int x = key();
        String name = newName("s");
        try {
            switch (k) {
                case 0: {
                    Out.op("new TreeSet(" + s.name + ".navigableKeySet())");
                    TreeSet<Integer> ts = new TreeSet<>((java.util.Collection<Integer>) s.map.navigableKeySet());
                    Out.val(ts);
                    TreeMap<Integer, Integer> m = new TreeMap<>();
                    fill(m, 0);
                    break;
                }
                case 1: {
                    Out.op(name + " = new TreeSet() ; addAll(" + s.name + ".navigableKeySet()) ; then remove every other");
                    TreeSet<Integer> ts = new TreeSet<>();
                    ts.addAll(s.map.navigableKeySet());
                    Iterator<Integer> it = ts.iterator();
                    int i = 0;
                    while (it.hasNext()) {
                        it.next();
                        if (i++ % 2 == 0) {
                            it.remove();
                        }
                    }
                    Out.val(ts);
                    break;
                }
                case 2: {
                    Out.op(name + " = new TreeSet(sorted set), poll and add");
                    TreeSet<Integer> src = new TreeSet<>((java.util.Collection<Integer>) s.map.navigableKeySet());
                    TreeSet<Integer> ts = new TreeSet<>();
                    ts.addAll(src);
                    Out.val(ts.pollFirst() + " " + ts.pollLast() + " " + ts.add(x) + " " + ts);
                    break;
                }
                case 3: {
                    Out.op(s.name + ".navigableKeySet() headSet/tailSet/subSet clear");
                    NavigableSet<Integer> ks = s.map.navigableKeySet();
                    if (rng.chance(50)) {
                        ks.headSet(x, rng.chance(50)).clear();
                    } else {
                        ks.tailSet(x, rng.chance(50)).clear();
                    }
                    Out.val(ks);
                    break;
                }
                case 4: {
                    Out.op(s.name + ".navigableKeySet().descendingSet() pollFirst/pollLast");
                    NavigableSet<Integer> ks = s.map.navigableKeySet().descendingSet();
                    Out.val(ks.pollFirst() + " " + ks.pollLast() + " " + ks);
                    break;
                }
                case 5: {
                    Out.op(s.name + ".navigableKeySet().retainAll(range)");
                    TreeSet<Integer> keep = new TreeSet<>();
                    for (int i = 0; i < 8; i++) {
                        keep.add(key());
                    }
                    Out.val(s.map.navigableKeySet().retainAll(keep));
                    Out.val(s.map);
                    break;
                }
                case 6: {
                    Out.op(s.name + ".navigableKeySet().removeAll(range)");
                    TreeSet<Integer> drop = new TreeSet<>();
                    for (int i = 0; i < 8; i++) {
                        drop.add(key());
                    }
                    Out.val(s.map.navigableKeySet().removeAll(drop));
                    Out.val(s.map);
                    break;
                }
                case 7: {
                    Out.op(s.name + ".putAll(sorted source) when empty or not");
                    TreeMap<Integer, Integer> src = new TreeMap<>(s.map);
                    TreeMap<Integer, Integer> dst = new TreeMap<>(s.root.comparator());
                    if (rng.chance(40)) {
                        dst.put(key(), value());
                    }
                    dst.putAll(src);
                    Out.val(dst);
                    break;
                }
                case 8: {
                    Out.op("sub.putAll / sub.put out of range");
                    int v = value();
                    Out.val(s.map.put(x, v));
                    break;
                }
                default: {
                    Out.op(s.name + ".firstEntry().setValue / pollFirst identity");
                    Map.Entry<Integer, Integer> e = s.map.firstEntry();
                    if (e != null) {
                        e.setValue(1);
                    }
                    Out.val(e);
                    break;
                }
            }
        } catch (Throwable t) {
            Out.ex(t);
        }
    }

    public static void main(String[] args) {
        long seed = Long.parseLong(args[0]);
        int ops = Integer.parseInt(args[1]);
        rng = new Rng(seed);
        keyRange = new int[]{12, 40, 40, 120}[rng.nextInt(4)];
        for (int i = 0; i < 3; i++) {
            TreeMap<Integer, Integer> m = i == 2 ? new TreeMap<>(COUNT) : new TreeMap<>();
            fill(m, 8 + rng.nextInt(30));
            String name = newName("r");
            add(name, m, m, i == 2);
            Out.state(name + " " + m);
        }
        for (int n = 0; n < ops; n++) {
            int k = rng.nextInt(100);
            if (k < 6) {
                opNewRoot();
            } else if (k < 14) {
                opHold();
            } else if (k < 20) {
                opHeld();
            } else if (k < 55) {
                opMutate();
            } else if (k < 63) {
                opIter();
            } else if (k < 68) {
                opLiveIter();
            } else if (k < 82) {
                opNav();
            } else if (k < 92) {
                opView();
            } else {
                opSets();
            }
        }
        Out.flush();
    }
}
