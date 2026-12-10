package gen.maps;

import gen.common.Out;
import gen.common.Rng;
import java.util.AbstractMap;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Collection;
import java.util.Collections;
import java.util.Comparator;
import java.util.EnumMap;
import java.util.EnumSet;
import java.util.HashMap;
import java.util.HashSet;
import java.util.Iterator;
import java.util.LinkedHashMap;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Map;
import java.util.NavigableMap;
import java.util.NavigableSet;
import java.util.SequencedCollection;
import java.util.SequencedMap;
import java.util.SequencedSet;
import java.util.Set;
import java.util.SortedMap;
import java.util.SortedSet;
import java.util.TreeMap;
import java.util.TreeSet;

/**
 * Maps and sets: HashMap, LinkedHashMap, TreeMap (natural and with
 * comparators, every navigable view), EnumMap, Map.of, HashSet,
 * LinkedHashSet, TreeSet (every navigable view), EnumSet, Set.of and
 * copyOf, the key, value and entry views with removal and setValue,
 * iterators and entries kept live across mutations, compute, merge and
 * friends with nulls. Keys include strings with equal hash codes and a
 * key class whose hash codes collide by design, enough of them to resize
 * tables and turn bins into trees.
 *
 * Arguments: seed, number of operations.
 */
public class Main {
    /**
     * A key whose hash code collides: id % mod, where mod is a function of
     * id, so that equal keys have equal hash codes (Object.hashCode: "If two
     * objects are equal according to the equals method, then calling the
     * hashCode method on each of the two objects must produce the same
     * integer result"). Round 3: mod was drawn independently of id, equal
     * keys hashed apart, and the immutable collections' duplicate check
     * then depended on the JVM's per-run salt (maps seeds 109 and 128).
     */
    static final class Ck implements Comparable<Ck> {
        final int id;
        final int mod;

        Ck(int id) {
            this.id = id;
            this.mod = 1 + id % 3;
        }

        @Override
        public int hashCode() {
            return id % mod;
        }

        @Override
        public boolean equals(Object o) {
            return o instanceof Ck c && c.id == id;
        }

        @Override
        public int compareTo(Ck o) {
            return Integer.compare(id, o.id);
        }

        @Override
        public String toString() {
            return "C" + id;
        }
    }

    enum Color { RED, GREEN, BLUE, CYAN, MAGENTA, YELLOW }

    static final class MapSubject {
        final String name;
        final Map<Object, Object> map;
        final MapSubject root;
        final boolean unordered; // Map.of: iteration order is salted per JVM run
        NavigableMap<Object, Object> nav;
        SequencedMap<Object, Object> seq;
        final int depth;

        MapSubject(String name, Map<Object, Object> map, MapSubject root, boolean unordered, int depth) {
            this.name = name;
            this.map = map;
            this.root = root;
            this.unordered = unordered;
            this.depth = depth;
        }
    }

    static final class SetSubject {
        final String name;
        final Collection<Object> coll;
        final Set<Object> set; // null for values()
        final String rootName;
        final Object root;      // a MapSubject or SetSubject this views, or null
        final boolean unordered;
        NavigableSet<Object> nav;
        final int depth;

        SetSubject(String name, Collection<Object> coll, Set<Object> set, String rootName, Object root, boolean unordered, int depth) {
            this.name = name;
            this.coll = coll;
            this.set = set;
            this.rootName = rootName;
            this.root = root;
            this.unordered = unordered;
            this.depth = depth;
        }
    }

    static Rng rng;
    static final ArrayList<MapSubject> maps = new ArrayList<>();
    static final ArrayList<SetSubject> sets = new ArrayList<>();
    static final ArrayList<Iterator<Object>> iters = new ArrayList<>();
    static final ArrayList<String> iterNames = new ArrayList<>();
    static final ArrayList<Boolean> iterUnordered = new ArrayList<>();
    static final ArrayList<Map.Entry<Object, Object>> entries = new ArrayList<>();
    static final ArrayList<String> entryNames = new ArrayList<>();
    static int made;

    static final String[] STRINGS = {"a", "b", "c", "d", "Aa", "BB", "AaAa", "BBBB", "AaBB", "BBAa", "x", "y", "z", "A", "B"};

    static Object key() {
        int k = rng.nextInt(100);
        if (k < 40) {
            return STRINGS[rng.nextInt(STRINGS.length)];
        }
        if (k < 55) {
            return "k" + rng.nextInt(60);
        }
        if (k < 75) {
            Ck c = new Ck(rng.nextInt(80));
            rng.nextInt(3); // the draw the key's mod once took, kept so the sequence is unchanged
            return c;
        }
        if (k < 95) {
            return Integer.valueOf(rng.between(-5, 40));
        }
        return null;
    }

    /** A key of one kind, for the maps that compare keys. */
    static Object stringKey() {
        if (rng.chance(5)) {
            return null;
        }
        return rng.chance(70) ? STRINGS[rng.nextInt(STRINGS.length)] : "k" + rng.nextInt(60);
    }

    static Object value() {
        int k = rng.nextInt(100);
        if (k < 70) {
            return Integer.valueOf(rng.nextInt(10));
        }
        if (k < 90) {
            return "v" + rng.nextInt(5);
        }
        return null;
    }

    static Color color() {
        return Color.values()[rng.nextInt(Color.values().length)];
    }

    /** Enum keys and constants hash by identity on the JVM: a hash code over them is not printed. */
    static boolean enumsIn(String name) {
        return name.startsWith("em") && !name.startsWith("emp") || name.startsWith("ens");
    }

    static boolean enumKeyed(MapSubject m) {
        for (MapSubject r = m; r != null; r = r.root) {
            if (enumsIn(r.name)) {
                return true;
            }
        }
        return false;
    }

    static boolean enumKeyed(SetSubject s) {
        if (enumsIn(s.name)) {
            return true;
        }
        if (s.root instanceof MapSubject m) {
            return enumKeyed(m);
        }
        if (s.root instanceof SetSubject r) {
            return enumKeyed(r);
        }
        return false;
    }

    static String newName(String kind) {
        made++;
        return kind + made;
    }

    static String err(Throwable t) {
        return "!! " + t.getClass().getName() + ": " + t.getMessage();
    }

    /** A map's state; a Map.of map's iteration order is salted per JVM run, so it is shown sorted. */
    static String show(Map<Object, Object> m, boolean unordered) {
        try {
            if (!unordered) {
                return m.toString();
            }
            ArrayList<String> parts = new ArrayList<>();
            for (Map.Entry<Object, Object> e : m.entrySet()) {
                parts.add(e.getKey() + "=" + e.getValue());
            }
            Collections.sort(parts);
            return "sorted" + parts;
        } catch (Throwable t) {
            return err(t);
        }
    }

    static String show(Collection<Object> c, boolean unordered) {
        try {
            if (!unordered) {
                return c.toString();
            }
            ArrayList<String> parts = new ArrayList<>();
            for (Object o : c) {
                parts.add(String.valueOf(o));
            }
            Collections.sort(parts);
            return "sorted" + parts;
        } catch (Throwable t) {
            return err(t);
        }
    }

    static void state(MapSubject m) {
        StringBuilder b = new StringBuilder(m.name).append(' ').append(show(m.map, m.unordered));
        for (MapSubject r = m.root; r != null; r = r.root) {
            b.append(" | ").append(r.name).append(' ').append(show(r.map, r.unordered));
        }
        Out.state(b.toString());
    }

    static void state(SetSubject s) {
        StringBuilder b = new StringBuilder(s.name).append(' ').append(show(s.coll, s.unordered));
        if (s.root instanceof MapSubject m) {
            b.append(" | ").append(m.name).append(' ').append(show(m.map, m.unordered));
        } else if (s.root instanceof SetSubject r) {
            b.append(" | ").append(r.name).append(' ').append(show(r.coll, r.unordered));
        }
        Out.state(b.toString());
    }

    static void addMap(MapSubject m) {
        if (maps.size() >= 8) {
            maps.remove(rng.nextInt(maps.size()));
        }
        maps.add(m);
        Out.val("made", m.name + " " + show(m.map, m.unordered));
    }

    static void addSet(SetSubject s) {
        if (sets.size() >= 10) {
            sets.remove(rng.nextInt(sets.size()));
        }
        sets.add(s);
        Out.val("made", s.name + " " + show(s.coll, s.unordered));
    }

    static MapSubject pickMap() {
        return maps.get(rng.nextInt(maps.size()));
    }

    static SetSubject pickSet() {
        return sets.get(rng.nextInt(sets.size()));
    }

    /**
     * A map or set to pass as an argument: never one whose iteration
     * order the JVM salts per run (Map.of, Set.of), because what an
     * operation does part way through its argument depends on that order.
     */
    static MapSubject argMap() {
        for (int i = 0; i < 20; i++) {
            MapSubject m = pickMap();
            // Enum keys hash by identity on the JVM: never into a hashed map.
            if (!m.unordered && !enumKeyed(m)) {
                return m;
            }
        }
        return maps.get(0).unordered ? new MapSubject("empty", new HashMap<>(), null, false, 0) : maps.get(0);
    }

    static SetSubject argSet() {
        return argSet(true);
    }

    /**
     * A set to pass as an argument; with entries false, never one holding
     * map entries. An entry's hash changes with setValue and entries have
     * no comparable order, so in a hashed set the generator builds they
     * reach what the JVM decides per run: a tree bin's order by identity
     * hash (tieBreakOrder) and Set.copyOf's probing by its salt.
     */
    static SetSubject argSet(boolean entries) {
        for (int i = 0; i < 20; i++) {
            SetSubject s = pickSet();
            if (!s.unordered && !enumKeyed(s) && (entries || !holdsEntries(s))) {
                return s;
            }
        }
        return new SetSubject("empty", new ArrayList<>(), null, null, null, false, 0);
    }

    /** An entry-set view, or a view over one: the only sets holding entries. */
    static boolean holdsEntries(SetSubject s) {
        for (SetSubject r = s; r != null; r = r.root instanceof SetSubject p ? p : null) {
            if (r.name.startsWith("es")) {
                return true;
            }
        }
        return false;
    }

    static Comparator<Object> comparator() {
        switch (rng.nextInt(4)) {
            case 0:
                return null;
            case 1:
                return Collections.reverseOrder();
            case 2:
                return (x, y) -> {
                    String a = String.valueOf(x);
                    String b = String.valueOf(y);
                    return a.length() != b.length() ? a.length() - b.length() : a.compareTo(b);
                };
            default:
                return (Comparator) String.CASE_INSENSITIVE_ORDER;
        }
    }

    static void fill(Map<Object, Object> m, boolean strings, int n) {
        for (int i = 0; i < n; i++) {
            Object k = strings ? stringKey() : key();
            if (strings && k == null) {
                continue;
            }
            try {
                m.put(k, value());
            } catch (Throwable t) {
                // a comparator that rejects the key: skip it
            }
        }
    }

    // ---- construction ---------------------------------------------------

    static void opNewMap() {
        int k = rng.nextInt(15);
        try {
            switch (k) {
                case 0: {
                    Out.op("new HashMap()");
                    Map<Object, Object> m = new HashMap<>();
                    fill(m, false, rng.nextInt(12));
                    addMap(new MapSubject(newName("hm"), m, null, false, 0));
                    break;
                }
                case 1: {
                    int cap = rng.between(-1, 70);
                    Out.op("new HashMap(" + cap + ")");
                    Map<Object, Object> m = new HashMap<>(cap);
                    fill(m, false, rng.nextInt(80));
                    addMap(new MapSubject(newName("hm"), m, null, false, 0));
                    break;
                }
                case 2: {
                    int cap = rng.between(0, 20);
                    float lf = rng.chance(10) ? 0f : 0.25f + rng.nextInt(8) * 0.25f;
                    Out.op("new HashMap(" + cap + ", " + lf + ")");
                    Map<Object, Object> m = new HashMap<>(cap, lf);
                    fill(m, false, rng.nextInt(30));
                    addMap(new MapSubject(newName("hm"), m, null, false, 0));
                    break;
                }
                case 3: {
                    MapSubject src = argMap();
                    Out.op("new HashMap(" + src.name + ")");
                    Map<Object, Object> m = new HashMap<>(src.map);
                    addMap(new MapSubject(newName("hm"), m, null, false, 0));
                    break;
                }
                case 4: {
                    Out.op("new LinkedHashMap()");
                    LinkedHashMap<Object, Object> m = new LinkedHashMap<>();
                    fill(m, false, rng.nextInt(12));
                    MapSubject s = new MapSubject(newName("lhm"), m, null, false, 0);
                    s.seq = m;
                    addMap(s);
                    break;
                }
                case 5: {
                    int cap = rng.between(-1, 20);
                    LinkedHashMap<Object, Object> m;
                    if (rng.chance(60)) {
                        boolean access = rng.chance(75);
                        float lf = rng.chance(5) ? -1f : 0.75f;
                        Out.op("new LinkedHashMap(" + cap + ", " + lf + ", " + access + ")");
                        m = new LinkedHashMap<>(cap, lf, access);
                    } else {
                        Out.op("new LinkedHashMap(" + cap + ")");
                        m = new LinkedHashMap<>(cap);
                    }
                    fill(m, false, rng.nextInt(12));
                    MapSubject s = new MapSubject(newName("lhm"), m, null, false, 0);
                    s.seq = m;
                    addMap(s);
                    break;
                }
                case 6: {
                    MapSubject src = argMap();
                    Out.op("new LinkedHashMap(" + src.name + ")");
                    LinkedHashMap<Object, Object> m = new LinkedHashMap<>(src.map);
                    MapSubject s = new MapSubject(newName("lhm"), m, null, src.unordered, 0);
                    s.seq = m;
                    addMap(s);
                    break;
                }
                case 7:
                case 8: {
                    Comparator<Object> c = comparator();
                    Out.op("new TreeMap(" + (c == null ? "" : "cmp") + ")");
                    TreeMap<Object, Object> m = c == null ? new TreeMap<>() : new TreeMap<>(c);
                    fill(m, true, rng.nextInt(12));
                    MapSubject s = new MapSubject(newName("tm"), m, null, false, 0);
                    s.nav = m;
                    s.seq = m;
                    addMap(s);
                    break;
                }
                case 9: {
                    MapSubject src = argMap();
                    Out.op("new TreeMap(" + src.name + ")");
                    TreeMap<Object, Object> m = new TreeMap<>(src.map);
                    MapSubject s = new MapSubject(newName("tm"), m, null, false, 0);
                    s.nav = m;
                    s.seq = m;
                    addMap(s);
                    break;
                }
                case 10: {
                    MapSubject src = pickMap();
                    if (src.nav == null) {
                        Out.op("skip");
                        return;
                    }
                    Out.op("new TreeMap((SortedMap) " + src.name + ")");
                    SortedMap<Object, Object> sm = src.nav;
                    TreeMap<Object, Object> m = new TreeMap<>(sm);
                    MapSubject s = new MapSubject(newName("tm"), m, null, false, 0);
                    s.nav = m;
                    s.seq = m;
                    addMap(s);
                    break;
                }
                case 11: {
                    Out.op("new EnumMap(Color.class)");
                    EnumMap<Color, Object> em = new EnumMap<>(Color.class);
                    int n = rng.nextInt(6);
                    for (int i = 0; i < n; i++) {
                        em.put(color(), value());
                    }
                    Map<Object, Object> m = (Map) em;
                    addMap(new MapSubject(newName("em"), m, null, false, 0));
                    break;
                }
                case 12:
                    if (rng.chance(60)) {
                        opMapOf();
                    } else if (rng.chance(50)) {
                        int n = rng.nextInt(5);
                        ArrayList<Map.Entry<Object, Object>> es = new ArrayList<>();
                        for (int i = 0; i < n; i++) {
                            Object ek = rng.chance(95) ? stringKey() : null;
                            Object ev = rng.chance(95) ? value() : null;
                            if (rng.chance(5)) {
                                es.add(null);
                            } else if (ek != null && ev != null && rng.chance(70)) {
                                es.add(Map.entry(ek, ev));
                            } else {
                                es.add(new AbstractMap.SimpleEntry<>(ek, ev));
                            }
                        }
                        Map.Entry<Object, Object>[] arr = es.toArray(new Map.Entry[0]);
                        Out.op("Map.ofEntries(" + es + ")");
                        Map<Object, Object> m = Map.ofEntries(arr);
                        addMap(new MapSubject(newName("mof"), m, null, true, 0));
                    } else {
                        MapSubject src = argMap();
                        Out.op("Map.copyOf(" + src.name + ")");
                        Map<Object, Object> m = Map.copyOf(src.map);
                        addMap(new MapSubject(newName("mof"), m, null, true, 0));
                    }
                    break;
                case 13: {
                    Object a = stringKey();
                    Object v = value();
                    if (rng.chance(50)) {
                        Out.op("new AbstractMap.SimpleEntry(" + a + ", " + v + ")");
                        Map.Entry<Object, Object> e = new AbstractMap.SimpleEntry<>(a, v);
                        addEntry("se", e);
                    } else {
                        Out.op("Map.entry(" + a + ", " + v + ")");
                        Map.Entry<Object, Object> e = Map.entry(a, v);
                        addEntry("me", e);
                    }
                    break;
                }
                default: {
                    if (rng.chance(50)) {
                        Out.op("Collections.emptyMap()");
                        addMap(new MapSubject(newName("emp"), Collections.emptyMap(), null, false, 0));
                    } else if (rng.chance(50)) {
                        Object a = key();
                        Object v = value();
                        Out.op("Collections.singletonMap(" + a + ", " + v + ")");
                        addMap(new MapSubject(newName("sgm"), Collections.singletonMap(a, v), null, false, 0));
                    } else {
                        MapSubject src = pickMap();
                        Out.op("Collections.unmodifiableMap(" + src.name + ")");
                        addMap(new MapSubject(newName("um"), Collections.unmodifiableMap(src.map), src, src.unordered, src.depth));
                    }
                    break;
                }
            }
        } catch (Throwable t) {
            Out.ex(t);
        }
    }

    static void opMapOf() {
        int n = rng.nextInt(11);
        Object[] kv = new Object[2 * n];
        for (int i = 0; i < kv.length; i++) {
            kv[i] = i % 2 == 0 ? (rng.chance(97) ? stringKey() : null) : (rng.chance(97) ? Integer.valueOf(rng.nextInt(9)) : null);
            if (i % 2 == 0 && kv[i] == null && rng.chance(80)) {
                kv[i] = "q" + i;
            }
        }
        Out.op("Map.of(" + Arrays.toString(kv) + ")");
        Map<Object, Object> m;
        switch (n) {
            case 0: m = Map.of(); break;
            case 1: m = Map.of(kv[0], kv[1]); break;
            case 2: m = Map.of(kv[0], kv[1], kv[2], kv[3]); break;
            case 3: m = Map.of(kv[0], kv[1], kv[2], kv[3], kv[4], kv[5]); break;
            case 4: m = Map.of(kv[0], kv[1], kv[2], kv[3], kv[4], kv[5], kv[6], kv[7]); break;
            case 5: m = Map.of(kv[0], kv[1], kv[2], kv[3], kv[4], kv[5], kv[6], kv[7], kv[8], kv[9]); break;
            case 6: m = Map.of(kv[0], kv[1], kv[2], kv[3], kv[4], kv[5], kv[6], kv[7], kv[8], kv[9], kv[10], kv[11]); break;
            case 7: m = Map.of(kv[0], kv[1], kv[2], kv[3], kv[4], kv[5], kv[6], kv[7], kv[8], kv[9], kv[10], kv[11], kv[12], kv[13]); break;
            case 8: m = Map.of(kv[0], kv[1], kv[2], kv[3], kv[4], kv[5], kv[6], kv[7], kv[8], kv[9], kv[10], kv[11], kv[12], kv[13], kv[14], kv[15]); break;
            case 9: m = Map.of(kv[0], kv[1], kv[2], kv[3], kv[4], kv[5], kv[6], kv[7], kv[8], kv[9], kv[10], kv[11], kv[12], kv[13], kv[14], kv[15], kv[16], kv[17]); break;
            default: m = Map.of(kv[0], kv[1], kv[2], kv[3], kv[4], kv[5], kv[6], kv[7], kv[8], kv[9], kv[10], kv[11], kv[12], kv[13], kv[14], kv[15], kv[16], kv[17], kv[18], kv[19]); break;
        }
        addMap(new MapSubject(newName("mof"), m, null, true, 0));
    }

    static void addEntry(String kind, Map.Entry<Object, Object> e) {
        if (entries.size() >= 8) {
            int i = rng.nextInt(entries.size());
            entries.remove(i);
            entryNames.remove(i);
        }
        entries.add(e);
        String name = newName(kind);
        entryNames.add(name);
        Out.val("entry", name + " " + e);
    }

    static void opNewSet() {
        int k = rng.nextInt(14);
        try {
            switch (k) {
                case 0: {
                    Out.op("new HashSet()");
                    Set<Object> s = new HashSet<>();
                    for (int i = rng.nextInt(15); i > 0; i--) {
                        s.add(key());
                    }
                    addSet(new SetSubject(newName("hs"), s, s, null, null, false, 0));
                    break;
                }
                case 1: {
                    int cap = rng.between(-1, 70);
                    Out.op("new HashSet(" + cap + ")");
                    Set<Object> s = new HashSet<>(cap);
                    for (int i = rng.nextInt(70); i > 0; i--) {
                        s.add(key());
                    }
                    addSet(new SetSubject(newName("hs"), s, s, null, null, false, 0));
                    break;
                }
                case 2: {
                    SetSubject src = argSet(false);
                    Out.op("new HashSet(" + src.name + ")");
                    Set<Object> s = new HashSet<>(src.coll);
                    addSet(new SetSubject(newName("hs"), s, s, null, null, false, 0));
                    break;
                }
                case 3: {
                    Out.op("new LinkedHashSet()");
                    LinkedHashSet<Object> s = new LinkedHashSet<>();
                    for (int i = rng.nextInt(12); i > 0; i--) {
                        s.add(key());
                    }
                    addSet(new SetSubject(newName("lhs"), s, s, null, null, false, 0));
                    break;
                }
                case 4: {
                    int cap = rng.between(-1, 20);
                    Out.op("new LinkedHashSet(" + cap + ")");
                    Set<Object> s = new LinkedHashSet<>(cap);
                    addSet(new SetSubject(newName("lhs"), s, s, null, null, false, 0));
                    break;
                }
                case 5: {
                    SetSubject src = argSet(false);
                    Out.op("new LinkedHashSet(" + src.name + ")");
                    Set<Object> s = new LinkedHashSet<>(src.coll);
                    addSet(new SetSubject(newName("lhs"), s, s, null, null, src.unordered, 0));
                    break;
                }
                case 6:
                case 7: {
                    Comparator<Object> c = comparator();
                    Out.op("new TreeSet(" + (c == null ? "" : "cmp") + ")");
                    TreeSet<Object> s = c == null ? new TreeSet<>() : new TreeSet<>(c);
                    for (int i = rng.nextInt(12); i > 0; i--) {
                        Object x = stringKey();
                        if (x != null) {
                            s.add(x);
                        }
                    }
                    SetSubject sj = new SetSubject(newName("ts"), s, s, null, null, false, 0);
                    sj.nav = s;
                    addSet(sj);
                    break;
                }
                case 8: {
                    SetSubject src = argSet();
                    Out.op("new TreeSet(" + src.name + ")");
                    TreeSet<Object> s = new TreeSet<>(src.coll);
                    SetSubject sj = new SetSubject(newName("ts"), s, s, null, null, false, 0);
                    sj.nav = s;
                    addSet(sj);
                    break;
                }
                case 9:
                    opSetOf();
                    break;
                case 10: {
                    SetSubject src = argSet(false);
                    Out.op("Set.copyOf(" + src.name + ")");
                    Set<Object> s = Set.copyOf(src.coll);
                    addSet(new SetSubject(newName("scp"), s, s, null, null, true, 0));
                    break;
                }
                case 11:
                    opEnumSet();
                    break;
                case 12: {
                    if (rng.chance(30)) {
                        Out.op("Collections.emptySet()");
                        Set<Object> s = Collections.emptySet();
                        addSet(new SetSubject(newName("ems"), s, s, null, null, false, 0));
                    } else if (rng.chance(50)) {
                        Object x = key();
                        Out.op("Collections.singleton(" + x + ")");
                        Set<Object> s = Collections.singleton(x);
                        addSet(new SetSubject(newName("sgs"), s, s, null, null, false, 0));
                    } else {
                        SetSubject src = pickSet();
                        if (src.set == null) {
                            Out.op("skip");
                            return;
                        }
                        Out.op("Collections.unmodifiableSet(" + src.name + ")");
                        Set<Object> s = Collections.unmodifiableSet(src.set);
                        addSet(new SetSubject(newName("us"), s, s, src.name, src, src.unordered, src.depth));
                    }
                    break;
                }
                default: {
                    // A view of a map.
                    MapSubject m = pickMap();
                    int which = rng.nextInt(3);
                    if (which == 0) {
                        Out.op(m.name + ".keySet()");
                        Set<Object> s = m.map.keySet();
                        addSet(new SetSubject(newName("ks"), s, s, m.name, m, m.unordered, m.depth + 1));
                    } else if (which == 1) {
                        Out.op(m.name + ".values()");
                        Collection<Object> c = m.map.values();
                        addSet(new SetSubject(newName("vs"), c, null, m.name, m, m.unordered, m.depth + 1));
                    } else {
                        Out.op(m.name + ".entrySet()");
                        Set<Map.Entry<Object, Object>> es = m.map.entrySet();
                        Set<Object> s = (Set) es;
                        addSet(new SetSubject(newName("es"), s, s, m.name, m, m.unordered, m.depth + 1));
                    }
                    break;
                }
            }
        } catch (Throwable t) {
            Out.ex(t);
        }
    }

    static void opSetOf() {
        int n = rng.nextInt(11);
        Object[] v = new Object[n];
        for (int i = 0; i < n; i++) {
            v[i] = rng.chance(97) ? (rng.chance(80) ? stringKey() : Integer.valueOf(rng.nextInt(20))) : null;
            if (v[i] == null && rng.chance(80)) {
                v[i] = "s" + i;
            }
        }
        Out.op("Set.of(" + n + " args " + Arrays.toString(v) + ")");
        Set<Object> s;
        switch (n) {
            case 0: s = Set.of(); break;
            case 1: s = Set.of(v[0]); break;
            case 2: s = Set.of(v[0], v[1]); break;
            case 3: s = Set.of(v[0], v[1], v[2]); break;
            case 4: s = Set.of(v[0], v[1], v[2], v[3]); break;
            case 5: s = Set.of(v[0], v[1], v[2], v[3], v[4]); break;
            case 6: s = Set.of(v[0], v[1], v[2], v[3], v[4], v[5]); break;
            case 7: s = Set.of(v[0], v[1], v[2], v[3], v[4], v[5], v[6]); break;
            case 8: s = Set.of(v[0], v[1], v[2], v[3], v[4], v[5], v[6], v[7]); break;
            case 9: s = Set.of(v[0], v[1], v[2], v[3], v[4], v[5], v[6], v[7], v[8]); break;
            default: s = rng.chance(50) ? Set.of(v[0], v[1], v[2], v[3], v[4], v[5], v[6], v[7], v[8], v[9]) : Set.of(v); break;
        }
        addSet(new SetSubject(newName("sof"), s, s, null, null, true, 0));
    }

    static void opEnumSet() {
        int k = rng.nextInt(7);
        EnumSet<Color> e;
        switch (k) {
            case 0:
                Out.op("EnumSet.noneOf(Color.class)");
                e = EnumSet.noneOf(Color.class);
                break;
            case 1:
                Out.op("EnumSet.allOf(Color.class)");
                e = EnumSet.allOf(Color.class);
                break;
            case 2: {
                Color a = color();
                Out.op("EnumSet.of(" + a + ")");
                e = EnumSet.of(a);
                break;
            }
            case 3: {
                Color a = color();
                Color b = color();
                Out.op("EnumSet.of(" + a + ", " + b + ")");
                e = EnumSet.of(a, b);
                break;
            }
            case 4: {
                Color a = color();
                Color b = color();
                Color c = color();
                Out.op("EnumSet.of(" + a + ", " + b + ", " + c + ")");
                e = EnumSet.of(a, b, c);
                break;
            }
            case 5: {
                Color a = color();
                Color b = color();
                Out.op("EnumSet.range(" + a + ", " + b + ")");
                e = EnumSet.range(a, b);
                break;
            }
            default: {
                ArrayList<Color> src = new ArrayList<>();
                for (int i = rng.nextInt(4); i > 0; i--) {
                    src.add(color());
                }
                if (rng.chance(50)) {
                    Out.op("EnumSet.copyOf(" + src + ")");
                    e = EnumSet.copyOf(src);
                } else {
                    EnumSet<Color> base = src.isEmpty() ? EnumSet.noneOf(Color.class) : EnumSet.copyOf(src);
                    Out.op("EnumSet.complementOf(" + base + ")");
                    e = EnumSet.complementOf(base);
                }
                break;
            }
        }
        Set<Object> s = (Set) e;
        addSet(new SetSubject(newName("ens"), s, s, null, null, false, 0));
    }

    // ---- map operations -------------------------------------------------

    static void opMap(MapSubject s) {
        Map<Object, Object> m = s.map;
        boolean typed = s.nav != null || s.name.startsWith("em");
        int k = rng.nextInt(30);
        try {
            switch (k) {
                case 0:
                    Out.op(s.name + ".size()/isEmpty()");
                    Out.val(m.size() + " " + m.isEmpty());
                    break;
                case 1: {
                    Object x = typed && s.nav != null ? stringKey() : key();
                    Out.op(s.name + ".get(" + x + ")");
                    Out.val(m.get(x));
                    break;
                }
                case 2:
                case 3: {
                    Object x = keyFor(s);
                    Object v = value();
                    Out.op(s.name + ".put(" + x + ", " + v + ")");
                    Out.val(m.put(x, v));
                    break;
                }
                case 4: {
                    Object x = keyFor(s);
                    Out.op(s.name + ".remove(" + x + ")");
                    Out.val(m.remove(x));
                    break;
                }
                case 5: {
                    Object x = keyFor(s);
                    Object v = value();
                    Out.op(s.name + ".remove(" + x + ", " + v + ")");
                    Out.val(m.remove(x, v));
                    break;
                }
                case 6: {
                    Object x = keyFor(s);
                    Out.op(s.name + ".containsKey(" + x + ")");
                    Out.val(m.containsKey(x));
                    break;
                }
                case 7: {
                    Object v = value();
                    Out.op(s.name + ".containsValue(" + v + ")");
                    Out.val(m.containsValue(v));
                    break;
                }
                case 8: {
                    MapSubject o = argMap();
                    Out.op(s.name + ".putAll(" + o.name + ")");
                    m.putAll(o.map);
                    break;
                }
                case 9:
                    if (rng.chance(30)) {
                        Out.op(s.name + ".clear()");
                        m.clear();
                    } else {
                        Out.op(s.name + ".hashCode()");
                        int h = m.hashCode();
                        Out.val(enumKeyed(s) ? "stable " + (h == m.hashCode()) : String.valueOf(h));
                    }
                    break;
                case 10: {
                    Object x = keyFor(s);
                    Object d = value();
                    Out.op(s.name + ".getOrDefault(" + x + ", " + d + ")");
                    Out.val(m.getOrDefault(x, d));
                    break;
                }
                case 11: {
                    Object x = keyFor(s);
                    Object v = value();
                    Out.op(s.name + ".putIfAbsent(" + x + ", " + v + ")");
                    Out.val(m.putIfAbsent(x, v));
                    break;
                }
                case 12: {
                    Object x = keyFor(s);
                    int mode = rng.nextInt(3);
                    Out.op(s.name + ".computeIfAbsent(" + x + ", mode " + mode + ")");
                    Out.val(m.computeIfAbsent(x, kk -> mode == 0 ? null : mode == 1 ? String.valueOf(kk) + "!" : Integer.valueOf(7)));
                    break;
                }
                case 13: {
                    Object x = keyFor(s);
                    int mode = rng.nextInt(3);
                    Out.op(s.name + ".computeIfPresent(" + x + ", mode " + mode + ")");
                    Out.val(m.computeIfPresent(x, (kk, v) -> mode == 0 ? null : mode == 1 ? String.valueOf(v) + "+" : kk));
                    break;
                }
                case 14: {
                    Object x = keyFor(s);
                    int mode = rng.nextInt(3);
                    Out.op(s.name + ".compute(" + x + ", mode " + mode + ")");
                    Out.val(m.compute(x, (kk, v) -> mode == 0 ? null : mode == 1 ? String.valueOf(v) + "*" : Integer.valueOf(String.valueOf(kk).length())));
                    break;
                }
                case 15: {
                    Object x = keyFor(s);
                    Object v = value();
                    int mode = rng.nextInt(3);
                    Out.op(s.name + ".merge(" + x + ", " + v + ", mode " + mode + ")");
                    Out.val(m.merge(x, v, (a, b) -> mode == 0 ? null : mode == 1 ? String.valueOf(a) + b : b));
                    break;
                }
                case 16: {
                    Object x = keyFor(s);
                    Object v = value();
                    Out.op(s.name + ".replace(" + x + ", " + v + ")");
                    Out.val(m.replace(x, v));
                    break;
                }
                case 17: {
                    Object x = keyFor(s);
                    Object o = value();
                    Object v = value();
                    Out.op(s.name + ".replace(" + x + ", " + o + ", " + v + ")");
                    Out.val(m.replace(x, o, v));
                    break;
                }
                case 18: {
                    StringBuilder b = new StringBuilder();
                    Out.op(s.name + ".forEach(append)");
                    m.forEach((kk, v) -> b.append(kk).append(':').append(v).append(' '));
                    Out.val(s.unordered ? "(" + b.length() + " chars)" : b.toString());
                    break;
                }
                case 19: {
                    int mode = rng.nextInt(2);
                    Out.op(s.name + ".replaceAll(mode " + mode + ")");
                    m.replaceAll((kk, v) -> mode == 0 ? String.valueOf(v) + "'" : null);
                    break;
                }
                case 20: {
                    MapSubject o = pickMap();
                    Out.op(s.name + ".equals(" + o.name + ")");
                    Out.val(m.equals(o.map) + " " + m.equals(m) + " " + m.equals(new HashMap<>(m)));
                    break;
                }
                case 21:
                case 22:
                    if (s.nav != null) {
                        opNav(s);
                    } else if (s.seq != null) {
                        opSeqMap(s);
                    } else {
                        Out.op(s.name + ".toString()");
                        Out.val(show(m, s.unordered));
                    }
                    break;
                case 23:
                    if (s.seq != null) {
                        opSeqMap(s);
                    } else {
                        Out.op(s.name + ".keySet().size()");
                        Out.val(m.keySet().size());
                    }
                    break;
                case 24: {
                    // An iterator over a view, kept live.
                    int which = rng.nextInt(3);
                    Iterator<Object> it;
                    String what;
                    if (which == 0) {
                        it = m.keySet().iterator();
                        what = "keySet";
                    } else if (which == 1) {
                        it = m.values().iterator();
                        what = "values";
                    } else {
                        Iterator<Map.Entry<Object, Object>> ei = m.entrySet().iterator();
                        it = (Iterator) ei;
                        what = "entrySet";
                    }
                    String name = newName("it");
                    Out.op(s.name + "." + what + "().iterator() as " + name);
                    addIter(name, it, s.unordered);
                    break;
                }
                case 25: {
                    // Entries from iteration, kept to set later.
                    Out.op(s.name + ".entrySet() entries");
                    int n = 0;
                    for (Map.Entry<Object, Object> e : m.entrySet()) {
                        if (n++ >= 2) {
                            break;
                        }
                        if (!s.unordered) {
                            addEntry("e", e);
                        }
                    }
                    break;
                }
                case 26: {
                    Out.op(s.name + " entries compared");
                    ArrayList<Map.Entry<Object, Object>> es = new ArrayList<>(m.entrySet());
                    if (!s.unordered) {
                        Out.val(es.size() > 1 ? es.get(0).equals(es.get(1)) + " " + (enumKeyed(s) ? "enum" : String.valueOf(es.get(0).hashCode())) : "-");
                    }
                    if (rng.chance(50) && !es.isEmpty() && !s.unordered) {
                        Comparator<Map.Entry<Object, Object>> ck = (Comparator) Map.Entry.comparingByKey();
                        Comparator<Map.Entry<Object, Object>> cv = (Comparator) Map.Entry.comparingByValue();
                        try {
                            es.sort(ck);
                            Out.val("byKey " + es);
                        } catch (Throwable t) {
                            Out.ex(t);
                        }
                        try {
                            es.sort(cv);
                            Out.val("byValue " + es);
                        } catch (Throwable t) {
                            Out.ex(t);
                        }
                        Comparator<Object> c = (x, y) -> String.valueOf(x).compareTo(String.valueOf(y));
                        es.sort(Map.Entry.comparingByKey(c));
                        Out.val("byKey(c) " + es);
                        es.sort(Map.Entry.comparingByValue(c));
                        Out.val("byValue(c) " + es);
                    }
                    break;
                }
                case 27: {
                    if (s.name.startsWith("em")) {
                        Color c = color();
                        Object v = value();
                        EnumMap<Color, Object> em = (EnumMap) m;
                        Out.op("((EnumMap) " + s.name + ").put(" + c + ", " + v + ")");
                        Out.val(em.put(c, v));
                    } else {
                        Out.op(s.name + ".values().contains/remove");
                        Object v = value();
                        Out.val(m.values().contains(v) + " " + m.values().remove(v));
                    }
                    break;
                }
                default: {
                    if (s.depth < 2 && s.nav != null && rng.chance(70)) {
                        opNavView(s);
                    } else {
                        Out.op(s.name + ".keySet().removeIf/retainAll");
                        if (rng.chance(50)) {
                            String p = String.valueOf(stringKey());
                            Out.val(m.keySet().removeIf(x -> String.valueOf(x).startsWith(p)));
                        } else {
                            Out.val(m.entrySet().retainAll(new ArrayList<>(m.entrySet()).subList(0, m.size() / 2)));
                        }
                    }
                    break;
                }
            }
        } catch (Throwable t) {
            Out.ex(t);
        }
        state(s);
    }

    static Object keyFor(MapSubject s) {
        if (s.name.startsWith("em")) {
            return rng.chance(90) ? color() : rng.chance(50) ? "RED" : null;
        }
        if (s.nav != null) {
            return rng.chance(95) ? stringKey() : Integer.valueOf(1);
        }
        return key();
    }

    static void opNav(MapSubject s) {
        NavigableMap<Object, Object> m = s.nav;
        int k = rng.nextInt(18);
        Object x = keyFor(s);
        switch (k) {
            case 0: Out.op(s.name + ".firstKey()"); Out.val(m.firstKey()); break;
            case 1: Out.op(s.name + ".lastKey()"); Out.val(m.lastKey()); break;
            case 2: Out.op(s.name + ".firstEntry()"); Out.val(m.firstEntry()); break;
            case 3: Out.op(s.name + ".lastEntry()"); Out.val(m.lastEntry()); break;
            case 4: Out.op(s.name + ".pollFirstEntry()"); Out.val(m.pollFirstEntry()); break;
            case 5: Out.op(s.name + ".pollLastEntry()"); Out.val(m.pollLastEntry()); break;
            case 6: Out.op(s.name + ".floorKey(" + x + ")"); Out.val(m.floorKey(x)); break;
            case 7: Out.op(s.name + ".ceilingKey(" + x + ")"); Out.val(m.ceilingKey(x)); break;
            case 8: Out.op(s.name + ".lowerKey(" + x + ")"); Out.val(m.lowerKey(x)); break;
            case 9: Out.op(s.name + ".higherKey(" + x + ")"); Out.val(m.higherKey(x)); break;
            case 10: Out.op(s.name + ".floorEntry(" + x + ")"); Out.val(m.floorEntry(x)); break;
            case 11: Out.op(s.name + ".ceilingEntry(" + x + ")"); Out.val(m.ceilingEntry(x)); break;
            case 12: Out.op(s.name + ".lowerEntry(" + x + ")"); Out.val(m.lowerEntry(x)); break;
            case 13: Out.op(s.name + ".higherEntry(" + x + ")"); Out.val(m.higherEntry(x)); break;
            case 14: {
                Out.op(s.name + ".comparator() != null");
                Comparator<? super Object> c = m.comparator();
                Out.val(c != null);
                if (s.root == null && m instanceof TreeMap<Object, Object> tm) {
                    Out.val("treemap.comparator", tm.comparator() != null);
                }
                break;
            }
            case 15: {
                Entry1: {
                    Map.Entry<Object, Object> e = m.firstEntry();
                    Out.op(s.name + ".firstEntry().setValue(x)");
                    if (e != null) {
                        e.setValue("x");
                    }
                }
                break;
            }
            case 16: {
                SortedMap<Object, Object> sm = m;
                Out.op("((SortedMap) " + s.name + ").firstKey()/lastKey()/comparator()");
                Out.val(sm.firstKey() + " " + sm.lastKey() + " " + (sm.comparator() != null));
                break;
            }
            default: {
                Out.op(s.name + ".descendingKeySet() and navigableKeySet()");
                Out.val(m.descendingKeySet() + " " + m.navigableKeySet());
                if (s.root == null && m instanceof TreeMap<Object, Object> tm) {
                    Out.val("treemap", tm.descendingKeySet() + " " + tm.navigableKeySet());
                }
                break;
            }
        }
    }

    static void opNavView(MapSubject s) {
        NavigableMap<Object, Object> m = s.nav;
        Object a = keyFor(s);
        Object b = keyFor(s);
        boolean ia = rng.chance(50);
        boolean ib = rng.chance(50);
        int k = rng.nextInt(9);
        NavigableMap<Object, Object> v;
        String what;
        switch (k) {
            case 0: what = "subMap(" + a + ", " + ia + ", " + b + ", " + ib + ")"; Out.op(s.name + "." + what); v = m.subMap(a, ia, b, ib); break;
            case 1: what = "headMap(" + a + ", " + ia + ")"; Out.op(s.name + "." + what); v = m.headMap(a, ia); break;
            case 2: what = "tailMap(" + a + ", " + ia + ")"; Out.op(s.name + "." + what); v = m.tailMap(a, ia); break;
            case 3: what = "descendingMap()"; Out.op(s.name + "." + what); v = m.descendingMap(); break;
            case 4: what = "reversed()"; Out.op(s.name + "." + what); v = m.reversed(); break;
            case 5: {
                what = "subMap(" + a + ", " + b + ")";
                Out.op("((SortedMap) " + s.name + ")." + what);
                SortedMap<Object, Object> sm = m;
                SortedMap<Object, Object> r = sm.subMap(a, b);
                MapSubject n = new MapSubject(newName("smv"), r, s, false, s.depth + 1);
                addMap(n);
                return;
            }
            case 6: {
                what = "headMap(" + a + ")";
                Out.op("((SortedMap) " + s.name + ")." + what);
                SortedMap<Object, Object> sm = m;
                addMap(new MapSubject(newName("smv"), sm.headMap(a), s, false, s.depth + 1));
                return;
            }
            case 7: {
                what = "tailMap(" + a + ")";
                Out.op("((SortedMap) " + s.name + ")." + what);
                SortedMap<Object, Object> sm = m;
                addMap(new MapSubject(newName("smv"), sm.tailMap(a), s, false, s.depth + 1));
                return;
            }
            default: {
                if (s.root == null && m instanceof TreeMap<Object, Object> tm) {
                    what = "subMap(" + a + ", " + ia + ", " + b + ", " + ib + ") on TreeMap";
                    Out.op(s.name + "." + what);
                    v = tm.subMap(a, ia, b, ib);
                } else {
                    what = "navigableKeySet()";
                    Out.op(s.name + "." + what);
                    NavigableSet<Object> ns = m.navigableKeySet();
                    SetSubject sj = new SetSubject(newName("nks"), ns, ns, s.name, s, false, s.depth + 1);
                    sj.nav = ns;
                    addSet(sj);
                    return;
                }
                break;
            }
        }
        MapSubject n = new MapSubject(newName("nmv"), v, s, false, s.depth + 1);
        n.nav = v;
        n.seq = v;
        addMap(n);
    }

    static void opSeqMap(MapSubject s) {
        SequencedMap<Object, Object> m = s.seq;
        int k = rng.nextInt(11);
        Object x = keyFor(s);
        Object v = value();
        switch (k) {
            case 0: Out.op("((SequencedMap) " + s.name + ").firstEntry()"); Out.val(m.firstEntry()); break;
            case 1: Out.op("((SequencedMap) " + s.name + ").lastEntry()"); Out.val(m.lastEntry()); break;
            case 2: Out.op("((SequencedMap) " + s.name + ").pollFirstEntry()"); Out.val(m.pollFirstEntry()); break;
            case 3: Out.op("((SequencedMap) " + s.name + ").pollLastEntry()"); Out.val(m.pollLastEntry()); break;
            case 4: Out.op("((SequencedMap) " + s.name + ").putFirst(" + x + ", " + v + ")"); Out.val(m.putFirst(x, v)); break;
            case 5: Out.op("((SequencedMap) " + s.name + ").putLast(" + x + ", " + v + ")"); Out.val(m.putLast(x, v)); break;
            case 6: {
                if (s.depth >= 2) {
                    Out.op("skip");
                    return;
                }
                Out.op("((SequencedMap) " + s.name + ").reversed()");
                SequencedMap<Object, Object> r = m.reversed();
                MapSubject n = new MapSubject(newName("rsm"), r, s, false, s.depth + 1);
                n.seq = r;
                addMap(n);
                break;
            }
            case 7: {
                Out.op("((SequencedMap) " + s.name + ").sequencedKeySet()");
                SequencedSet<Object> ks = m.sequencedKeySet();
                Out.val(ks.toString() + " " + ks.reversed());
                if (rng.chance(30) && !ks.isEmpty()) {
                    Out.val("removeFirst", ks.removeFirst());
                }
                break;
            }
            case 8: {
                Out.op("((SequencedMap) " + s.name + ").sequencedValues()");
                SequencedCollection<Object> vs = m.sequencedValues();
                Out.val(vs.toString() + " " + vs.reversed());
                if (rng.chance(30) && !vs.isEmpty()) {
                    Out.val("removeLast", vs.removeLast());
                }
                break;
            }
            case 9: {
                Out.op("((SequencedMap) " + s.name + ").sequencedEntrySet()");
                SequencedSet<Map.Entry<Object, Object>> es = m.sequencedEntrySet();
                Out.val(es.toString() + " " + es.reversed());
                break;
            }
            default: {
                if (m instanceof LinkedHashMap<Object, Object> lhm && s.root == null) {
                    Out.op("((LinkedHashMap) " + s.name + ") get/put/keySet");
                    lhm.get(x);
                    lhm.put(x, v);
                    Out.val(lhm.keySet());
                } else {
                    Out.op("((SequencedMap) " + s.name + ").toString()");
                    Out.val(m.toString());
                }
                break;
            }
        }
    }

    // ---- set and view operations ---------------------------------------

    static Object elementFor(SetSubject s) {
        if (s.name.startsWith("ens")) {
            return rng.chance(90) ? color() : "RED";
        }
        if (s.name.startsWith("es")) {
            if (rng.chance(50)) {
                return new AbstractMap.SimpleEntry<Object, Object>(stringKey(), value());
            }
            return rng.chance(20) ? null : "notAnEntry";
        }
        if (s.nav != null) {
            return rng.chance(95) ? stringKey() : Integer.valueOf(2);
        }
        return key();
    }

    static void opSet(SetSubject s) {
        Collection<Object> c = s.coll;
        int k = rng.nextInt(22);
        try {
            switch (k) {
                case 0: Out.op(s.name + ".size()/isEmpty()"); Out.val(c.size() + " " + c.isEmpty()); break;
                case 1: {
                    Object x = elementFor(s);
                    Out.op(s.name + ".contains(" + x + ")");
                    Out.val(c.contains(x));
                    break;
                }
                case 2:
                case 3: {
                    Object x = elementFor(s);
                    Out.op(s.name + ".add(" + x + ")");
                    Out.val(c.add(x));
                    break;
                }
                case 4: {
                    Object x = elementFor(s);
                    Out.op(s.name + ".remove(" + x + ")");
                    Out.val(c.remove(x));
                    break;
                }
                case 5: {
                    SetSubject o = argSet(false);
                    Out.op(s.name + ".addAll(" + o.name + ")");
                    Out.val(c.addAll(o.coll));
                    break;
                }
                case 6: {
                    SetSubject o = argSet();
                    Out.op(s.name + ".removeAll(" + o.name + ")");
                    Out.val(c.removeAll(o.coll));
                    break;
                }
                case 7: {
                    SetSubject o = argSet();
                    Out.op(s.name + ".retainAll(" + o.name + ")");
                    Out.val(c.retainAll(o.coll));
                    break;
                }
                case 8: {
                    SetSubject o = argSet();
                    Out.op(s.name + ".containsAll(" + o.name + ")");
                    Out.val(c.containsAll(o.coll));
                    break;
                }
                case 9: {
                    String p = String.valueOf(stringKey());
                    Out.op(s.name + ".removeIf(startsWith " + p + ")");
                    Out.val(c.removeIf(x -> String.valueOf(x).startsWith(p)));
                    break;
                }
                case 10:
                    if (rng.chance(30)) {
                        Out.op(s.name + ".clear()");
                        c.clear();
                    } else {
                        Out.op(s.name + ".hashCode()");
                        Out.val(s.set == null ? "values" : enumKeyed(s) ? "stable " + (c.hashCode() == c.hashCode()) : String.valueOf(c.hashCode()));
                    }
                    break;
                case 11: {
                    SetSubject o = pickSet();
                    Out.op(s.name + ".equals(" + o.name + ")");
                    Out.val(s.set == null ? "values" : c.equals(o.coll) + " " + (holdsEntries(s) ? "entries" : String.valueOf(c.equals(new HashSet<>(c)))));
                    break;
                }
                case 12: {
                    Out.op(s.name + ".toArray()");
                    Object[] a = c.toArray();
                    Out.val(s.unordered ? "length " + a.length : Arrays.toString(a));
                    break;
                }
                case 13: {
                    String name = newName("it");
                    Out.op(s.name + ".iterator() as " + name);
                    addIter(name, c.iterator(), s.unordered);
                    break;
                }
                case 14: {
                    StringBuilder b = new StringBuilder();
                    Out.op(s.name + ".forEach(append)");
                    c.forEach(x -> b.append(x).append(' '));
                    Out.val(s.unordered ? "(" + b.length() + ")" : b.toString());
                    break;
                }
                case 15:
                case 16:
                case 17:
                    if (s.nav != null) {
                        opNavSet(s);
                    } else {
                        Out.op(s.name + ".stream().count()");
                        Out.val(c.stream().count());
                    }
                    break;
                case 18: {
                    if (s.set != null && !s.unordered && rng.chance(50)) {
                        if (s.set instanceof SequencedSet<Object> ss) {
                            Out.op("((SequencedSet) " + s.name + ").reversed()");
                            SequencedSet<Object> r = ss.reversed();
                            if (s.depth < 2) {
                                addSet(new SetSubject(newName("rss"), r, r, s.name, s, false, s.depth + 1));
                            }
                        } else {
                            Out.op(s.name + " is not sequenced");
                        }
                    } else {
                        Object x = elementFor(s);
                        Out.op(s.name + " add then contains " + x);
                        Out.val(c.add(x) + " " + c.contains(x));
                    }
                    break;
                }
                case 19: {
                    if (s.set instanceof SequencedSet<Object> ss && !s.unordered) {
                        Object x = elementFor(s);
                        int w = rng.nextInt(6);
                        String[] names = {"getFirst", "getLast", "removeFirst", "removeLast", "addFirst", "addLast"};
                        Out.op("((SequencedSet) " + s.name + ")." + names[w] + "(" + (w >= 4 ? x : "") + ")");
                        switch (w) {
                            case 0: Out.val(ss.getFirst()); break;
                            case 1: Out.val(ss.getLast()); break;
                            case 2: Out.val(ss.removeFirst()); break;
                            case 3: Out.val(ss.removeLast()); break;
                            case 4: ss.addFirst(x); break;
                            default: ss.addLast(x); break;
                        }
                    } else {
                        Out.op(s.name + ".stream().count()");
                        Out.val(c.stream().count());
                    }
                    break;
                }
                case 20: {
                    if (s.name.startsWith("es") && s.coll.size() > 0 && !s.unordered) {
                        Out.op(s.name + " first entry setValue");
                        Iterator<Object> it = c.iterator();
                        Map.Entry<Object, Object> e = (Map.Entry) it.next();
                        Out.val(e.setValue(value()));
                        Out.val(e.getKey() + " " + e.getValue() + " " + (enumKeyed(s) ? "enum" : String.valueOf(e.hashCode())) + " " + e);
                    } else {
                        Out.op(s.name + ".toString()");
                        Out.val(show(c, s.unordered));
                    }
                    break;
                }
                default: {
                    if (s.set != null) {
                        Out.op("Collections.disjoint(" + s.name + ", ...)");
                        SetSubject o = argSet();
                        Out.val(Collections.disjoint(c, o.coll));
                    } else {
                        Out.op(s.name + ".contains(null)");
                        Out.val(c.contains(null));
                    }
                    break;
                }
            }
        } catch (Throwable t) {
            Out.ex(t);
        }
        state(s);
    }

    static void opNavSet(SetSubject s) {
        NavigableSet<Object> n = s.nav;
        Object x = elementFor(s);
        Object y = elementFor(s);
        boolean ix = rng.chance(50);
        boolean iy = rng.chance(50);
        int k = rng.nextInt(20);
        switch (k) {
            case 0: Out.op(s.name + ".first()"); Out.val(n.first()); break;
            case 1: Out.op(s.name + ".last()"); Out.val(n.last()); break;
            case 2: Out.op(s.name + ".floor(" + x + ")"); Out.val(n.floor(x)); break;
            case 3: Out.op(s.name + ".ceiling(" + x + ")"); Out.val(n.ceiling(x)); break;
            case 4: Out.op(s.name + ".lower(" + x + ")"); Out.val(n.lower(x)); break;
            case 5: Out.op(s.name + ".higher(" + x + ")"); Out.val(n.higher(x)); break;
            case 6: Out.op(s.name + ".pollFirst()"); Out.val(n.pollFirst()); break;
            case 7: Out.op(s.name + ".pollLast()"); Out.val(n.pollLast()); break;
            case 8: {
                StringBuilder b = new StringBuilder();
                Out.op(s.name + ".descendingIterator()");
                for (Iterator<Object> it = n.descendingIterator(); it.hasNext(); ) {
                    b.append(it.next()).append(' ');
                }
                Out.val(b.toString());
                break;
            }
            case 9: Out.op(s.name + ".comparator() != null"); Out.val(n.comparator() != null); break;
            case 10: {
                SortedSet<Object> ss = n;
                int w = rng.nextInt(6);
                String[] names = {"getFirst", "getLast", "removeFirst", "removeLast", "addFirst", "addLast"};
                Out.op("((SortedSet) " + s.name + ")." + names[w] + "()");
                switch (w) {
                    case 0: Out.val(ss.getFirst()); break;
                    case 1: Out.val(ss.getLast()); break;
                    case 2: Out.val(ss.removeFirst()); break;
                    case 3: Out.val(ss.removeLast()); break;
                    case 4: ss.addFirst(x); break;
                    default: ss.addLast(x); break;
                }
                break;
            }
            case 11: {
                SortedSet<Object> ss = n;
                Out.op("((SortedSet) " + s.name + ").first()/last()/comparator()");
                Out.val(ss.first() + " " + ss.last() + " " + (ss.comparator() != null));
                break;
            }
            default: {
                if (s.depth >= 2) {
                    Out.op(s.name + ".size()");
                    Out.val(n.size());
                    return;
                }
                NavigableSet<Object> v = null;
                SortedSet<Object> sv = null;
                String what;
                switch (k % 8) {
                    case 0: what = "headSet(" + x + ", " + ix + ")"; Out.op(s.name + "." + what); v = n.headSet(x, ix); break;
                    case 1: what = "tailSet(" + x + ", " + ix + ")"; Out.op(s.name + "." + what); v = n.tailSet(x, ix); break;
                    case 2: what = "subSet(" + x + ", " + ix + ", " + y + ", " + iy + ")"; Out.op(s.name + "." + what); v = n.subSet(x, ix, y, iy); break;
                    case 3: what = "descendingSet()"; Out.op(s.name + "." + what); v = n.descendingSet(); break;
                    case 4: what = "reversed()"; Out.op(s.name + "." + what); v = n.reversed(); break;
                    case 5: { what = "headSet(" + x + ")"; Out.op("((SortedSet) " + s.name + ")." + what); SortedSet<Object> ss = n; sv = ss.headSet(x); break; }
                    case 6: { what = "tailSet(" + x + ")"; Out.op("((SortedSet) " + s.name + ")." + what); SortedSet<Object> ss = n; sv = ss.tailSet(x); break; }
                    default: { what = "subSet(" + x + ", " + y + ")"; Out.op("((SortedSet) " + s.name + ")." + what); SortedSet<Object> ss = n; sv = ss.subSet(x, y); break; }
                }
                if (v != null) {
                    SetSubject sj = new SetSubject(newName("nsv"), v, v, s.name, s, false, s.depth + 1);
                    sj.nav = v;
                    addSet(sj);
                } else {
                    Set<Object> st = sv;
                    addSet(new SetSubject(newName("ssv"), sv, st, s.name, s, false, s.depth + 1));
                    SortedSet<Object> rv = sv.reversed();
                    Out.val("reversed", rv);
                }
                break;
            }
        }
    }

    static void addIter(String name, Iterator<Object> it, boolean unordered) {
        if (iters.size() >= 8) {
            iters.remove(0);
            iterNames.remove(0);
            iterUnordered.remove(0);
        }
        iters.add(it);
        iterNames.add(name);
        iterUnordered.add(unordered);
    }

    static void opIter() {
        int i = rng.nextInt(iters.size());
        Iterator<Object> it = iters.get(i);
        String name = iterNames.get(i);
        boolean unordered = iterUnordered.get(i);
        int k = rng.nextInt(10);
        try {
            if (k < 3) {
                Out.op(name + ".hasNext()");
                Out.val(it.hasNext());
            } else if (k < 7) {
                Out.op(name + ".next()");
                Object x = it.next();
                Out.val(unordered ? "(an element)" : x);
                if (x instanceof Map.Entry && !unordered && rng.chance(40)) {
                    addEntry("ie", (Map.Entry) x);
                }
            } else if (k < 9) {
                Out.op(name + ".remove()");
                it.remove();
            } else {
                StringBuilder b = new StringBuilder();
                int[] n = {0};
                Out.op(name + ".forEachRemaining(append)");
                it.forEachRemaining(x -> {
                    b.append(x).append(' ');
                    n[0]++;
                });
                Out.val(unordered ? "(" + n[0] + " elements)" : b.toString());
            }
        } catch (Throwable t) {
            Out.ex(t);
        }
    }

    static void opEntry() {
        int i = rng.nextInt(entries.size());
        Map.Entry<Object, Object> e = entries.get(i);
        String name = entryNames.get(i);
        int k = rng.nextInt(5);
        try {
            switch (k) {
                case 0: Out.op(name + ".getKey()/getValue()"); Out.val(e.getKey() + " " + e.getValue()); break;
                case 1: {
                    Object v = value();
                    Out.op(name + ".setValue(" + v + ")");
                    Out.val(e.setValue(v));
                    break;
                }
                case 2:
                    Out.op(name + ".hashCode()");
                    Out.val(e.getKey() instanceof Enum ? "enum " + (e.hashCode() == e.hashCode()) : String.valueOf(e.hashCode()));
                    break;
                case 3: {
                    Map.Entry<Object, Object> o = entries.get(rng.nextInt(entries.size()));
                    Out.op(name + ".equals(other)");
                    Out.val(e.equals(o) + " " + e.equals(e) + " " + e.equals(new AbstractMap.SimpleEntry<>(e.getKey(), e.getValue())));
                    break;
                }
                default: {
                    Out.op(name + ".toString()");
                    // A detached EnumMap entry prints as Object.toString:
                    // its identity hash differs between JVM runs.
                    String t = e.toString();
                    String plain = e.getClass().getName() + "@";
                    Out.val(t.startsWith(plain) && t.substring(plain.length()).matches("[0-9a-f]+") ? plain + "<identity hash>" : t);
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
        Map<Object, Object> m0 = new HashMap<>();
        fill(m0, false, 6);
        addMap(new MapSubject(newName("hm"), m0, null, false, 0));
        Set<Object> s0 = new HashSet<>();
        s0.add("a");
        addSet(new SetSubject(newName("hs"), s0, s0, null, null, false, 0));
        for (int n = 0; n < ops; n++) {
            int k = rng.nextInt(100);
            if (k < 8) {
                opNewMap();
            } else if (k < 16) {
                opNewSet();
            } else if (k < 26 && !iters.isEmpty()) {
                opIter();
            } else if (k < 31 && !entries.isEmpty()) {
                opEntry();
            } else if (k < 64) {
                opMap(pickMap());
            } else {
                opSet(pickSet());
            }
        }
        Out.flush();
    }
}
