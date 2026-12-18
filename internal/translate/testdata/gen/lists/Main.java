package gen.lists;

import gen.common.Out;
import gen.common.Rng;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Collection;
import java.util.Collections;
import java.util.Comparator;
import java.util.Iterator;
import java.util.LinkedList;
import java.util.List;
import java.util.ListIterator;
import java.util.SequencedCollection;

/**
 * Lists: ArrayList, LinkedList, Arrays.asList, List.of and copyOf, the
 * Collections lists and wrappers, subList to depth 3, reversed(), and
 * iterators and list iterators kept live across mutations of the list
 * and of the lists it views or is viewed by.
 *
 * Arguments: seed, number of operations.
 */
public class Main {
    static final class Subject {
        final String name;
        final Collection<Object> coll;
        final List<Object> list; // null for a collection that is not a list
        final Subject root;      // the subject this one views, or null
        final String[] array;    // the array under Arrays.asList
        final int depth;
        LinkedList<Object> linked; // the subject typed as a LinkedList

        Subject(String name, Collection<Object> coll, List<Object> list, Subject root, String[] array, int depth) {
            this.name = name;
            this.coll = coll;
            this.list = list;
            this.root = root;
            this.array = array;
            this.depth = depth;
        }
    }

    static final class It {
        final String name;
        final Subject of;
        final Iterator<Object> it;
        final ListIterator<Object> lit; // null for a plain iterator

        It(String name, Subject of, Iterator<Object> it, ListIterator<Object> lit) {
            this.name = name;
            this.of = of;
            this.it = it;
            this.lit = lit;
        }
    }

    static Rng rng;
    static final ArrayList<Subject> subjects = new ArrayList<>();
    static final ArrayList<It> iterators = new ArrayList<>();
    static int made;

    static final Object[] VALUES = {"a", "b", "c", "d", "e", "A", "B", "a", null, Integer.valueOf(1), Integer.valueOf(2)};
    static final String[] STRINGS = {"a", "b", "c", "d", "e", "A", null};

    static Object value() {
        int i = rng.nextInt(100);
        if (i < 70) {
            return VALUES[rng.nextInt(7)];
        }
        if (i < 85) {
            return VALUES[7 + rng.nextInt(2)];
        }
        return VALUES[9 + rng.nextInt(2)];
    }

    static String stringValue() {
        return STRINGS[rng.nextInt(STRINGS.length)];
    }

    static String show(Object v) {
        return String.valueOf(v);
    }

    /** A description of a collection that may throw. */
    static String state(Collection<Object> c) {
        try {
            return c.toString();
        } catch (Throwable t) {
            return "!! " + t.getClass().getName() + ": " + t.getMessage();
        }
    }

    static void showState(Subject s) {
        StringBuilder b = new StringBuilder();
        b.append(s.name).append(' ').append(state(s.coll));
        for (Subject r = s.root; r != null; r = r.root) {
            b.append(" | ").append(r.name).append(' ').append(state(r.coll));
        }
        if (s.array != null) {
            b.append(" | array ").append(Arrays.toString(s.array));
        }
        Out.state(b.toString());
    }

    static void add(Subject s) {
        if (subjects.size() >= 10) {
            Subject gone = subjects.remove(rng.nextInt(subjects.size()));
            for (int i = iterators.size() - 1; i >= 0; i--) {
                if (iterators.get(i).of == gone) {
                    iterators.remove(i);
                }
            }
        }
        subjects.add(s);
        Out.val("made", s.name + " " + state(s.coll));
    }

    static String newName(String kind) {
        made++;
        return kind + made;
    }

    static Subject pick() {
        return subjects.get(rng.nextInt(subjects.size()));
    }

    /** A subject that is a list. */
    static Subject pickList() {
        for (int tries = 0; tries < 20; tries++) {
            Subject s = pick();
            if (s.list != null) {
                return s;
            }
        }
        return null;
    }

    static int index(Collection<Object> c) {
        int n;
        try {
            n = c.size();
        } catch (Throwable t) {
            n = 3;
        }
        return rng.between(-1, n + 1);
    }

    static ArrayList<Object> freshElements() {
        ArrayList<Object> out = new ArrayList<>();
        int n = rng.nextInt(6);
        for (int i = 0; i < n; i++) {
            out.add(value());
        }
        return out;
    }

    static Collection<Object> argCollection() {
        int k = rng.nextInt(10);
        if (k == 0) {
            return null;
        }
        if (k < 5) {
            return pick().coll;
        }
        return freshElements();
    }

    static Comparator<Object> comparator() {
        switch (rng.nextInt(4)) {
            case 0:
                return null;
            case 1:
                return (x, y) -> String.valueOf(x).compareTo(String.valueOf(y));
            case 2:
                return Collections.reverseOrder();
            default:
                return Collections.reverseOrder((x, y) -> String.valueOf(x).compareToIgnoreCase(String.valueOf(y)));
        }
    }

    // ---- construction -------------------------------------------------

    static void opNew() {
        int k = rng.nextInt(16);
        String what = "";
        try {
            switch (k) {
                case 0: {
                    what = "new ArrayList()";
                    Out.op(what);
                    List<Object> l = new ArrayList<>();
                    l.addAll(freshElements());
                    add(new Subject(newName("al"), l, l, null, null, 0));
                    break;
                }
                case 1: {
                    int cap = rng.between(-1, 4);
                    Out.op("new ArrayList(" + cap + ")");
                    List<Object> l = new ArrayList<>(cap);
                    add(new Subject(newName("al"), l, l, null, null, 0));
                    break;
                }
                case 2: {
                    Collection<Object> c = argCollection();
                    Out.op("new ArrayList(" + state0(c) + ")");
                    List<Object> l = new ArrayList<>(c);
                    add(new Subject(newName("al"), l, l, null, null, 0));
                    break;
                }
                case 3: {
                    Out.op("new LinkedList()");
                    LinkedList<Object> l = new LinkedList<>();
                    l.addAll(freshElements());
                    Subject sj = new Subject(newName("ll"), l, l, null, null, 0);
                    sj.linked = l;
                    add(sj);
                    break;
                }
                case 4: {
                    Collection<Object> c = argCollection();
                    Out.op("new LinkedList(" + state0(c) + ")");
                    LinkedList<Object> l = new LinkedList<>(c);
                    Subject sj = new Subject(newName("ll"), l, l, null, null, 0);
                    sj.linked = l;
                    add(sj);
                    break;
                }
                case 5: {
                    String[] a = new String[rng.nextInt(6)];
                    for (int i = 0; i < a.length; i++) {
                        a[i] = stringValue();
                    }
                    Out.op("Arrays.asList(" + Arrays.toString(a) + ")");
                    List l = Arrays.asList(a);
                    add(new Subject(newName("as"), l, l, null, a, 0));
                    break;
                }
                case 6: {
                    Out.op("Arrays.asList(literals)");
                    List l = Arrays.asList("p", "q", "r");
                    add(new Subject(newName("as"), l, l, null, null, 0));
                    break;
                }
                case 7:
                    opListOf();
                    break;
                case 8: {
                    Object[] a = new Object[rng.nextInt(5)];
                    for (int i = 0; i < a.length; i++) {
                        a[i] = rng.chance(90) ? VALUES[rng.nextInt(7)] : null;
                    }
                    Out.op("List.of(array " + Arrays.toString(a) + ")");
                    List<Object> l = List.of(a);
                    add(new Subject(newName("of"), l, l, null, null, 0));
                    break;
                }
                case 9: {
                    Collection<Object> c = argCollection();
                    Out.op("List.copyOf(" + state0(c) + ")");
                    List<Object> l = List.copyOf(c);
                    add(new Subject(newName("cp"), l, l, null, null, 0));
                    break;
                }
                case 10: {
                    Subject s = rng.chance(5) ? null : pickList();
                    Out.op("Collections.unmodifiableList(" + (s == null ? "null" : s.name) + ")");
                    List<Object> l = Collections.unmodifiableList(s == null ? null : s.list);
                    add(new Subject(newName("um"), l, l, s, null, s == null ? 0 : s.depth));
                    break;
                }
                case 11: {
                    Subject s = pick();
                    Out.op("Collections.unmodifiableCollection(" + s.name + ")");
                    Collection<Object> c = Collections.unmodifiableCollection(s.coll);
                    add(new Subject(newName("uc"), c, null, s, null, s.depth));
                    break;
                }
                case 12: {
                    int which = rng.nextInt(3);
                    if (which == 0) {
                        Out.op("Collections.emptyList()");
                        List<Object> l = Collections.emptyList();
                        add(new Subject(newName("em"), l, l, null, null, 0));
                    } else if (which == 1) {
                        Object v = value();
                        Out.op("Collections.singletonList(" + v + ")");
                        List<Object> l = Collections.singletonList(v);
                        add(new Subject(newName("sg"), l, l, null, null, 0));
                    } else {
                        int n = rng.between(-1, 4);
                        Object v = value();
                        Out.op("Collections.nCopies(" + n + ", " + v + ")");
                        List<Object> l = Collections.nCopies(n, v);
                        add(new Subject(newName("nc"), l, l, null, null, 0));
                    }
                    break;
                }
                case 13:
                case 14: {
                    Subject s = pickList();
                    if (s == null || s.depth >= 3) {
                        Out.op("skip");
                        return;
                    }
                    int from = index(s.coll);
                    int to = index(s.coll);
                    if (rng.chance(70) && from > to) {
                        int t = from;
                        from = to;
                        to = t;
                    }
                    Out.op(s.name + ".subList(" + from + ", " + to + ")");
                    List<Object> l = s.list.subList(from, to);
                    add(new Subject(newName("sub"), l, l, s, null, s.depth + 1));
                    break;
                }
                default: {
                    Subject s = pickList();
                    if (s == null || s.depth >= 3) {
                        Out.op("skip");
                        return;
                    }
                    if (s.linked != null && rng.chance(50)) {
                        Out.op("((LinkedList) " + s.name + ").reversed()");
                        LinkedList<Object> l = s.linked.reversed();
                        Subject sj = new Subject(newName("lrev"), l, l, s, null, s.depth + 1);
                        sj.linked = l;
                        add(sj);
                    } else if (rng.chance(50)) {
                        Out.op(s.name + ".reversed()");
                        List<Object> l = s.list.reversed();
                        add(new Subject(newName("rev"), l, l, s, null, s.depth + 1));
                    } else {
                        Out.op("((SequencedCollection) " + s.name + ").reversed()");
                        SequencedCollection<Object> sc = s.list;
                        SequencedCollection<Object> r = sc.reversed();
                        add(new Subject(newName("rsq"), r, (List<Object>) r, s, null, s.depth + 1));
                    }
                    break;
                }
            }
        } catch (Throwable t) {
            Out.ex(t);
        }
    }

    static String state0(Collection<Object> c) {
        return c == null ? "null" : state(c);
    }

    static void opListOf() {
        int n = rng.nextInt(11);
        Object[] v = new Object[n];
        for (int i = 0; i < n; i++) {
            v[i] = rng.chance(95) ? VALUES[rng.nextInt(7)] : null;
        }
        Out.op("List.of(" + n + " args " + Arrays.toString(v) + ")");
        List<Object> l;
        switch (n) {
            case 0: l = List.of(); break;
            case 1: l = List.of(v[0]); break;
            case 2: l = List.of(v[0], v[1]); break;
            case 3: l = List.of(v[0], v[1], v[2]); break;
            case 4: l = List.of(v[0], v[1], v[2], v[3]); break;
            case 5: l = List.of(v[0], v[1], v[2], v[3], v[4]); break;
            case 6: l = List.of(v[0], v[1], v[2], v[3], v[4], v[5]); break;
            case 7: l = List.of(v[0], v[1], v[2], v[3], v[4], v[5], v[6]); break;
            case 8: l = List.of(v[0], v[1], v[2], v[3], v[4], v[5], v[6], v[7]); break;
            case 9: l = List.of(v[0], v[1], v[2], v[3], v[4], v[5], v[6], v[7], v[8]); break;
            default: l = List.of(v[0], v[1], v[2], v[3], v[4], v[5], v[6], v[7], v[8], v[9]); break;
        }
        add(new Subject(newName("of"), l, l, null, null, 0));
    }

    // ---- queries ------------------------------------------------------

    static void opQuery(Subject s) {
        Collection<Object> c = s.coll;
        List<Object> l = s.list;
        int k = rng.nextInt(l == null ? 9 : 19);
        try {
            switch (k) {
                case 16: {
                    Out.op(s.name + ".stream().count()");
                    Out.val(c.stream().count());
                    break;
                }
                case 17: {
                    Iterable<Object> itb = c;
                    StringBuilder b = new StringBuilder();
                    Out.op("((Iterable) " + s.name + ").iterator() traversal");
                    for (Iterator<Object> i = itb.iterator(); i.hasNext(); ) {
                        b.append(i.next()).append('/');
                    }
                    Out.val(b.toString());
                    break;
                }
                case 18: {
                    Iterable<Object> lam = () -> c.iterator();
                    StringBuilder b = new StringBuilder();
                    Out.op("(Iterable) () -> " + s.name + ".iterator(), for-each");
                    for (Object x : lam) {
                        b.append(x).append('|');
                    }
                    Out.val(b.toString());
                    break;
                }
                case 0:
                    Out.op(s.name + ".size()");
                    Out.val(c.size());
                    break;
                case 1:
                    Out.op(s.name + ".isEmpty()");
                    Out.val(c.isEmpty());
                    break;
                case 2: {
                    Object v = value();
                    Out.op(s.name + ".contains(" + v + ")");
                    Out.val(c.contains(v));
                    break;
                }
                case 3: {
                    Collection<Object> o = argCollection();
                    Out.op(s.name + ".containsAll(" + state0(o) + ")");
                    Out.val(c.containsAll(o));
                    break;
                }
                case 4: {
                    Object o = rng.chance(50) ? pick().coll : rng.chance(50) ? c : freshElements();
                    Out.op(s.name + ".equals(" + show(o) + ")");
                    Out.val(c.equals(o));
                    break;
                }
                case 5:
                    Out.op(s.name + ".hashCode()");
                    if (l == null) {
                        // Collections.unmodifiableCollection keeps
                        // Object's identity hash: only its stability is
                        // the same from run to run.
                        Out.val("stable " + (c.hashCode() == c.hashCode()));
                    } else {
                        Out.val(c.hashCode());
                    }
                    break;
                case 6:
                    Out.op(s.name + ".toArray()");
                    Out.val(Arrays.toString(c.toArray()));
                    break;
                case 7: {
                    int n = rng.nextInt(6);
                    if (rng.chance(50)) {
                        Object[] a = new Object[n];
                        for (int i = 0; i < n; i++) {
                            a[i] = "z";
                        }
                        Out.op(s.name + ".toArray(new Object[" + n + "])");
                        Object[] r = c.toArray(a);
                        Out.val((r == a) + " " + Arrays.toString(r));
                    } else {
                        String[] a = new String[n];
                        for (int i = 0; i < n; i++) {
                            a[i] = "z";
                        }
                        Out.op(s.name + ".toArray(new String[" + n + "])");
                        String[] r = c.toArray(a);
                        Out.val((r == a) + " " + Arrays.toString(r));
                    }
                    break;
                }
                case 8: {
                    if (rng.chance(50)) {
                        Out.op(s.name + ".toArray(Object[]::new)");
                        Out.val(Arrays.toString(c.toArray(Object[]::new)));
                    } else {
                        StringBuilder b = new StringBuilder();
                        Out.op(s.name + ".forEach(append)");
                        c.forEach(x -> b.append(x).append(';'));
                        Out.val(b.toString());
                    }
                    break;
                }
                case 9: {
                    int i = index(c);
                    Out.op(s.name + ".get(" + i + ")");
                    Out.val(l.get(i));
                    break;
                }
                case 10: {
                    Object v = value();
                    Out.op(s.name + ".indexOf(" + v + ")");
                    Out.val(l.indexOf(v));
                    break;
                }
                case 11: {
                    Object v = value();
                    Out.op(s.name + ".lastIndexOf(" + v + ")");
                    Out.val(l.lastIndexOf(v));
                    break;
                }
                case 12:
                    Out.op(s.name + ".getFirst()");
                    Out.val(l.getFirst());
                    break;
                case 13:
                    Out.op(s.name + ".getLast()");
                    Out.val(l.getLast());
                    break;
                case 14: {
                    if (rng.chance(50)) {
                        Out.op("((SequencedCollection) " + s.name + ").getFirst()");
                        SequencedCollection<Object> sc = l;
                        Out.val(sc.getFirst());
                    } else {
                        Out.op("((SequencedCollection) " + s.name + ").getLast()");
                        SequencedCollection<Object> sc = l;
                        Out.val(sc.getLast());
                    }
                    break;
                }
                default: {
                    Iterable<Object> it = l;
                    StringBuilder b = new StringBuilder();
                    Out.op("((Iterable) " + s.name + ").forEach(append)");
                    it.forEach(x -> b.append(x).append(','));
                    Out.val(b.toString());
                    break;
                }
            }
        } catch (Throwable t) {
            Out.ex(t);
        }
    }

    // ---- mutations ----------------------------------------------------

    static void opMutate(Subject s) {
        Collection<Object> c = s.coll;
        List<Object> l = s.list;
        int k = rng.nextInt(l == null ? 8 : 23);
        try {
            switch (k) {
                case 0: {
                    Object v = value();
                    Out.op(s.name + ".add(" + v + ")");
                    Out.val(c.add(v));
                    break;
                }
                case 1: {
                    Object v = value();
                    Out.op(s.name + ".remove((Object) " + v + ")");
                    Out.val(c.remove(v));
                    break;
                }
                case 2: {
                    Collection<Object> o = argCollection();
                    Out.op(s.name + ".addAll(" + state0(o) + ")");
                    Out.val(c.addAll(o));
                    break;
                }
                case 3: {
                    Collection<Object> o = argCollection();
                    Out.op(s.name + ".removeAll(" + state0(o) + ")");
                    Out.val(c.removeAll(o));
                    break;
                }
                case 4: {
                    Collection<Object> o = argCollection();
                    Out.op(s.name + ".retainAll(" + state0(o) + ")");
                    Out.val(c.retainAll(o));
                    break;
                }
                case 5: {
                    String p = stringValue();
                    Out.op(s.name + ".removeIf(equals " + p + ")");
                    Out.val(c.removeIf(x -> p == null ? x == null : p.equals(x)));
                    break;
                }
                case 6:
                    Out.op(s.name + ".clear()");
                    c.clear();
                    break;
                case 7: {
                    Collection<Object> o = pick().coll;
                    Object a = value();
                    Object b = value();
                    Out.op("Collections.addAll(" + s.name + ", " + a + ", " + b + ")");
                    Out.val(Collections.addAll(c, a, b));
                    break;
                }
                case 8: {
                    int i = index(c);
                    Object v = value();
                    Out.op(s.name + ".add(" + i + ", " + v + ")");
                    l.add(i, v);
                    break;
                }
                case 9: {
                    int i = index(c);
                    Collection<Object> o = argCollection();
                    Out.op(s.name + ".addAll(" + i + ", " + state0(o) + ")");
                    Out.val(l.addAll(i, o));
                    break;
                }
                case 10: {
                    int i = index(c);
                    Object v = value();
                    Out.op(s.name + ".set(" + i + ", " + v + ")");
                    Out.val(l.set(i, v));
                    break;
                }
                case 11: {
                    int i = index(c);
                    Out.op(s.name + ".remove(" + i + ")");
                    Out.val(l.remove(i));
                    break;
                }
                case 12: {
                    Comparator<Object> cmp = comparator();
                    Out.op(s.name + ".sort(" + (cmp == null ? "null" : "cmp") + ")");
                    l.sort(cmp);
                    break;
                }
                case 13: {
                    Out.op(s.name + ".replaceAll(x+x)");
                    l.replaceAll(x -> x == null ? null : x.toString() + x);
                    break;
                }
                case 14: {
                    Object v = value();
                    Out.op(s.name + ".addFirst(" + v + ")");
                    l.addFirst(v);
                    break;
                }
                case 15: {
                    Object v = value();
                    Out.op(s.name + ".addLast(" + v + ")");
                    l.addLast(v);
                    break;
                }
                case 16:
                    Out.op(s.name + ".removeFirst()");
                    Out.val(l.removeFirst());
                    break;
                case 17:
                    Out.op(s.name + ".removeLast()");
                    Out.val(l.removeLast());
                    break;
                case 18: {
                    SequencedCollection<Object> sc = l;
                    Object v = value();
                    switch (rng.nextInt(4)) {
                        case 0:
                            Out.op("((SequencedCollection) " + s.name + ").addFirst(" + v + ")");
                            sc.addFirst(v);
                            break;
                        case 1:
                            Out.op("((SequencedCollection) " + s.name + ").addLast(" + v + ")");
                            sc.addLast(v);
                            break;
                        case 2:
                            Out.op("((SequencedCollection) " + s.name + ").removeFirst()");
                            Out.val(sc.removeFirst());
                            break;
                        default:
                            Out.op("((SequencedCollection) " + s.name + ").removeLast()");
                            Out.val(sc.removeLast());
                            break;
                    }
                    break;
                }
                case 19:
                    opCollections(s);
                    break;
                case 20: {
                    if (s.array != null && s.array.length > 0) {
                        int i = rng.nextInt(s.array.length);
                        String v = stringValue();
                        Out.op(s.name + " array[" + i + "] = " + v);
                        s.array[i] = v;
                    } else {
                        Object v = value();
                        Out.op(s.name + ".add(" + v + ") raw");
                        Out.val(c.add(v));
                    }
                    break;
                }
                default: {
                    // A store of another type through a raw view: the
                    // JVM's array under Arrays.asList has the elements'
                    // type.
                    int i = index(c);
                    Object v = rng.chance(50) ? Integer.valueOf(rng.nextInt(3)) : value();
                    Out.op(s.name + ".set(" + i + ", " + v + ") any");
                    List raw = l;
                    Out.val(raw.set(i, v));
                    break;
                }
            }
        } catch (Throwable t) {
            Out.ex(t);
        }
    }

    static void opCollections(Subject s) {
        List<Object> l = s.list;
        int k = rng.nextInt(14);
        try {
            switch (k) {
                case 0:
                    Out.op("Collections.sort(" + s.name + ")");
                    Collections.sort((List) l);
                    break;
                case 1: {
                    Comparator<Object> cmp = comparator();
                    Out.op("Collections.sort(" + s.name + ", " + (cmp == null ? "null" : "cmp") + ")");
                    Collections.sort(l, cmp);
                    break;
                }
                case 2:
                    Out.op("Collections.reverse(" + s.name + ")");
                    Collections.reverse(l);
                    break;
                case 3: {
                    int d = rng.between(-7, 7);
                    Out.op("Collections.rotate(" + s.name + ", " + d + ")");
                    Collections.rotate(l, d);
                    break;
                }
                case 4: {
                    Object v = value();
                    Out.op("Collections.fill(" + s.name + ", " + v + ")");
                    Collections.fill(l, v);
                    break;
                }
                case 5: {
                    int i = index(l);
                    int j = index(l);
                    Out.op("Collections.swap(" + s.name + ", " + i + ", " + j + ")");
                    Collections.swap(l, i, j);
                    break;
                }
                case 6: {
                    Object v = value();
                    Out.op("Collections.binarySearch(" + s.name + ", " + v + ")");
                    Out.val(Collections.binarySearch((List) l, v));
                    break;
                }
                case 7: {
                    Object v = value();
                    Out.op("Collections.binarySearch(" + s.name + ", " + v + ", cmp)");
                    Out.val(Collections.binarySearch(l, v, (x, y) -> String.valueOf(x).compareTo(String.valueOf(y))));
                    break;
                }
                case 8: {
                    Subject o = pick();
                    Out.op("Collections.disjoint(" + s.name + ", " + o.name + ")");
                    Out.val(Collections.disjoint(l, o.coll));
                    break;
                }
                case 9:
                    Out.op("Collections.max(" + s.name + ")");
                    Out.val(Collections.max((List) l));
                    break;
                case 10:
                    Out.op("Collections.min(" + s.name + ")");
                    Out.val(Collections.min((List) l));
                    break;
                case 11: {
                    Comparator<Object> cmp = comparator();
                    Out.op("Collections.max(" + s.name + ", " + (cmp == null ? "null" : "cmp") + ")");
                    Out.val(Collections.max(l, cmp));
                    break;
                }
                case 12: {
                    Comparator<Object> cmp = comparator();
                    Out.op("Collections.min(" + s.name + ", " + (cmp == null ? "null" : "cmp") + ")");
                    Out.val(Collections.min(l, cmp));
                    break;
                }
                default: {
                    Object v = value();
                    Out.op("Collections.frequency(" + s.name + ", " + v + ")");
                    Out.val(Collections.frequency(l, v));
                    break;
                }
            }
        } catch (Throwable t) {
            Out.ex(t);
        }
    }

    // ---- iterators ----------------------------------------------------

    static void opNewIterator(Subject s) {
        try {
            if (s.list != null && rng.chance(50)) {
                Out.op(s.name + ".listIterator()");
                ListIterator<Object> lit = s.list.listIterator();
                iterators.add(new It(newName("lit"), s, lit, lit));
            } else {
                Out.op(s.name + ".iterator()");
                iterators.add(new It(newName("it"), s, s.coll.iterator(), null));
            }
            if (iterators.size() > 8) {
                iterators.remove(0);
            }
        } catch (Throwable t) {
            Out.ex(t);
        }
    }

    static void opIterator() {
        It t = iterators.get(rng.nextInt(iterators.size()));
        int k = rng.nextInt(t.lit == null ? 5 : 11);
        try {
            switch (k) {
                case 0:
                case 1:
                    Out.op(t.name + "(" + t.of.name + ").hasNext()");
                    if (t.lit != null && rng.chance(50)) {
                        Out.val(t.lit.hasNext());
                    } else {
                        Out.val(t.it.hasNext());
                    }
                    break;
                case 2:
                case 3:
                    Out.op(t.name + "(" + t.of.name + ").next()");
                    if (t.lit != null && rng.chance(50)) {
                        Out.val(t.lit.next());
                    } else {
                        Out.val(t.it.next());
                    }
                    break;
                case 4:
                    if (rng.chance(80)) {
                        Out.op(t.name + "(" + t.of.name + ").remove()");
                        t.it.remove();
                    } else {
                        StringBuilder b = new StringBuilder();
                        Out.op(t.name + "(" + t.of.name + ").forEachRemaining(append)");
                        t.it.forEachRemaining(x -> b.append(x).append(' '));
                        Out.val(b.toString());
                    }
                    break;
                case 5:
                    Out.op(t.name + "(" + t.of.name + ").hasPrevious()");
                    Out.val(t.lit.hasPrevious());
                    break;
                case 6:
                    Out.op(t.name + "(" + t.of.name + ").previous()");
                    Out.val(t.lit.previous());
                    break;
                case 7:
                    Out.op(t.name + "(" + t.of.name + ").nextIndex()/previousIndex()");
                    Out.val(t.lit.nextIndex() + "/" + t.lit.previousIndex());
                    break;
                case 8: {
                    Object v = value();
                    Out.op(t.name + "(" + t.of.name + ").set(" + v + ")");
                    t.lit.set(v);
                    break;
                }
                case 9: {
                    Object v = value();
                    Out.op(t.name + "(" + t.of.name + ").add(" + v + ")");
                    t.lit.add(v);
                    break;
                }
                default:
                    Out.op(t.name + "(" + t.of.name + ").remove()");
                    t.lit.remove();
                    break;
            }
        } catch (Throwable e) {
            Out.ex(e);
        }
        showState(t.of);
    }

    // ---- callbacks that fail or alter the list ------------------------
    //
    // A phase after the random walk (so the walk's traces stay prefixes):
    // what a list is left holding when the function, comparator,
    // predicate or collection it was handed throws, or changes the list
    // from inside, on its nth call; and what a collection that lies
    // about its size does to addAll and the copy constructors.

    static final class Boom extends RuntimeException {
        Boom(String m) {
            super(m);
        }
    }

    /** On its nth firing: nothing, throw, or change the lists. */
    static final class Hook {
        final int at;
        final int mode;
        final List<Object> list;
        final List<Object> root;
        int calls;

        Hook(int at, int mode, List<Object> list, List<Object> root) {
            this.at = at;
            this.mode = mode;
            this.list = list;
            this.root = root;
        }

        String describe() {
            String[] names = {"calm", "throw", "add", "remove", "clear", "set", "add-root", "remove-root", "clear-root"};
            return names[mode] + "@" + at;
        }

        void fire() {
            calls++;
            if (calls != at) {
                return;
            }
            switch (mode) {
                case 1:
                    throw new Boom("hook " + calls);
                case 2:
                    list.add("h");
                    break;
                case 3:
                    if (!list.isEmpty()) {
                        list.remove(0);
                    }
                    break;
                case 4:
                    list.clear();
                    break;
                case 5:
                    if (!list.isEmpty()) {
                        list.set(0, "s");
                    }
                    break;
                case 6:
                    root.add("h");
                    break;
                case 7:
                    if (!root.isEmpty()) {
                        root.remove(root.size() - 1);
                    }
                    break;
                case 8:
                    root.clear();
                    break;
                default:
                    break;
            }
        }
    }

    static Hook hook(List<Object> list, List<Object> root) {
        int mode = rng.nextInt(9);
        if (mode == 0 || rng.chance(15)) {
            return new Hook(1 + rng.nextInt(4), 0, list, root);
        }
        return new Hook(1 + rng.nextInt(4), mode, list, root);
    }

    static void callbacks() {
        for (int round = 0; round < 120; round++) {
            boolean linked = rng.chance(40);
            List<Object> base = linked ? new LinkedList<>() : new ArrayList<>();
            int n = rng.between(0, 9);
            for (int i = 0; i < n; i++) {
                base.add(value());
            }
            List<Object> l = base;
            String name = linked ? "ll" : "al";
            int depth = rng.nextInt(3);
            for (int d = 0; d < depth && l.size() > 0; d++) {
                int a = rng.nextInt(l.size());
                int b = a + rng.nextInt(l.size() - a + 1);
                l = l.subList(a, b);
                name += ".sub(" + a + "," + b + ")";
            }
            Hook h = hook(l, base);
            int k = rng.nextInt(17);
            Out.op("callbacks " + name + " " + base + " hook " + h.describe() + " case " + k);
            try {
                switch (k) {
                    case 0:
                        Out.val(l.removeIf(x -> {
                            h.fire();
                            return x == null || x.equals("a") || x.equals("c");
                        }));
                        break;
                    case 1:
                        l.replaceAll(x -> {
                            h.fire();
                            return x == null ? "n" : x + "!";
                        });
                        break;
                    case 2: {
                        StringBuilder b = new StringBuilder();
                        l.forEach(x -> {
                            h.fire();
                            b.append(x).append(' ');
                        });
                        Out.val(b);
                        break;
                    }
                    case 3:
                        l.sort((x, y) -> {
                            h.fire();
                            return String.valueOf(x).compareTo(String.valueOf(y));
                        });
                        break;
                    case 4:
                        // List.of refuses contains(null): the list is
                        // left as far as the batch got.
                        Out.val(l.removeAll(List.of("a", "c", "e")));
                        break;
                    case 5:
                        Out.val(l.retainAll(List.of("a", "b", "c", "d")));
                        break;
                    case 6:
                        Out.val(l.addAll(freshElements()));
                        h.fire();
                        break;
                    case 7:
                        Out.val(l.addAll(rng.between(0, l.size()), freshElements()));
                        h.fire();
                        break;
                    case 8:
                        Out.val(l.containsAll(List.of("a", "b")));
                        h.fire();
                        break;
                    case 9: {
                        Iterator<Object> it = l.iterator();
                        int adv = rng.nextInt(3);
                        for (int i = 0; i < adv && it.hasNext(); i++) {
                            it.next();
                        }
                        StringBuilder b = new StringBuilder();
                        it.forEachRemaining(x -> {
                            h.fire();
                            b.append(x).append(' ');
                        });
                        Out.val(b);
                        break;
                    }
                    case 10: {
                        ListIterator<Object> it = l.listIterator();
                        for (int i = rng.between(0, l.size()); i > 0; i--) {
                            it.next();
                        }
                        StringBuilder b = new StringBuilder();
                        it.forEachRemaining(x -> {
                            h.fire();
                            b.append(x).append(' ');
                        });
                        Out.val(b + " next " + it.nextIndex());
                        break;
                    }
                    case 11: {
                        StringBuilder b = new StringBuilder();
                        l.stream().forEach(x -> {
                            h.fire();
                            b.append(x).append(' ');
                        });
                        Out.val(b);
                        break;
                    }
                    case 12:
                        Collections.sort(l, (x, y) -> {
                            h.fire();
                            return String.valueOf(y).compareTo(String.valueOf(x));
                        });
                        break;
                    case 13:
                        Out.val(l.equals(List.of("a", "b")) + " " + l.hashCode());
                        h.fire();
                        break;
                    case 14: {
                        Iterator<Object> it = l.iterator();
                        StringBuilder b = new StringBuilder();
                        while (it.hasNext()) {
                            Object x = it.next();
                            h.fire();
                            b.append(x).append(' ');
                            if (rng.chance(30)) {
                                it.remove();
                            }
                        }
                        Out.val(b);
                        break;
                    }
                    case 15: {
                        // Every method that refuses null, after the list
                        // was changed behind a sub-list: which is
                        // reported first, the null or the change.
                        for (int i = 0; i < h.at; i++) {
                            h.fire();
                        }
                        for (int m = 0; m < 6; m++) {
                            try {
                                switch (m) {
                                    case 0:
                                        Out.val("removeAll " + l.removeAll(null));
                                        break;
                                    case 1:
                                        Out.val("retainAll " + l.retainAll(null));
                                        break;
                                    case 2:
                                        Out.val("removeIf " + l.removeIf(null));
                                        break;
                                    case 3:
                                        l.replaceAll(null);
                                        Out.val("replaceAll");
                                        break;
                                    case 4:
                                        l.forEach(null);
                                        Out.val("forEach");
                                        break;
                                    default:
                                        Out.val("addAll " + l.addAll(null));
                                        break;
                                }
                            } catch (Throwable e) {
                                Out.ex(e);
                            }
                        }
                        break;
                    }
                    default: {
                        Object[] arr = new Object[rng.nextInt(4)];
                        Out.val(Arrays.toString(l.toArray(arr)) + " " + (arr.length > 0 ? Arrays.toString(arr) : ""));
                        h.fire();
                        break;
                    }
                }
            } catch (Throwable e) {
                Out.ex(e);
            }
            Out.state(name + " " + state(l) + " | root " + state(base));
        }
    }

    public static void main(String[] args) {
        long seed = Long.parseLong(args[0]);
        int ops = Integer.parseInt(args[1]);
        rng = new Rng(seed);
        for (int i = 0; i < 3; i++) {
            ArrayList<Object> l = freshElements();
            add(new Subject(newName("al"), l, l, null, null, 0));
        }
        for (int n = 0; n < ops; n++) {
            int k = rng.nextInt(100);
            if (k < 14) {
                opNew();
                continue;
            }
            if (k < 22) {
                opNewIterator(pick());
                continue;
            }
            if (k < 38 && !iterators.isEmpty()) {
                opIterator();
                continue;
            }
            Subject s = pick();
            if (k < 60) {
                opQuery(s);
            } else {
                opMutate(s);
            }
            showState(s);
        }
        callbacks();
        Out.flush();
    }
}
