package gen.listsb;

import gen.common.Out;
import gen.common.Rng;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Collections;
import java.util.Comparator;
import java.util.List;

/**
 * Sorting below the surface (the clean-room TimSort of 🎯T36 was written
 * against this, the lists generator and probes of the JVM): a comparator
 * sees every comparison the sort makes, in order, so the sequence of calls
 * is the algorithm's observable behaviour. Every sort here runs on items
 * with a key and a position and logs its comparator calls: in full for
 * small inputs, as a count and a running hash for large ones.
 *
 * Inputs are shaped to reach each part of the merge: random, sorted,
 * reversed, many equal keys, runs of every length around the minimum run,
 * interleaved blocks that make the merge gallop, and almost-sorted data.
 * Comparators are consistent (by key, reversed, by key and then position)
 * or not: flipping one answer, answering at random, or throwing at the
 * K-th call; the array left behind by a sort that failed is printed.
 * Sorts go through Arrays.sort, List.sort (ArrayList, LinkedList and
 * Arrays.asList) and Collections.sort, in natural order and with
 * comparators.
 *
 * Arguments: seed, number of operations.
 */
public class Main {
    static final class Item implements Comparable<Item> {
        final int key;
        final int id;

        Item(int key, int id) {
            this.key = key;
            this.id = id;
        }

        public int compareTo(Item o) {
            log(this, o);
            return Integer.compare(key, o.key);
        }

        public String toString() {
            return key + "." + id;
        }
    }

    static Rng rng;
    static int calls;
    static long hash;
    static StringBuilder trace;
    static boolean full;
    static int mode;      // 0 by key, 1 reversed, 2 by key then id, 3 flip, 4 random, 5 throw at K
    static int flipAt;
    static int throwAt;
    static int[] script;

    static void log(Item a, Item b) {
        calls++;
        hash = hash * 31 + a.id * 1009 + b.id;
        if (full) {
            trace.append(a.id).append(':').append(b.id).append(' ');
        }
    }

    static int answer(Item a, Item b) {
        log(a, b);
        int r;
        switch (mode) {
            case 1: r = Integer.compare(b.key, a.key); break;
            case 2: r = a.key != b.key ? Integer.compare(a.key, b.key) : Integer.compare(a.id, b.id); break;
            case 3:
                r = Integer.compare(a.key, b.key);
                if (calls == flipAt) {
                    r = -r;
                }
                break;
            case 4: r = script[calls % script.length]; break;
            case 5:
                if (calls == throwAt) {
                    throw new IllegalStateException("call " + calls);
                }
                r = Integer.compare(a.key, b.key);
                break;
            default: r = Integer.compare(a.key, b.key); break;
        }
        return r;
    }

    static final Comparator<Item> CMP = new Comparator<Item>() {
        public int compare(Item a, Item b) {
            return answer(a, b);
        }
    };

    static int[] shape(int n) {
        int[] a = new int[n];
        int k = rng.nextInt(14);
        switch (k) {
            case 0: for (int i = 0; i < n; i++) a[i] = rng.nextInt(Math.max(1, n)); break;
            case 1: for (int i = 0; i < n; i++) a[i] = rng.nextInt(3); break;
            case 2: for (int i = 0; i < n; i++) a[i] = i; break;
            case 3: for (int i = 0; i < n; i++) a[i] = n - i; break;
            case 4: {
                int m = 2 + rng.nextInt(50);
                for (int i = 0; i < n; i++) a[i] = i % m;
                break;
            }
            case 5: for (int i = 0; i < n; i++) a[i] = Math.min(i, n - i); break;
            case 6: {
                for (int i = 0; i < n; i++) a[i] = i;
                for (int s = 0; s < Math.max(1, n / 20) && n > 0; s++) {
                    int i = rng.nextInt(n);
                    int j = rng.nextInt(n);
                    int t = a[i];
                    a[i] = a[j];
                    a[j] = t;
                }
                break;
            }
            case 7: {
                int i = 0;
                int[] lens = {1, 2, 3, 5, 8, 16, 31, 32, 33, 50, 100, 200};
                while (i < n) {
                    int len = lens[rng.nextInt(lens.length)];
                    int base = rng.nextInt(2 * n + 1);
                    int step = rng.chance(20) ? -1 : rng.chance(10) ? 0 : 1;
                    for (int j = 0; j < len && i < n; j++, i++) {
                        a[i] = base + j * step + rng.nextInt(3);
                    }
                }
                break;
            }
            case 8: {
                int blocks = 2 + rng.nextInt(7);
                int i = 0;
                for (int b = 0; b < blocks; b++) {
                    int len = n / blocks + (b < n % blocks ? 1 : 0);
                    int[] blk = new int[len];
                    int span = Math.max(1, n * (1 + rng.nextInt(3)));
                    for (int j = 0; j < len; j++) blk[j] = rng.nextInt(span);
                    Arrays.sort(blk);
                    for (int j = 0; j < len; j++) a[i++] = blk[j];
                }
                break;
            }
            case 9: for (int i = 0; i < n; i++) a[i] = rng.nextInt(1000000000); break;
            case 10: {
                for (int i = 0; i < n; i++) a[i] = i * 3 + rng.nextInt(3);
                int m = n / 2;
                int[] b = new int[n];
                for (int i = 0; i < n; i++) b[i] = a[(i + m) % Math.max(1, n)];
                a = b;
                break;
            }
            case 11: {
                int d = 1 + rng.nextInt(40);
                boolean rev = rng.chance(50);
                for (int i = 0; i < n; i++) a[i] = rev ? (n - i) / d : i / d;
                break;
            }
            case 12: {
                int len = 2 + rng.nextInt(40);
                int i = 0;
                while (i < n) {
                    int base = rng.nextInt(Math.max(1, n));
                    for (int j = 0; j < len && i < n; j++, i++) a[i] = base + len - j;
                }
                break;
            }
            default: for (int i = 0; i < n; i++) a[i] = (int) ((i * 7919L) % Math.max(1, n)); break;
        }
        return a;
    }

    static int size() {
        int t = rng.nextInt(100);
        if (t < 30) return rng.nextInt(70);
        if (t < 90) return rng.nextInt(400);
        if (t < 98) return 400 + rng.nextInt(1500);
        return 2000 + rng.nextInt(6000);
    }

    static Item[] build(int n) {
        int[] ks = shape(n);
        Item[] a = new Item[n];
        for (int i = 0; i < n; i++) a[i] = new Item(ks[i], i);
        return a;
    }

    static String show(Item[] a) {
        StringBuilder sb = new StringBuilder();
        long h = 0;
        for (int i = 0; i < a.length; i++) {
            h = h * 31 + a[i].id;
            if (a.length <= 80) {
                sb.append(a[i].id).append(' ');
            }
        }
        return sb + "#" + a.length + " " + h;
    }

    static String sortedness(Item[] a) {
        int out = 0;
        for (int i = 1; i < a.length; i++) {
            if (a[i - 1].key > a[i].key) out++;
        }
        return "inversions-adjacent " + out;
    }

    static void report() {
        Out.val("calls " + calls + " hash " + hash);
        if (full) {
            Out.val("trace " + trace);
        }
    }

    public static void main(String[] args) {
        rng = new Rng(Long.parseLong(args[0]));
        int ops = Integer.parseInt(args[1]);
        for (int op = 0; op < ops; op++) {
            int n = size();
            Item[] a = build(n);
            int how = rng.nextInt(8);
            int kind = rng.nextInt(10);
            // kind: 0..3 consistent comparator by key; 4 reversed; 5 key then id; 6 flip; 7 random; 8,9 throw
            mode = kind < 4 ? 0 : kind == 4 ? 1 : kind == 5 ? 2 : kind == 6 ? 3 : kind == 7 ? 4 : 5;
            boolean natural = rng.chance(25) && (mode == 0 || mode == 3 || mode == 5);
            if (natural && mode != 0) {
                mode = 0;
            }
            calls = 0;
            hash = 0;
            full = n <= 48;
            trace = new StringBuilder();
            flipAt = 1 + rng.nextInt(Math.max(1, Math.min(2 * n + 1, 400)));
            throwAt = 1 + rng.nextInt(Math.max(1, Math.min(2 * n + 1, 600)));
            script = new int[1 + rng.nextInt(7)];
            for (int i = 0; i < script.length; i++) script[i] = rng.nextInt(3) - 1;
            String what;
            switch (how) {
                case 0: what = "Arrays.sort(items"; break;
                case 1: what = "ArrayList.sort(items"; break;
                case 2: what = "LinkedList.sort(items"; break;
                case 3: what = "Arrays.asList(items).sort(items"; break;
                case 4: what = "Collections.sort(ArrayList"; break;
                case 5: what = "Collections.sort(LinkedList"; break;
                case 6: what = "Arrays.sort(items, shuffled twice"; break;
                default: what = "ArrayList.sort twice"; break;
            }
            Out.op(what + (natural ? ", natural" : ", mode " + mode) + ") n=" + n);
            Out.val("input " + show(a));
            try {
                switch (how) {
                    case 0:
                        if (natural) Arrays.sort(a); else Arrays.sort(a, CMP);
                        break;
                    case 1: {
                        ArrayList<Item> l = new ArrayList<>(Arrays.asList(a));
                        l.sort(natural ? null : CMP);
                        l.toArray(a);
                        break;
                    }
                    case 2: {
                        java.util.LinkedList<Item> l = new java.util.LinkedList<>(Arrays.asList(a));
                        l.sort(natural ? null : CMP);
                        for (int i = 0; i < a.length; i++) a[i] = l.get(i);
                        break;
                    }
                    case 3: {
                        List<Item> l = Arrays.asList(a);
                        l.sort(natural ? null : CMP);
                        break;
                    }
                    case 4: {
                        ArrayList<Item> l = new ArrayList<>(Arrays.asList(a));
                        try {
                            if (natural) Collections.sort(l); else Collections.sort(l, CMP);
                        } finally {
                            l.toArray(a);
                        }
                        break;
                    }
                    case 5: {
                        java.util.LinkedList<Item> l = new java.util.LinkedList<>(Arrays.asList(a));
                        try {
                            if (natural) Collections.sort(l); else Collections.sort(l, CMP);
                        } finally {
                            for (int i = 0; i < a.length; i++) a[i] = l.get(i);
                        }
                        break;
                    }
                    case 6: {
                        if (natural) Arrays.sort(a); else Arrays.sort(a, CMP);
                        report();
                        calls = 0;
                        hash = 0;
                        trace = new StringBuilder();
                        Collections.reverse(Arrays.asList(a));
                        if (natural) Arrays.sort(a); else Arrays.sort(a, CMP);
                        break;
                    }
                    default: {
                        ArrayList<Item> l = new ArrayList<>(Arrays.asList(a));
                        l.sort(natural ? null : CMP);
                        report();
                        calls = 0;
                        hash = 0;
                        trace = new StringBuilder();
                        l.sort(natural ? null : CMP);
                        l.toArray(a);
                        break;
                    }
                }
            } catch (Throwable t) {
                Out.ex(t);
            }
            report();
            Out.val("result " + show(a) + " " + sortedness(a));
        }
        Out.flush();
    }
}
