// The JVM side of the hashed-map probe (🎯T36): runs a script of map
// operations on JDK 21 and prints, after every "dump" line, the shape of
// the map's table: its length, the threshold the map grows at, and each
// non-empty bin as a list ("L") or a tree ("T") of its keys in chain order.
// Reading the table takes reflection on the running JVM (run with
// --add-opens java.base/java.util=ALL-UNNAMED
// --add-opens java.base/java.util.concurrent=ALL-UNNAMED); it measures what
// the JVM does and reads no source of it.
//
// Script lines (blank and # lines are skipped):
//   new hm|lhm|chm [CAP [LF]]   a fresh subject (CAP -1: the default constructor)
//   newof hm|lhm|chm N SEED     a copy of a map built from N random put operations
//   put KEY [VAL]    remove: rm KEY    get KEY    putall N SEED
//   putallc N H      putAll of a linked map of N comparable keys over four hashes from H
//   iter-rm EVERY    remove every EVERY-th entry through the key iterator
//   iter-grow KIND EVERY SEED   walk an iterator and put or remove a random key at every EVERY-th element
//   dump             print the shape
// A KEY is S:text, I:number, C:id (the maps generator's Ck), X:id:hash (comparable, own hash), Y:id:hash and
// W:id:hash (two different classes that are not Comparable), or null.
import java.lang.reflect.Field;
import java.util.*;
import java.util.concurrent.ConcurrentHashMap;

public class P {
    static class X implements Comparable<X> {
        final int id, h;
        X(int id, int h) { this.id = id; this.h = h; }
        public int hashCode() { return h; }
        public boolean equals(Object o) { return o instanceof X x && x.id == id; }
        public int compareTo(X o) { return Integer.compare(id, o.id); }
        public String toString() { return "X" + id + "h" + h; }
    }
    static class Y {
        final int id, h;
        Y(int id, int h) { this.id = id; this.h = h; }
        public int hashCode() { return h; }
        public boolean equals(Object o) { return o instanceof Y x && x.id == id; }
        public String toString() { return "Y" + id + "h" + h; }
    }
    static class W {
        final int id, h;
        W(int id, int h) { this.id = id; this.h = h; }
        public int hashCode() { return h; }
        public boolean equals(Object o) { return o instanceof W x && x.id == id; }
        public String toString() { return "W" + id + "h" + h; }
    }

    // Ck: the maps generator's colliding key.
    static class C implements Comparable<C> {
        final int id;
        C(int id) { this.id = id; }
        public int hashCode() { return id % (1 + id % 3); }
        public boolean equals(Object o) { return o instanceof C c && c.id == id; }
        public int compareTo(C o) { return Integer.compare(id, o.id); }
        public String toString() { return "C" + id; }
    }

    static Map<Object, Object> src = new LinkedHashMap<>();

    static Object key(String s) {
        if (s.equals("null")) return null;
        String[] p = s.split(":");
        switch (p[0]) {
            case "S": return s.substring(2);
            case "I": return Integer.valueOf(p[1]);
            case "C": return new C(Integer.parseInt(p[1]));
            case "X": return new X(Integer.parseInt(p[1]), Integer.parseInt(p[2]));
            case "Y": return new Y(Integer.parseInt(p[1]), Integer.parseInt(p[2]));
            case "W": return new W(Integer.parseInt(p[1]), Integer.parseInt(p[2]));
        }
        throw new IllegalArgumentException(s);
    }

    static Map<Object, Object> m;
    static String kind;

    static Field field(Class<?> c, String name) throws Exception {
        for (Class<?> k = c; k != null; k = k.getSuperclass()) {
            try {
                Field f = k.getDeclaredField(name);
                f.setAccessible(true);
                return f;
            } catch (NoSuchFieldException e) {
            }
        }
        throw new NoSuchFieldException(name);
    }

    static void dump() throws Exception {
        Object[] tab = (Object[]) field(m.getClass(), "table").get(m);
        StringBuilder sb = new StringBuilder();
        if (kind.equals("chm")) {
            sb.append("size=").append(m.size()).append(" table=").append(tab == null ? 0 : tab.length)
              .append(" ctl=").append(field(m.getClass(), "sizeCtl").get(m));
        } else {
            sb.append("size=").append(m.size()).append(" table=").append(tab == null ? 0 : tab.length)
              .append(" thr=").append(field(m.getClass(), "threshold").get(m));
        }
        System.out.println(sb);
        if (tab == null) return;
        for (int i = 0; i < tab.length; i++) {
            Object n = tab[i];
            if (n == null) continue;
            String cn = n.getClass().getSimpleName();
            boolean tree = cn.equals("TreeNode") || cn.equals("TreeBin");
            if (cn.equals("TreeBin")) n = field(n.getClass(), "first").get(n);
            StringBuilder b = new StringBuilder("[" + i + "] " + (tree ? "T" : "L"));
            if (cn.equals("ForwardingNode")) { System.out.println(b + " forwarded"); continue; }
            int guard = 0;
            for (Object e = n; e != null && guard++ < 100000; e = field(e.getClass(), "next").get(e)) {
                b.append(' ').append(field(e.getClass(), "key").get(e));
            }
            System.out.println(b);
        }
    }

    static long seed;
    static int rnd(int bound) {
        seed += 0x9E3779B97F4A7C15L;
        long z = seed;
        z = (z ^ (z >>> 30)) * 0xBF58476D1CE4E5B9L;
        z = (z ^ (z >>> 27)) * 0x94D049BB133111EBL;
        z ^= z >>> 31;
        return (int) ((z >>> 1) % bound);
    }

    static Map<Object, Object> make(String k, int cap, float lf) {
        kind = k;
        switch (k) {
            case "hm": return cap == -1 ? new HashMap<>() : lf < 0 ? new HashMap<>(cap) : new HashMap<>(cap, lf);
            case "lhm": return cap == -1 ? new LinkedHashMap<>() : lf < 0 ? new LinkedHashMap<>(cap) : new LinkedHashMap<>(cap, lf);
            default: return cap == -1 ? new ConcurrentHashMap<>() : lf < 0 ? new ConcurrentHashMap<>(cap) : new ConcurrentHashMap<>(cap, lf);
        }
    }

    public static void main(String[] a) throws Exception {
        Scanner in = new Scanner(System.in);
        while (in.hasNextLine()) {
            String line = in.nextLine().trim();
            if (line.isEmpty() || line.startsWith("#")) continue;
            String[] t = line.split("\\s+");
            System.out.println("> " + line);
            try {
                switch (t[0]) {
                    case "new":
                        m = make(t[1], t.length > 2 ? Integer.parseInt(t[2]) : -1, t.length > 3 ? Float.parseFloat(t[3]) : -1f);
                        break;
                    case "newof": {
                        seed = Long.parseLong(t[3]);
                        Map<Object, Object> src = new HashMap<>();
                        for (int i = 0, n = Integer.parseInt(t[2]); i < n; i++) src.put(Integer.valueOf(rnd(1000)), i);
                        kind = t[1];
                        m = kind.equals("hm") ? new HashMap<>(src) : kind.equals("lhm") ? new LinkedHashMap<>(src) : new ConcurrentHashMap<>(src);
                        break;
                    }
                    case "put": System.out.println("-> " + m.put(key(t[1]), t.length > 2 ? Integer.valueOf(t[2]) : "v")); break;
                    case "cia": System.out.println("-> " + m.computeIfAbsent(key(t[1]), x -> "c")); break;
                    case "cip": System.out.println("-> " + m.computeIfPresent(key(t[1]), (x, y) -> "p")); break;
                    case "cmp": System.out.println("-> " + m.compute(key(t[1]), (x, y) -> "q")); break;
                    case "cmpn": System.out.println("-> " + m.compute(key(t[1]), (x, y) -> null)); break;
                    case "mrg": System.out.println("-> " + m.merge(key(t[1]), "m", (x, y) -> "g")); break;
                    case "rm": System.out.println("-> " + m.remove(key(t[1]))); break;
                    case "get": System.out.println("-> " + m.get(key(t[1]))); break;
                    case "putall": {
                        seed = Long.parseLong(t[2]);
                        Map<Object, Object> src = new HashMap<>();
                        for (int i = 0, n = Integer.parseInt(t[1]); i < n; i++) src.put(Integer.valueOf(rnd(1000)), i);
                        m.putAll(src);
                        break;
                    }
                    case "srcnew": src = new LinkedHashMap<>(); break;
                    case "srcput": src.put(key(t[1]), t.length > 2 ? Integer.valueOf(t[2]) : "v"); break;
                    case "putsrc": m.putAll(src); break;
                    case "putallc": {
                        Map<Object, Object> src = new LinkedHashMap<>();
                        int h = Integer.parseInt(t[2]);
                        for (int i = 0, n = Integer.parseInt(t[1]); i < n; i++) src.put(new X(i, h + 0x45 * (i % 4)), i);
                        m.putAll(src);
                        break;
                    }
                    case "iter-rm": {
                        int every = Integer.parseInt(t[1]), i = 0;
                        for (Iterator<Object> it = m.keySet().iterator(); it.hasNext(); ) {
                            it.next();
                            if (i++ % every == 0) it.remove();
                        }
                        break;
                    }
                    case "iter-grow": {
                        // iter-grow KIND EVERY SEED: walk an iterator (KIND k, v or e) and, at every EVERY-th
                        // element, put or remove a random Integer key
                        seed = Long.parseLong(t[3]);
                        int every = Integer.parseInt(t[2]), i = 0;
                        Iterator<?> it = t[1].equals("k") ? m.keySet().iterator() : t[1].equals("v") ? m.values().iterator() : m.entrySet().iterator();
                        StringBuilder sb = new StringBuilder();
                        while (it.hasNext()) {
                            sb.append(it.next()).append(' ');
                            if (++i % every == 0) {
                                if (rnd(3) == 0) m.remove(Integer.valueOf(rnd(1000)));
                                else m.put(Integer.valueOf(rnd(1000)), "n");
                            }
                            if (i > 5000) break;
                        }
                        System.out.println("-> " + sb);
                        break;
                    }
                    case "order": System.out.println("-> " + m); break;
                    case "dump": dump(); break;
                    default: throw new IllegalArgumentException(line);
                }
            } catch (Throwable e) {
                System.out.println("!! " + e.getClass().getName() + ": " + e.getMessage());
            }
        }
    }
}
