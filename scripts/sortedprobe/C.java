import java.io.*;
import java.math.BigInteger;
import java.util.*;

/**
 * JVM side of the natural-order probe (🎯T36, D-sorted): what a comparison
 * reports when its elements are null, of mixed types, not Comparable,
 * Comparable of different kinds, or handed to a Comparator instead. One
 * probe per line: "SITE X Y" with SITE the place the comparison is made
 * and X, Y element tokens (see make). Prints one line per probe: "ret N"
 * for a comparison, "ok i j k" for a sort (where each slot's element came
 * from), "ok size" for a tree, or "ex CLASS: MESSAGE".
 *
 * Run with -XX:-OmitStackTraceInFastThrow, as diff scripts do, so that
 * helpful NullPointerException messages stay.
 */
public class C {
    static final class U implements Comparable<U> {
        final int v;
        U(int v) { this.v = v; }
        public int compareTo(U o) { return Integer.compare(v, o.v); }
    }

    static Object make(String t) {
        switch (t) {
            case "n": return null;
            case "s1": return "a";
            case "s2": return "b";
            case "i1": return Integer.valueOf(1);
            case "i2": return Integer.valueOf(2);
            case "l1": return Long.valueOf(1);
            case "l2": return Long.valueOf(2);
            case "d1": return Double.valueOf(1.5);
            case "d2": return Double.valueOf(2.5);
            case "dN": return Double.valueOf(Double.NaN);
            case "f1": return Float.valueOf(1.5f);
            case "f2": return Float.valueOf(2.5f);
            case "h1": return Short.valueOf((short) 1);
            case "h2": return Short.valueOf((short) 2);
            case "b1": return Byte.valueOf((byte) 1);
            case "b2": return Byte.valueOf((byte) 2);
            case "c1": return Character.valueOf('a');
            case "c2": return Character.valueOf('b');
            case "z1": return Boolean.FALSE;
            case "z2": return Boolean.TRUE;
            case "o": return new Object();
            case "L": return new ArrayList<Object>();
            case "e1": return new StringBuilder("a");
            case "e2": return new StringBuilder("b");
            case "g1": return new BigInteger("1");
            case "g2": return new BigInteger("2");
            case "m1": return new java.math.BigDecimal("1.5");
            case "m2": return new java.math.BigDecimal("2.5");
            case "u1": return new U(1);
            case "u2": return new U(2);
        }
        throw new IllegalArgumentException(t);
    }

    @SuppressWarnings({"unchecked", "rawtypes"})
    static String run(String[] t) {
        Object x = make(t[1]), y = make(t[2]);
        try {
            switch (t[0]) {
                case "sort2": case "sort3a": case "sort3b": case "sort3c": case "sort3d":
                case "csort": case "rsort": case "zsort": {
                    Object[] a;
                    switch (t[0]) {
                        case "sort2": a = new Object[] {x, y}; break;
                        case "sort3a": a = new Object[] {x, x, y}; break;
                        case "sort3b": a = new Object[] {x, y, x}; break;
                        case "sort3c": a = new Object[] {y, x, y}; break;
                        case "sort3d": a = new Object[] {x, y, y}; break;
                        default: a = new Object[] {x, y, x}; break;
                    }
                    Object[] orig = a.clone();
                    switch (t[0]) {
                        case "csort": Arrays.sort(a, (Comparator) Comparator.naturalOrder()); break;
                        case "rsort": Arrays.sort(a, (Comparator) Comparator.reverseOrder()); break;
                        case "zsort": Arrays.sort(a, (p, q) -> 0); break;
                        default: Arrays.sort(a); break;
                    }
                    StringBuilder sb = new StringBuilder("ok");
                    for (Object e : a) {
                        int k = 0;
                        while (orig[k] != e) k++;
                        sb.append(' ').append(k);
                    }
                    return sb.toString();
                }
                case "bsearch": {
                    List l = new ArrayList(); l.add(x);
                    return "ret " + Collections.binarySearch(l, y);
                }
                case "bsearchL": {
                    List l = new LinkedList(); l.add(x);
                    return "ret " + Collections.binarySearch(l, y);
                }
                case "max": {
                    List l = new ArrayList(); l.add(x); l.add(y);
                    Object r = Collections.max(l);
                    return "ok " + (r == x ? 0 : 1);
                }
                case "min": {
                    List l = new ArrayList(); l.add(x); l.add(y);
                    Object r = Collections.min(l);
                    return "ok " + (r == x ? 0 : 1);
                }
                case "tree": {
                    TreeMap m = new TreeMap();
                    m.put(x, 1);
                    m.put(y, 2);
                    return "ok " + m.size();
                }
                case "natord": return "ret " + ((Comparator) Comparator.naturalOrder()).compare(x, y);
                case "revord": return "ret " + ((Comparator) Comparator.reverseOrder()).compare(x, y);
                case "ckey": return "ret " + Map.Entry.comparingByKey().compare(new AbstractMap.SimpleEntry(x, 0), new AbstractMap.SimpleEntry(y, 0));
                case "cval": return "ret " + Map.Entry.comparingByValue().compare(new AbstractMap.SimpleEntry(0, x), new AbstractMap.SimpleEntry(0, y));
            }
            throw new IllegalArgumentException(t[0]);
        } catch (Throwable e) {
            return "ex " + e.getClass().getName() + ": " + e.getMessage();
        }
    }

    public static void main(String[] args) throws IOException {
        BufferedReader in = new BufferedReader(new FileReader(args[0]));
        PrintStream out = new PrintStream(new BufferedOutputStream(System.out));
        for (String line; (line = in.readLine()) != null; ) {
            line = line.trim();
            if (line.isEmpty()) continue;
            String r = run(line.split("\\s+"));
            out.println(r.replace('\n', ' '));
        }
        out.flush();
    }
}
