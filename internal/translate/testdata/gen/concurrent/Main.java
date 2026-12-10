package gen.concurrent;

import gen.common.Out;
import gen.common.Rng;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Collection;
import java.util.HashMap;
import java.util.Iterator;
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
 * consistent (a Known difference).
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
        Out.flush();
    }
}
