package gen.concurrent;

import gen.common.Out;
import gen.common.Rng;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Collection;
import java.util.Collections;
import java.util.HashMap;
import java.util.Iterator;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.concurrent.BlockingQueue;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.ConcurrentMap;
import java.util.concurrent.CopyOnWriteArraySet;
import java.util.concurrent.LinkedBlockingQueue;
import java.util.concurrent.TimeUnit;

/**
 * The concurrent collections in single-threaded use: ConcurrentHashMap
 * (every Map method, compute and merge with nulls, its key set views,
 * newKeySet, mappingCount, contains), CopyOnWriteArraySet (snapshot
 * iterators across mutations) and LinkedBlockingQueue (every
 * BlockingQueue method that does not wait). A ConcurrentHashMap or a
 * LinkedBlockingQueue is not modified while one of its iterators is
 * live, except through that iterator: their iterators are weakly
 * consistent (a Known difference). After the random operations, a second
 * phase (collisions) puts ConcurrentHashMaps through colliding keys and
 * takes iterators across the changes they themselves make: bins that
 * treeify and untreeify, doublings that split them, copies and putAll
 * that presize.
 *
 * Arguments: seed, number of operations.
 */
public class Main {
    static Rng rng;
    static final String[] KEYS = {"a", "b", "c", "Aa", "BB", "AaAa", "BBBB", "x", "y", "z"};

    static final ArrayList<ConcurrentHashMap<Object, Object>> maps = new ArrayList<>();
    static final ArrayList<Set<Object>> keySets = new ArrayList<>();
    static final ArrayList<CopyOnWriteArraySet<Object>> cows = new ArrayList<>();
    static final ArrayList<LinkedBlockingQueue<Object>> queues = new ArrayList<>();
    static Iterator<Object> cowIt;
    static int made;

    static Object key() {
        int k = rng.nextInt(100);
        if (k < 60) {
            return KEYS[rng.nextInt(KEYS.length)];
        }
        if (k < 80) {
            return "k" + rng.nextInt(80);
        }
        if (k < 95) {
            return Integer.valueOf(rng.between(-3, 40));
        }
        return null;
    }

    static Object value() {
        int k = rng.nextInt(100);
        if (k < 70) {
            return Integer.valueOf(rng.nextInt(10));
        }
        if (k < 92) {
            return "v" + rng.nextInt(4);
        }
        return null;
    }

    static String err(Throwable t) {
        return "!! " + t.getClass().getName() + ": " + t.getMessage();
    }

    static String show(Object o) {
        try {
            return String.valueOf(o);
        } catch (Throwable t) {
            return err(t);
        }
    }

    static <T> T pick(ArrayList<T> l) {
        return l.get(rng.nextInt(l.size()));
    }

    static <T> void keep(ArrayList<T> l, T x) {
        if (l.size() >= 5) {
            l.remove(rng.nextInt(l.size()));
        }
        l.add(x);
    }

    static void fill(Map<Object, Object> m, int n) {
        for (int i = 0; i < n; i++) {
            Object k = key();
            Object v = value();
            if (k != null && v != null) {
                m.put(k, v);
            }
        }
    }

    // ---- ConcurrentHashMap ----------------------------------------------

    static void opNewMap() {
        try {
            int k = rng.nextInt(5);
            ConcurrentHashMap<Object, Object> m;
            if (k == 0) {
                Out.op("new ConcurrentHashMap()");
                m = new ConcurrentHashMap<>();
            } else if (k == 1) {
                int cap = rng.between(-1, 70);
                Out.op("new ConcurrentHashMap(" + cap + ")");
                m = new ConcurrentHashMap<>(cap);
            } else if (k == 2) {
                int cap = rng.between(-1, 40);
                float lf = rng.chance(10) ? 0f : 0.25f + rng.nextInt(8) * 0.25f;
                Out.op("new ConcurrentHashMap(" + cap + ", " + lf + ")");
                m = new ConcurrentHashMap<>(cap, lf);
            } else {
                Map<Object, Object> src = new HashMap<>();
                fill(src, rng.nextInt(30));
                if (rng.chance(10)) {
                    src.put("nullValue", null);
                }
                if (k == 4 && !maps.isEmpty()) {
                    src = pick(maps);
                }
                Out.op("new ConcurrentHashMap(" + show(src) + ")");
                m = new ConcurrentHashMap<>(src);
            }
            fill(m, rng.nextInt(20));
            keep(maps, m);
            Out.val("made", show(m));
        } catch (Throwable t) {
            Out.ex(t);
        }
    }

    static void opMap() {
        ConcurrentHashMap<Object, Object> m = pick(maps);
        ConcurrentMap<Object, Object> cm = m;
        int k = rng.nextInt(30);
        Object key = key();
        Object v = value();
        try {
            switch (k) {
                case 0: Out.op("size/isEmpty/mappingCount"); Out.val(m.size() + " " + m.isEmpty() + " " + m.mappingCount()); break;
                case 1: Out.op("get(" + key + ")"); Out.val(m.get(key)); break;
                case 2:
                case 3: Out.op("put(" + key + ", " + v + ")"); Out.val(m.put(key, v)); break;
                case 4: Out.op("remove(" + key + ")"); Out.val(m.remove(key)); break;
                case 5: Out.op("remove(" + key + ", " + v + ")"); Out.val(m.remove(key, v)); break;
                case 6: Out.op("containsKey(" + key + ")"); Out.val(m.containsKey(key)); break;
                case 7: Out.op("containsValue(" + v + ")"); Out.val(m.containsValue(v)); break;
                case 8: Out.op("contains(" + v + ")"); Out.val(m.contains(v)); break;
                case 9: {
                    Map<Object, Object> src = new HashMap<>();
                    fill(src, rng.nextInt(10));
                    if (rng.chance(10)) {
                        src.put("n", null);
                    }
                    Out.op("putAll(" + src + ")");
                    m.putAll(src);
                    break;
                }
                case 10:
                    if (rng.chance(20)) {
                        Out.op("clear()");
                        m.clear();
                    } else {
                        Out.op("hashCode()");
                        Out.val(m.hashCode());
                    }
                    break;
                case 11: Out.op("getOrDefault(" + key + ", " + v + ")"); Out.val(m.getOrDefault(key, v)); break;
                case 12: Out.op("putIfAbsent(" + key + ", " + v + ")"); Out.val(cm.putIfAbsent(key, v)); break;
                case 13: {
                    int mode = rng.nextInt(3);
                    Out.op("computeIfAbsent(" + key + ", mode " + mode + ")");
                    Out.val(m.computeIfAbsent(key, kk -> mode == 0 ? null : mode == 1 ? kk + "!" : Integer.valueOf(7)));
                    break;
                }
                case 14: {
                    int mode = rng.nextInt(3);
                    Out.op("computeIfPresent(" + key + ", mode " + mode + ")");
                    Out.val(m.computeIfPresent(key, (kk, old) -> mode == 0 ? null : mode == 1 ? old + "+" : kk));
                    break;
                }
                case 15: {
                    int mode = rng.nextInt(3);
                    Out.op("compute(" + key + ", mode " + mode + ")");
                    Out.val(m.compute(key, (kk, old) -> mode == 0 ? null : mode == 1 ? old + "*" : Integer.valueOf(String.valueOf(kk).length())));
                    break;
                }
                case 16: {
                    int mode = rng.nextInt(3);
                    Out.op("merge(" + key + ", " + v + ", mode " + mode + ")");
                    Out.val(m.merge(key, v, (a, b) -> mode == 0 ? null : mode == 1 ? a + "" + b : b));
                    break;
                }
                case 17: Out.op("replace(" + key + ", " + v + ")"); Out.val(m.replace(key, v)); break;
                case 18: {
                    Object o = value();
                    Out.op("replace(" + key + ", " + o + ", " + v + ")");
                    Out.val(m.replace(key, o, v));
                    break;
                }
                case 19: {
                    StringBuilder b = new StringBuilder();
                    Out.op("forEach(append)");
                    m.forEach((kk, vv) -> b.append(kk).append(':').append(vv).append(' '));
                    Out.val(b.toString());
                    break;
                }
                case 20: {
                    int mode = rng.nextInt(3);
                    Out.op("replaceAll(mode " + mode + ")");
                    m.replaceAll((kk, vv) -> mode == 0 ? vv + "'" : mode == 1 ? null : vv);
                    break;
                }
                case 21: {
                    ConcurrentHashMap<Object, Object> o = pick(maps);
                    Out.op("equals(other)");
                    Out.val(m.equals(o) + " " + m.equals(m) + " " + m.equals(new HashMap<>(m)) + " " + new HashMap<>(m).equals(m));
                    break;
                }
                case 22: Out.op("toString()"); Out.val(m.toString()); break;
                case 23: {
                    // An iterator used to its end, removing as it goes, with
                    // nothing else touching the map meanwhile.
                    int which = rng.nextInt(3);
                    Out.op("iterate " + which + " removing some");
                    StringBuilder b = new StringBuilder();
                    Iterator<?> it = which == 0 ? m.keySet().iterator() : which == 1 ? m.values().iterator() : m.entrySet().iterator();
                    while (it.hasNext()) {
                        Object x = it.next();
                        b.append(x).append(' ');
                        if (rng.chance(30)) {
                            it.remove();
                        }
                    }
                    try {
                        it.next();
                    } catch (Throwable t) {
                        b.append(err(t));
                    }
                    try {
                        it.remove();
                    } catch (Throwable t) {
                        b.append(' ').append(err(t));
                    }
                    Out.val(b.toString());
                    break;
                }
                case 24: {
                    Out.op("entries setValue");
                    StringBuilder b = new StringBuilder();
                    for (Map.Entry<Object, Object> e : m.entrySet()) {
                        if (rng.chance(40)) {
                            Object nv = value();
                            try {
                                b.append(e.setValue(nv)).append("->").append(nv).append(' ');
                            } catch (Throwable t) {
                                b.append(err(t)).append(' ');
                            }
                        }
                        b.append(e.getKey()).append('=').append(e.getValue()).append('/').append(e.hashCode()).append(' ');
                    }
                    Out.val(b.toString());
                    break;
                }
                case 25: {
                    Set<Object> ks = m.keySet();
                    keep(keySets, ks);
                    Out.op("keySet()");
                    Out.val(ks.size() + " " + ks.contains(key) + " " + ks);
                    break;
                }
                case 26: {
                    Collection<Object> vs = m.values();
                    Out.op("values() ops");
                    Out.val(vs.size() + " " + vs.contains(v) + " " + vs.remove(v) + " " + vs);
                    break;
                }
                case 27: {
                    Set<Map.Entry<Object, Object>> es = m.entrySet();
                    Out.op("entrySet() ops");
                    Map.Entry<Object, Object> probe = new java.util.AbstractMap.SimpleEntry<>(key, v);
                    Out.val(es.size() + " " + es.contains(probe) + " " + es.remove(probe) + " " + es);
                    break;
                }
                case 28: {
                    String p = String.valueOf(key);
                    Out.op("keySet/values/entrySet removeIf/removeAll/retainAll " + p);
                    int w = rng.nextInt(4);
                    if (w == 0) {
                        Out.val(m.keySet().removeIf(x -> String.valueOf(x).startsWith(p)));
                    } else if (w == 1) {
                        Out.val(m.values().removeIf(x -> x instanceof String));
                    } else if (w == 2) {
                        Out.val(m.keySet().removeAll(Arrays.asList("a", "b", 3)));
                    } else {
                        Out.val(m.keySet().retainAll(new ArrayList<>(Arrays.asList(KEYS))));
                    }
                    break;
                }
                default: {
                    Out.op("keySet().add(" + key + ")");
                    Out.val(m.keySet().add(key));
                    break;
                }
            }
        } catch (Throwable t) {
            Out.ex(t);
        }
        Out.state(show(m));
    }

    static void opKeySet() {
        try {
            if (keySets.isEmpty() || rng.chance(20)) {
                Out.op("ConcurrentHashMap.newKeySet()");
                Set<Object> s = ConcurrentHashMap.newKeySet();
                for (int i = rng.nextInt(8); i > 0; i--) {
                    Object k = key();
                    if (k != null) {
                        s.add(k);
                    }
                }
                keep(keySets, s);
                Out.val("made", show(s));
                return;
            }
            Set<Object> s = pick(keySets);
            Object k = key();
            int w = rng.nextInt(8);
            switch (w) {
                case 0: Out.op("ks.add(" + k + ")"); Out.val(s.add(k)); break;
                case 1: Out.op("ks.remove(" + k + ")"); Out.val(s.remove(k)); break;
                case 2: Out.op("ks.contains(" + k + ")"); Out.val(s.contains(k)); break;
                case 3: Out.op("ks.size/isEmpty"); Out.val(s.size() + " " + s.isEmpty()); break;
                case 4: Out.op("ks.addAll"); Out.val(s.addAll(Arrays.asList("p", "q", "a"))); break;
                case 5: Out.op("ks.equals/hashCode"); Out.val(s.equals(new java.util.HashSet<>(s)) + " " + s.hashCode()); break;
                case 6: Out.op("ks.toArray"); Out.val(Arrays.toString(s.toArray())); break;
                default: Out.op("ks.clear"); s.clear(); break;
            }
            Out.state(show(s));
        } catch (Throwable t) {
            Out.ex(t);
        }
    }

    // ---- CopyOnWriteArraySet ----------------------------------------------

    static void opCow() {
        try {
            if (cows.isEmpty() || rng.chance(10)) {
                CopyOnWriteArraySet<Object> s;
                if (rng.chance(50)) {
                    Out.op("new CopyOnWriteArraySet()");
                    s = new CopyOnWriteArraySet<>();
                    for (int i = rng.nextInt(6); i > 0; i--) {
                        s.add(key());
                    }
                } else {
                    List<Object> src = new ArrayList<>();
                    for (int i = rng.nextInt(8); i > 0; i--) {
                        src.add(key());
                    }
                    Out.op("new CopyOnWriteArraySet(" + src + ")");
                    s = new CopyOnWriteArraySet<>(src);
                }
                keep(cows, s);
                Out.val("made", show(s));
                return;
            }
            CopyOnWriteArraySet<Object> s = pick(cows);
            Object k = key();
            int w = rng.nextInt(14);
            switch (w) {
                case 0:
                case 1: Out.op("cow.add(" + k + ")"); Out.val(s.add(k)); break;
                case 2: Out.op("cow.remove(" + k + ")"); Out.val(s.remove(k)); break;
                case 3: Out.op("cow.contains(" + k + ")"); Out.val(s.contains(k)); break;
                case 4: Out.op("cow.size/isEmpty"); Out.val(s.size() + " " + s.isEmpty()); break;
                case 5: Out.op("cow.addAll"); Out.val(s.addAll(Arrays.asList(k, "p", null))); break;
                case 6: Out.op("cow.removeAll"); Out.val(s.removeAll(Arrays.asList(k, "a"))); break;
                case 7: Out.op("cow.retainAll"); Out.val(s.retainAll(new ArrayList<>(Arrays.asList(KEYS)))); break;
                case 8: {
                    String p = String.valueOf(k);
                    Out.op("cow.removeIf " + p);
                    Out.val(s.removeIf(x -> String.valueOf(x).startsWith(p)));
                    break;
                }
                case 9: Out.op("cow.equals/hashCode"); Out.val(s.equals(new java.util.HashSet<>(s)) + " " + s.hashCode() + " " + s.containsAll(Arrays.asList("a"))); break;
                case 10: Out.op("cow.iterator()"); cowIt = s.iterator(); break;
                case 11: {
                    if (cowIt == null) {
                        Out.op("skip");
                        break;
                    }
                    Out.op("cowIt next/remove");
                    if (cowIt.hasNext()) {
                        Out.val(cowIt.next());
                    }
                    try {
                        cowIt.remove();
                    } catch (Throwable t) {
                        Out.ex(t);
                    }
                    break;
                }
                case 12: Out.op("cow.toArray"); Out.val(Arrays.toString(s.toArray())); break;
                default: {
                    StringBuilder b = new StringBuilder();
                    Out.op("cow.forEach");
                    s.forEach(x -> b.append(x).append(' '));
                    Out.val(b.toString());
                    break;
                }
            }
            Out.state(show(s));
        } catch (Throwable t) {
            Out.ex(t);
        }
    }

    // ---- LinkedBlockingQueue ----------------------------------------------

    static void opQueue() {
        try {
            if (queues.isEmpty() || rng.chance(10)) {
                LinkedBlockingQueue<Object> q;
                int w = rng.nextInt(3);
                if (w == 0) {
                    Out.op("new LinkedBlockingQueue()");
                    q = new LinkedBlockingQueue<>();
                } else if (w == 1) {
                    int cap = rng.between(-1, 6);
                    Out.op("new LinkedBlockingQueue(" + cap + ")");
                    q = new LinkedBlockingQueue<>(cap);
                } else {
                    List<Object> src = new ArrayList<>();
                    for (int i = rng.nextInt(6); i > 0; i--) {
                        src.add(key());
                    }
                    Out.op("new LinkedBlockingQueue(" + src + ")");
                    q = new LinkedBlockingQueue<>(src);
                }
                keep(queues, q);
                Out.val("made", show(q));
                return;
            }
            LinkedBlockingQueue<Object> q = pick(queues);
            BlockingQueue<Object> bq = q;
            Object k = key();
            int w = rng.nextInt(16);
            switch (w) {
                case 0: Out.op("q.offer(" + k + ")"); Out.val(q.offer(k)); break;
                case 1: Out.op("q.add(" + k + ")"); Out.val(q.add(k)); break;
                case 2: Out.op("q.poll()"); Out.val(q.poll()); break;
                case 3: Out.op("q.peek()"); Out.val(q.peek()); break;
                case 4: Out.op("q.element()"); Out.val(q.element()); break;
                case 5: Out.op("q.remove()"); Out.val(q.remove()); break;
                case 6: Out.op("q.remove(" + k + ")"); Out.val(q.remove(k)); break;
                case 7: Out.op("q.remainingCapacity()"); Out.val(bq.remainingCapacity()); break;
                case 8: {
                    if (bq.remainingCapacity() > 0 || k == null) {
                        Out.op("q.put(" + k + ")");
                        bq.put(k);
                    } else {
                        Out.op("q full: offer with timeout 0");
                        Out.val(bq.offer(k, 0, TimeUnit.MILLISECONDS));
                    }
                    break;
                }
                case 9: {
                    if (!q.isEmpty()) {
                        Out.op("q.take()");
                        Out.val(bq.take());
                    } else {
                        Out.op("q empty: poll with timeout 0");
                        Out.val(bq.poll(0, TimeUnit.MILLISECONDS));
                    }
                    break;
                }
                case 10: Out.op("q.offer(" + k + ", 0 ms)"); Out.val(bq.offer(k, 0, TimeUnit.MILLISECONDS)); break;
                case 11: {
                    List<Object> to = new ArrayList<>();
                    Out.op("q.drainTo(list)");
                    Out.val(bq.drainTo(to) + " " + to);
                    break;
                }
                case 12: Out.op("q.size/isEmpty/contains"); Out.val(q.size() + " " + q.isEmpty() + " " + q.contains(k)); break;
                case 13: {
                    StringBuilder b = new StringBuilder();
                    Out.op("q.iterator to the end");
                    for (Iterator<Object> it = q.iterator(); it.hasNext(); ) {
                        b.append(it.next()).append(' ');
                    }
                    Out.val(b.toString());
                    break;
                }
                case 14: Out.op("q.toArray"); Out.val(Arrays.toString(q.toArray())); break;
                default: Out.op("q.clear"); q.clear(); break;
            }
            Out.state(show(q));
        } catch (Throwable t) {
            Out.ex(t);
        }
    }

    // ---- collisions: tree bins, transfer order, iteration across changes ------

    static final int[] HASHES = {0, 1, 5, 0x45, 0x85, 0x105, 0x1000, 0x1001, 0x10001, 0x20000, 0x30001, 0x40000};

    /**
     * A comparable key that collides: its hash code is one of twelve,
     * chosen by id, so that equal keys hash alike and a hundred keys fill
     * a few bins deep enough to become trees.
     */
    static final class Hk implements Comparable<Hk> {
        final int id;

        Hk(int id) {
            this.id = id;
        }

        @Override
        public int hashCode() {
            return HASHES[id % HASHES.length];
        }

        @Override
        public boolean equals(Object o) {
            return o instanceof Hk k && k.id == id;
        }

        @Override
        public int compareTo(Hk o) {
            return Integer.compare(id, o.id);
        }

        @Override
        public String toString() {
            return "H" + id;
        }
    }

    /**
     * Keys that are not Comparable, of two classes. Only one key of each
     * class has any hash code, so two of them never tie on class and hash
     * code (a tie falls to the identity hash code, which differs per run).
     */
    static final class Za {
        final int h;

        Za(int h) {
            this.h = h;
        }

        @Override
        public int hashCode() {
            return h;
        }

        @Override
        public boolean equals(Object o) {
            return o instanceof Za z && z.h == h;
        }

        @Override
        public String toString() {
            return "A" + h;
        }
    }

    static final class Zb {
        final int h;

        Zb(int h) {
            this.h = h;
        }

        @Override
        public int hashCode() {
            return h;
        }

        @Override
        public boolean equals(Object o) {
            return o instanceof Zb z && z.h == h;
        }

        @Override
        public String toString() {
            return "B" + h;
        }
    }

    /** A key that is never null: a ConcurrentHashMap has none. */
    static Object hkey(Rng r) {
        int k = r.nextInt(100);
        if (k < 66) {
            return new Hk(r.nextInt(150));
        }
        if (k < 74) {
            int h = HASHES[r.nextInt(HASHES.length)];
            return r.chance(50) ? new Za(h) : new Zb(h);
        }
        if (k < 84) {
            return Integer.valueOf(HASHES[r.nextInt(HASHES.length)] + (r.chance(30) ? 64 : 0));
        }
        return r.chance(50) ? KEYS[r.nextInt(KEYS.length)] : "k" + r.nextInt(40);
    }

    static Object hval(Rng r) {
        return r.chance(85) ? Integer.valueOf(r.nextInt(10)) : "v" + r.nextInt(4);
    }

    /** A key of group g: they all hash alike. */
    static Hk group(Rng r, int g) {
        return new Hk(g + HASHES.length * r.nextInt(13));
    }

    static void collisionMap(Rng r, int round) {
        int cap = new int[] {1, 2, 4, 16, 64, 128, 512}[r.nextInt(7)];
        ConcurrentHashMap<Object, Object> m;
        String name;
        switch (r.nextInt(4)) {
            case 0:
                m = new ConcurrentHashMap<>();
                name = "chm";
                break;
            case 1:
                m = new ConcurrentHashMap<>(cap);
                name = "chm(" + cap + ")";
                break;
            case 2:
                m = new ConcurrentHashMap<>(cap, 0.5f);
                name = "chm(" + cap + ",0.5)";
                break;
            default:
                m = new ConcurrentHashMap<>(cap, 1.5f);
                name = "chm(" + cap + ",1.5)";
                break;
        }
        name = name + "#" + round;
        Out.op("new " + name);
        for (int step = 0; step < 90; step++) {
            int c = r.nextInt(100);
            try {
                if (c < 22) {
                    Object k = hkey(r);
                    Object v = hval(r);
                    Out.op(name + " put " + k + " " + v);
                    Out.val(m.put(k, v));
                } else if (c < 40) {
                    int g = r.nextInt(HASHES.length);
                    int n = r.between(3, 30);
                    Out.op(name + " put " + n + " keys of group " + g);
                    int added = 0;
                    for (int i = 0; i < n; i++) {
                        if (m.put(group(r, g), Integer.valueOf(i)) == null) {
                            added++;
                        }
                    }
                    Out.val(added);
                } else if (c < 49) {
                    Object k = hkey(r);
                    Out.op(name + " remove " + k);
                    Out.val(m.remove(k));
                } else if (c < 55) {
                    int g = r.nextInt(HASHES.length);
                    int n = r.between(1, 20);
                    Out.op(name + " remove " + n + " keys of group " + g);
                    int gone = 0;
                    for (int i = 0; i < n; i++) {
                        if (m.remove(group(r, g)) != null) {
                            gone++;
                        }
                    }
                    Out.val(gone);
                } else if (c < 61) {
                    int every = r.between(1, 5);
                    Out.op(name + " iterate removing every " + every);
                    StringBuilder b = new StringBuilder();
                    int i = 0;
                    for (Iterator<Map.Entry<Object, Object>> it = m.entrySet().iterator(); it.hasNext(); ) {
                        Map.Entry<Object, Object> e = it.next();
                        b.append(e.getKey()).append(' ');
                        if (i++ % every == 0) {
                            it.remove();
                        }
                    }
                    Out.val(b.toString());
                    StringBuilder after = new StringBuilder();
                    for (Object k : m.keySet()) {
                        after.append(k).append(' ');
                    }
                    Out.val("after", after.toString());
                } else if (c < 68) {
                    // The iterator is weakly consistent: it goes on across the
                    // doublings that putting and removing bring about.
                    int every = r.between(1, 6);
                    int kind = r.nextInt(3);
                    Out.op(name + " iterate " + kind + " changing every " + every);
                    Iterator<?> it = kind == 0 ? m.keySet().iterator() : kind == 1 ? m.values().iterator() : m.entrySet().iterator();
                    StringBuilder b = new StringBuilder();
                    int i = 0;
                    while (it.hasNext() && i < 600) {
                        b.append(it.next()).append(' ');
                        if (++i % every == 0) {
                            if (r.chance(33)) {
                                m.remove(hkey(r));
                            } else {
                                m.put(hkey(r), "n");
                            }
                        }
                    }
                    Out.val(b.toString());
                } else if (c < 72) {
                    Object k = r.chance(60) ? group(r, r.nextInt(HASHES.length)) : hkey(r);
                    Object res = r.chance(25) ? null : hval(r);
                    Out.op(name + " computeIfAbsent " + k + " -> " + res);
                    Out.val(m.computeIfAbsent(k, x -> res));
                } else if (c < 77) {
                    Object k = r.chance(60) ? group(r, r.nextInt(HASHES.length)) : hkey(r);
                    Object res = r.chance(25) ? null : hval(r);
                    Out.op(name + " compute " + k + " -> " + res);
                    Out.val(m.compute(k, (x, old) -> res));
                } else if (c < 82) {
                    Object k = r.chance(60) ? group(r, r.nextInt(HASHES.length)) : hkey(r);
                    Out.op(name + " merge " + k);
                    Out.val(m.merge(k, Integer.valueOf(1), (a, b) -> a instanceof Integer i && i > 3 ? null : "m"));
                } else if (c < 85) {
                    Object k = r.chance(60) ? group(r, r.nextInt(HASHES.length)) : hkey(r);
                    Object res = r.chance(25) ? null : hval(r);
                    Out.op(name + " computeIfPresent " + k + " -> " + res);
                    Out.val(m.computeIfPresent(k, (x, old) -> res));
                } else if (c < 90) {
                    Map<Object, Object> src = r.chance(50) ? new LinkedHashMap<>() : new HashMap<>();
                    int n = r.chance(25) ? r.between(0, 2) : r.between(0, 40);
                    int g = r.nextInt(HASHES.length);
                    for (int i = 0; i < n; i++) {
                        src.put(r.chance(70) ? group(r, g) : hkey(r), Integer.valueOf(i));
                    }
                    Out.op(name + " putAll " + src.size() + " entries");
                    m.putAll(src);
                } else if (c < 92) {
                    Out.op(name + " copy");
                    m = new ConcurrentHashMap<>(m);
                    name = name + "'";
                } else if (c < 94) {
                    int which = r.nextInt(3);
                    Out.op(name + " removeIf " + which);
                    if (which == 0) {
                        Out.val(m.keySet().removeIf(k -> k.hashCode() % 3 == 0));
                    } else if (which == 1) {
                        Out.val(m.values().removeIf(v -> v.equals(3)));
                    } else {
                        Out.val(m.entrySet().removeIf(e -> e.getKey() instanceof Hk h && h.id % 3 == 0));
                    }
                } else if (c < 96) {
                    Out.op(name + " replaceAll and forEach");
                    m.replaceAll((k, v) -> v);
                    StringBuilder b = new StringBuilder();
                    m.forEach((k, v) -> b.append(k).append(v).append(' '));
                    Out.val(b.toString());
                } else if (c < 97) {
                    Out.op(name + " clear");
                    m.clear();
                } else if (c < 99) {
                    // A tree bin an iterator thins to one node keeps its tree
                    // shape through a doubling (the iterator's removal does not
                    // turn a thin tree back into a chain).
                    int g = r.nextInt(HASHES.length);
                    Out.op(name + " isolate group " + g + " then grow");
                    for (int i = 0; i < 12; i++) {
                        m.put(new Hk(g + HASHES.length * i), Integer.valueOf(i));
                    }
                    boolean kept = false;
                    for (Iterator<Object> it = m.keySet().iterator(); it.hasNext(); ) {
                        if (it.next() instanceof Hk h && h.id % HASHES.length == g) {
                            if (kept) {
                                it.remove();
                            } else {
                                kept = true;
                            }
                        }
                    }
                    for (int i = 0; i < 70; i++) {
                        m.put(Integer.valueOf(8 + i), Integer.valueOf(i));
                    }
                    int[] later = {22, 20, 23, 21};
                    for (int i = 0; i < 4; i++) {
                        m.put(new Hk(g + HASHES.length * later[i]), Integer.valueOf(-i));
                    }
                } else {
                    Object k = hkey(r);
                    Out.op(name + " get " + k);
                    Out.val(m.get(k));
                }
            } catch (Throwable t) {
                Out.ex(t);
            }
            Out.state(name + " " + show(m) + " " + m.mappingCount());
        }
    }

    /**
     * ConcurrentHashMap under colliding keys: more keys in one bin than
     * a table of that size can hold become a tree or double the table;
     * a doubling splits a bin, reversing the part of its chain before the
     * last run that goes one way; copies and putAll presize. The state
     * after every operation is the iteration order, which is the order
     * of the table's bins.
     */
    static void collisions(long seed) {
        Rng r = new Rng(seed * 31 + 17);
        for (int cap = 0; cap < 4; cap++) {
            // A table of two or four: what putAll makes room for is measured
            // against the table that is there.
            ConcurrentHashMap<Object, Object> m = new ConcurrentHashMap<>(cap);
            Out.op("new ConcurrentHashMap(" + cap + "), put one, putAll one, putAll two");
            m.put(Integer.valueOf(2), Integer.valueOf(1));
            Map<Object, Object> one = new HashMap<>();
            one.put(Integer.valueOf(1), Integer.valueOf(2));
            m.putAll(one);
            Out.state(show(m));
            one.put(Integer.valueOf(3), Integer.valueOf(3));
            m.putAll(one);
            Out.state(show(m));
        }
        for (int round = 0; round < 8; round++) {
            collisionMap(r, round);
        }
    }


    // ---- recursion: a function that updates the map it was called from ------

    static final StringBuilder trail = new StringBuilder();
    static boolean threw;

    static Object rkey(Rng r, boolean trees) {
        if (trees && r.chance(70)) {
            return new Hk(r.nextInt(2) + 12 * r.nextInt(8));
        }
        return Integer.valueOf(r.nextInt(48));
    }

    /**
     * An update of m by a function that m is running, or a read. Every
     * choice is drawn before the call, so an exception does not change
     * what is drawn after it.
     */
    static Object nested(ConcurrentHashMap<Object, Object> m, Rng r, int depth, boolean trees) {
        Object k = rkey(r, trees);
        int c = r.nextInt(14);
        int many = 1 + r.nextInt(30);
        boolean catches = r.chance(25);
        trail.append(c).append(':').append(k).append(' ');
        try {
            switch (c) {
                case 0:
                    return m.put(k, 7);
                case 1:
                    return m.putIfAbsent(k, 8);
                case 2:
                    return m.remove(k);
                case 3:
                    return m.computeIfAbsent(k, kk -> depth > 0 ? nested(m, r, depth - 1, trees) : Integer.valueOf(9));
                case 4:
                    return m.compute(k, (kk, v) -> depth > 0 ? nested(m, r, depth - 1, trees) : Integer.valueOf(10));
                case 5:
                    return m.merge(k, 11, (a, b) -> depth > 0 ? nested(m, r, depth - 1, trees) : Integer.valueOf(12));
                case 6:
                    return m.computeIfPresent(k, (kk, v) -> Integer.valueOf(13));
                case 7:
                    return m.replace(k, 14);
                case 8:
                    return m.get(k);
                case 9:
                    return m.size();
                case 10:
                    m.clear();
                    return "clear";
                case 11:
                    return m.keySet().remove(k);
                case 12:
                    for (int i = 0; i < many; i++) {
                        m.put(Integer.valueOf(100 + i * 7), i);
                    }
                    return "many";
                default:
                    return m.containsKey(k);
            }
        } catch (IllegalStateException e) {
            threw = true;
            if (catches) {
                return "caught " + e.getMessage();
            }
            throw e;
        }
    }

    static void recursion(long seed) {
        for (int round = 0; round < 40; round++) {
            Rng r = new Rng(seed * 53 + round);
            boolean trees = r.chance(25);
            ConcurrentHashMap<Object, Object> m = r.chance(70) ? new ConcurrentHashMap<>() : new ConcurrentHashMap<>(new int[] {1, 4, 16, 64}[r.nextInt(4)]);
            int fill = new int[] {0, 1, 2, 3, 6, 10, 12, 20, 40}[r.nextInt(9)];
            if (trees) {
                for (int i = 0; i < 10; i++) {
                    m.put(new Hk(i % 2 + 12 * i), i);
                }
            }
            for (int i = 0; i < fill; i++) {
                m.put(rkey(r, false), i);
            }
            Object k = rkey(r, trees);
            int c = r.nextInt(4);
            int depth = r.nextInt(2);
            trail.setLength(0);
            threw = false;
            Out.op("recursion " + round + ": " + new String[] {"computeIfAbsent", "compute", "computeIfPresent", "merge"}[c] + " " + k + " over " + show(m));
            try {
                Object res;
                switch (c) {
                    case 0:
                        res = m.computeIfAbsent(k, kk -> nested(m, r, depth, trees));
                        break;
                    case 1:
                        res = m.compute(k, (kk, v) -> nested(m, r, depth, trees));
                        break;
                    case 2:
                        res = m.computeIfPresent(k, (kk, v) -> nested(m, r, depth, trees));
                        break;
                    default:
                        res = m.merge(k, 5, (a, b) -> nested(m, r, depth, trees));
                        break;
                }
                Out.val(res);
            } catch (Throwable t) {
                threw = true;
                Out.ex(t);
            }
            Out.line("nested " + trail);
            if (threw) {
                // The JVM's doubling that throws on a reserved bin has moved the
                // bins above it and gone no further, so the table's order is not
                // one the doubling would give: say what is in it, not in what order.
                ArrayList<String> all = new ArrayList<>();
                for (Map.Entry<Object, Object> e : m.entrySet()) {
                    all.add(e.getKey() + "=" + e.getValue());
                }
                Collections.sort(all);
                Out.state(all + " size=" + m.size());
            } else {
                Out.state(show(m) + " size=" + m.size());
            }
        }
    }

    public static void main(String[] args) throws Exception {
        long seed = Long.parseLong(args[0]);
        int ops = Integer.parseInt(args[1]);
        rng = new Rng(seed);
        maps.add(new ConcurrentHashMap<>());
        for (int n = 0; n < ops; n++) {
            int k = rng.nextInt(100);
            if (k < 8) {
                opNewMap();
            } else if (k < 55) {
                opMap();
            } else if (k < 65) {
                opKeySet();
            } else if (k < 82) {
                opCow();
            } else {
                opQueue();
            }
        }
        collisions(seed);
        recursion(seed);
        Out.flush();
    }
}
