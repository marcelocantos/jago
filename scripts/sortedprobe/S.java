import java.io.*;
import java.nio.file.*;
import java.util.*;

/**
 * JVM probe for java.util sorting (🎯T36, the TimSort rewrite): sorts
 * objects with a comparator (or their own compareTo) that logs every call,
 * and prints how many calls were made, a hash of the calls in order, and a
 * hash of the order the elements ended in.
 *
 * Probe lines (space separated integers after the letter):
 *   s V...        Arrays.sort(P[], cmp)          cmp orders by value
 *                 (N for a value is a null element; with the natural kinds
 *                 it shows the receiver expression the JVM names)
 *   n V...        Arrays.sort(Object[])          P.compareTo orders by value
 *   x SEED N      Arrays.sort(P[], cmp)          cmp is an inconsistent function of the ids
 *   y SEED K V... Arrays.sort(P[], cmp) cmp is by value but one call in K is turned round
 *   e K V...      Arrays.sort(P[], cmp) where the K-th call of cmp throws; prints the array left behind
 *   r LO HI V...  Arrays.sort(P[], LO, HI, cmp)
 *   l V...        ArrayList.sort(cmp)
 *   t V...        Collections.sort(list)         natural, through List.sort(null)
 * With -v N the calls of probe number N (from 1) are printed in full.
 */
public class S {
    static final class P implements Comparable<P> {
        final int id, v;
        P(int id, int v) { this.id = id; this.v = v; }
        public int compareTo(P o) { return log(this, o, Integer.compare(v, o.v)); }
        public String toString() { return id + ":" + v; }
    }

    static int calls, hash;
    static StringBuilder verbose;

    static int log(P a, P b, int r) {
        calls++;
        hash = hash * 1000003 ^ (a.id * 4099 + b.id);
        if (verbose != null) verbose.append(a.id).append(' ').append(b.id).append(" -> ").append(r).append('\n');
        return r;
    }

    static int mixRaw(int id1, int id2, int seed) {
        int h = (id1 * 0x9E3779B1) ^ (id2 * 0x85EBCA6B) ^ (seed * 0xC2B2AE35);
        h ^= h >>> 15; h *= 0x2C1B3C6D; h ^= h >>> 12;
        return h >>> 8;
    }

    static int mix(int id1, int id2, int seed) {
        return (mixRaw(id1, id2, seed) % 5) - 2;
    }

    static P[] make(String[] t, int from) {
        P[] a = new P[t.length - from];
        for (int i = 0; i < a.length; i++) a[i] = t[from + i].equals("N") ? null : new P(i, Integer.parseInt(t[from + i]));
        return a;
    }

    static String orderHash(Object[] a) {
        int h = 17;
        for (Object o : a) h = h * 31 + (o == null ? -1 : ((P) o).id);
        return Integer.toHexString(h);
    }

    static String run(String line) {
        calls = 0; hash = 0;
        String[] t = line.trim().split("\\s+");
        Comparator<P> byValue = (a, b) -> log(a, b, Integer.compare(a.v, b.v));
        Object[] a = null;
        try {
            switch (t[0]) {
                case "s": { P[] p = make(t, 1); a = p; Arrays.sort(p, byValue); break; }
                case "n": { P[] p = make(t, 1); a = p; Arrays.sort((Object[]) p); break; }
                case "x": {
                    int seed = Integer.parseInt(t[1]), n = Integer.parseInt(t[2]);
                    P[] p = new P[n];
                    for (int i = 0; i < n; i++) p[i] = new P(i, 0);
                    a = p;
                    Arrays.sort(p, (x, y) -> log(x, y, mix(x.id, y.id, seed)));
                    break;
                }
                case "y": {
                    // consistent by value, except that one call in K is turned round
                    int seed = Integer.parseInt(t[1]), k = Integer.parseInt(t[2]);
                    P[] p = make(t, 3); a = p;
                    Arrays.sort(p, (x, y) -> {
                        int r = Integer.compare(x.v, y.v);
                        if (mixRaw(x.id, y.id, seed) % k == 0) r = r == 0 ? 1 : -r;
                        return log(x, y, r);
                    });
                    break;
                }
                case "e": {
                    // consistent by value, but the K-th call throws: the array is left as the sort left it
                    int k = Integer.parseInt(t[1]);
                    P[] p = make(t, 2); a = p;
                    try {
                        Arrays.sort(p, (x, y) -> {
                            if (calls + 1 == k) throw new IllegalStateException("call " + k);
                            return log(x, y, Integer.compare(x.v, y.v));
                        });
                    } catch (IllegalStateException e) {
                        return "thrown calls=" + calls + " h=" + Integer.toHexString(hash) + " order=" + orderHash(a);
                    }
                    break;
                }
                case "r": {
                    int lo = Integer.parseInt(t[1]), hi = Integer.parseInt(t[2]);
                    P[] p = make(t, 3); a = p;
                    Arrays.sort(p, lo, hi, byValue);
                    break;
                }
                case "l": { P[] p = make(t, 1); List<P> l = new ArrayList<>(Arrays.asList(p)); l.sort(byValue); a = l.toArray(); break; }
                case "t": { P[] p = make(t, 1); List<P> l = new ArrayList<>(Arrays.asList(p)); Collections.sort(l); a = l.toArray(); break; }
                default: return "?? " + line;
            }
        } catch (Throwable e) {
            return "ex " + e.getClass().getName() + ": " + e.getMessage() + " calls=" + calls + " h=" + Integer.toHexString(hash);
        }
        return "ok calls=" + calls + " h=" + Integer.toHexString(hash) + " order=" + orderHash(a);
    }

    public static void main(String[] args) throws Exception {
        int vn = -1;
        String file = null;
        for (int i = 0; i < args.length; i++) {
            if (args[i].equals("-v")) vn = Integer.parseInt(args[++i]); else file = args[i];
        }
        PrintStream out = new PrintStream(new BufferedOutputStream(System.out), false);
        int n = 0;
        for (String line : Files.readAllLines(Path.of(file))) {
            if (line.isBlank()) continue;
            n++;
            verbose = n == vn ? new StringBuilder() : null;
            String r = run(line);
            if (n == vn) { out.print(verbose); }
            out.println(r);
        }
        out.flush();
    }
}
