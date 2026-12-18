package gen.queues;

import gen.common.Out;
import gen.common.Rng;
import java.util.ArrayDeque;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Collection;
import java.util.Deque;
import java.util.Iterator;
import java.util.LinkedList;
import java.util.List;
import java.util.Queue;

/**
 * Queues and deques: ArrayDeque (its circular array grown and shifted as
 * the JDK's), LinkedList as a Deque and a Queue, Deque.reversed() views,
 * every Queue and Deque method, the Collection methods through them, and
 * ascending and descending iterators kept live across modifications.
 *
 * Arguments: seed, number of operations.
 */
public class Main {
    static final class Subject {
        final String name;
        final Deque<Object> d;
        final Subject root;

        Subject(String name, Deque<Object> d, Subject root) {
            this.name = name;
            this.d = d;
            this.root = root;
        }
    }

    static Rng rng;
    static final ArrayList<Subject> subjects = new ArrayList<>();
    static final ArrayList<Iterator<Object>> iters = new ArrayList<>();
    static final ArrayList<String> iterNames = new ArrayList<>();
    static int made;
    static final Object[] VALUES = {"a", "b", "c", "d", "e", "a", Integer.valueOf(1), Integer.valueOf(2)};

    static Object value() {
        return rng.chance(4) ? null : VALUES[rng.nextInt(VALUES.length)];
    }

    static String show(Collection<Object> c) {
        try {
            return c.toString();
        } catch (Throwable t) {
            return "!! " + t.getClass().getName() + ": " + t.getMessage();
        }
    }

    static void state(Subject s) {
        StringBuilder b = new StringBuilder(s.name).append(' ').append(show(s.d));
        if (s.root != null) {
            b.append(" | ").append(s.root.name).append(' ').append(show(s.root.d));
        }
        Out.state(b.toString());
    }

    static void add(Subject s) {
        if (subjects.size() >= 6) {
            Subject gone = subjects.remove(rng.nextInt(subjects.size()));
        }
        subjects.add(s);
        Out.val("made", s.name + " " + show(s.d));
    }

    static List<Object> fresh() {
        List<Object> l = new ArrayList<>();
        for (int i = rng.nextInt(25); i > 0; i--) {
            Object v = value();
            if (v != null) {
                l.add(v);
            }
        }
        return l;
    }

    static void opNew() {
        int k = rng.nextInt(6);
        made++;
        try {
            switch (k) {
                case 0: {
                    Out.op("new ArrayDeque()");
                    Deque<Object> d = new ArrayDeque<>();
                    d.addAll(fresh());
                    add(new Subject("ad" + made, d, null));
                    break;
                }
                case 1: {
                    int n = rng.between(-2, 20);
                    Out.op("new ArrayDeque(" + n + ")");
                    Deque<Object> d = new ArrayDeque<>(n);
                    for (Object o : fresh()) {
                        if (rng.chance(50)) {
                            d.addFirst(o);
                        } else {
                            d.addLast(o);
                        }
                    }
                    add(new Subject("ad" + made, d, null));
                    break;
                }
                case 2: {
                    List<Object> src = fresh();
                    if (rng.chance(5)) {
                        src.add(null);
                    }
                    Out.op("new ArrayDeque(" + src + ")");
                    Deque<Object> d = new ArrayDeque<>(src);
                    add(new Subject("ad" + made, d, null));
                    break;
                }
                case 3: {
                    Out.op("new LinkedList()");
                    Deque<Object> d = new LinkedList<>();
                    d.addAll(fresh());
                    add(new Subject("ll" + made, d, null));
                    break;
                }
                default: {
                    Subject s = subjects.get(rng.nextInt(subjects.size()));
                    if (s.root != null) {
                        Out.op(s.name + ".reversed() (back to the base)");
                    } else {
                        Out.op(s.name + ".reversed()");
                    }
                    Deque<Object> r = s.d.reversed();
                    add(new Subject("rev" + made, r, s));
                    break;
                }
            }
        } catch (Throwable t) {
            Out.ex(t);
        }
    }

    static void op(Subject s) {
        Deque<Object> d = s.d;
        Queue<Object> q = d;
        Object v = value();
        int k = rng.nextInt(40);
        try {
            switch (k) {
                case 0: Out.op(s.name + ".addFirst(" + v + ")"); d.addFirst(v); break;
                case 1: Out.op(s.name + ".addLast(" + v + ")"); d.addLast(v); break;
                case 2: Out.op(s.name + ".offerFirst(" + v + ")"); Out.val(d.offerFirst(v)); break;
                case 3: Out.op(s.name + ".offerLast(" + v + ")"); Out.val(d.offerLast(v)); break;
                case 4: Out.op(s.name + ".removeFirst()"); Out.val(d.removeFirst()); break;
                case 5: Out.op(s.name + ".removeLast()"); Out.val(d.removeLast()); break;
                case 6: Out.op(s.name + ".pollFirst()"); Out.val(d.pollFirst()); break;
                case 7: Out.op(s.name + ".pollLast()"); Out.val(d.pollLast()); break;
                case 8: Out.op(s.name + ".getFirst()"); Out.val(d.getFirst()); break;
                case 9: Out.op(s.name + ".getLast()"); Out.val(d.getLast()); break;
                case 10: Out.op(s.name + ".peekFirst()"); Out.val(d.peekFirst()); break;
                case 11: Out.op(s.name + ".peekLast()"); Out.val(d.peekLast()); break;
                case 12: Out.op(s.name + ".removeFirstOccurrence(" + v + ")"); Out.val(d.removeFirstOccurrence(v)); break;
                case 13: Out.op(s.name + ".removeLastOccurrence(" + v + ")"); Out.val(d.removeLastOccurrence(v)); break;
                case 14: Out.op(s.name + ".push(" + v + ")"); d.push(v); break;
                case 15: Out.op(s.name + ".pop()"); Out.val(d.pop()); break;
                case 16: Out.op("((Queue) " + s.name + ").offer(" + v + ")"); Out.val(q.offer(v)); break;
                case 17: Out.op("((Queue) " + s.name + ").poll()"); Out.val(q.poll()); break;
                case 18: Out.op("((Queue) " + s.name + ").peek()"); Out.val(q.peek()); break;
                case 19: Out.op("((Queue) " + s.name + ").element()"); Out.val(q.element()); break;
                case 20: Out.op("((Queue) " + s.name + ").remove()"); Out.val(q.remove()); break;
                case 21: Out.op(s.name + ".add(" + v + ")"); Out.val(d.add(v)); break;
                case 22: Out.op(s.name + ".remove(" + v + ")"); Out.val(d.remove(v)); break;
                case 23: Out.op(s.name + ".contains(" + v + ")"); Out.val(d.contains(v)); break;
                case 24: Out.op(s.name + ".size()/isEmpty()"); Out.val(d.size() + " " + d.isEmpty()); break;
                case 25: {
                    List<Object> l = fresh();
                    if (rng.chance(10)) {
                        l.add(null);
                    }
                    Out.op(s.name + ".addAll(" + l + ")");
                    Out.val(d.addAll(l));
                    break;
                }
                case 26: Out.op(s.name + ".removeAll([a, 1])"); Out.val(d.removeAll(Arrays.asList("a", 1))); break;
                case 27: Out.op(s.name + ".retainAll([a, b, c, 2])"); Out.val(d.retainAll(Arrays.asList("a", "b", "c", 2))); break;
                case 28: {
                    String p = String.valueOf(v);
                    Out.op(s.name + ".removeIf(equals " + p + ")");
                    Out.val(d.removeIf(x -> p.equals(String.valueOf(x))));
                    break;
                }
                case 29: Out.op(s.name + ".clear()"); if (rng.chance(30)) { d.clear(); } break;
                case 30: Out.op(s.name + ".toArray()"); Out.val(Arrays.toString(d.toArray())); break;
                case 31: {
                    StringBuilder b = new StringBuilder();
                    Out.op(s.name + ".forEach(append)");
                    d.forEach(x -> b.append(x).append(' '));
                    Out.val(b.toString());
                    break;
                }
                case 32: Out.op(s.name + ".containsAll([a, b])"); Out.val(d.containsAll(Arrays.asList("a", "b"))); break;
                case 33:
                case 34: {
                    String name = "it" + (++made);
                    boolean desc = rng.chance(40);
                    Out.op(s.name + (desc ? ".descendingIterator()" : ".iterator()") + " as " + name);
                    iters.add(desc ? d.descendingIterator() : d.iterator());
                    iterNames.add(name + "(" + s.name + ")");
                    if (iters.size() > 6) {
                        iters.remove(0);
                        iterNames.remove(0);
                    }
                    break;
                }
                case 35: {
                    StringBuilder b = new StringBuilder();
                    Out.op(s.name + ".stream().count()");
                    Out.val(d.stream().count());
                    break;
                }
                case 36: {
                    Out.op(s.name + ".equals(itself)/equals(copy)");
                    Out.val(d.equals(d) + " " + d.equals(new ArrayDeque<>(d)));
                    break;
                }
                case 37: {
                    // A deque's hash code is the identity hash code unless it is a list.
                    Out.op(s.name + ".hashCode() stable");
                    Out.val(d.hashCode() == d.hashCode());
                    break;
                }
                default: {
                    Out.op(s.name + " push/pop cycle");
                    for (int i = 0; i < 20; i++) {
                        d.addFirst("p" + i);
                        if (i % 3 == 0) {
                            d.pollLast();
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

    static void opIter() {
        int i = rng.nextInt(iters.size());
        Iterator<Object> it = iters.get(i);
        String name = iterNames.get(i);
        int k = rng.nextInt(10);
        try {
            if (k < 3) {
                Out.op(name + ".hasNext()");
                Out.val(it.hasNext());
            } else if (k < 7) {
                Out.op(name + ".next()");
                Out.val(it.next());
            } else if (k < 9) {
                Out.op(name + ".remove()");
                it.remove();
            } else {
                StringBuilder b = new StringBuilder();
                Out.op(name + ".forEachRemaining(append)");
                it.forEachRemaining(x -> b.append(x).append(' '));
                Out.val(b.toString());
            }
        } catch (Throwable t) {
            Out.ex(t);
        }
    }

    // ---- layout and callbacks -----------------------------------------
    //
    // A phase after the random walk (so the walk's traces stay prefixes):
    // an ArrayDeque grown past the sizes the walk reaches (its array grows
    // by a different rule below and above 64 elements), iterators kept
    // across the growth and read on (an iterator indexes the array, so
    // what it yields afterwards shows where the elements were put), and
    // what a deque is left holding when a predicate or action it was
    // handed throws or changes the deque.

    static final class Boom extends RuntimeException {
        Boom(String m) {
            super(m);
        }
    }

    static void fill(Deque<Object> d, int n, int ends) {
        for (int i = 0; i < n; i++) {
            Object v = Integer.valueOf(i);
            switch (ends == 2 ? rng.nextInt(2) : ends) {
                case 0:
                    d.addLast(v);
                    break;
                default:
                    d.addFirst(v);
                    break;
            }
        }
    }

    static void layout() {
        for (int round = 0; round < 60; round++) {
            int cap = rng.chance(30) ? rng.between(-1, 70) : 16;
            ArrayDeque<Object> d = cap == 16 ? new ArrayDeque<>() : new ArrayDeque<>(cap);
            int ends = rng.nextInt(3);
            int n0 = rng.between(0, 70);
            Out.op("layout new ArrayDeque(" + (cap == 16 ? "" : cap) + ") fill " + n0 + " ends " + ends);
            fill(d, n0, ends);
            // rotate the start around the array
            for (int r = rng.nextInt(20); r > 0; r--) {
                if (!d.isEmpty()) {
                    d.addLast(d.pollFirst());
                }
            }
            Iterator<Object> up = d.iterator();
            Iterator<Object> down = d.descendingIterator();
            int adv = rng.nextInt(5);
            StringBuilder trail = new StringBuilder();
            for (int i = 0; i < adv && up.hasNext(); i++) {
                trail.append(up.next()).append(' ');
            }
            for (int i = 0; i < adv && down.hasNext(); i++) {
                trail.append(down.next()).append(' ');
            }
            int more = rng.between(0, 90);
            int where = rng.nextInt(3);
            Out.op("layout fill " + more + " ends " + where + " after iterators advanced " + adv);
            fill(d, more, where);
            Out.state(show(d));
            for (Iterator<Object> it : List.of(up, down)) {
                StringBuilder b = new StringBuilder();
                try {
                    for (int i = 0; i < 200 && it.hasNext(); i++) {
                        b.append(it.next()).append(' ');
                        if (rng.chance(10)) {
                            it.remove();
                            b.append("x ");
                        }
                    }
                    Out.val("iterator " + b);
                } catch (Throwable e) {
                    Out.val("iterator " + b);
                    Out.ex(e);
                }
            }
            Out.state(show(d));
            // a stream over what the iterators left
            StringBuilder sb = new StringBuilder();
            try {
                d.stream().forEach(x -> sb.append(x).append(' '));
                Out.val("stream " + sb);
            } catch (Throwable e) {
                Out.val("stream " + sb);
                Out.ex(e);
            }
        }
        // An iterator's remove after the deque was changed behind it
        // deletes the wrong slot, or an empty one: what the damaged deque
        // then does for each method that reads it.
        for (int round = 0; round < 80; round++) {
            ArrayDeque<Object> d = new ArrayDeque<>();
            fill(d, rng.between(1, 9), 2);
            boolean desc = rng.chance(40);
            Iterator<Object> it = desc ? d.descendingIterator() : d.iterator();
            Out.op("stale remove " + d + (desc ? " descending" : ""));
            try {
                for (int i = rng.nextInt(3); i >= 0 && it.hasNext(); i--) {
                    it.next();
                }
                switch (rng.nextInt(5)) {
                    case 0:
                        d.pollFirst();
                        break;
                    case 1:
                        d.pollLast();
                        break;
                    case 2:
                        d.clear();
                        break;
                    case 3:
                        d.addFirst("z");
                        d.addLast("y");
                        break;
                    default:
                        d.pollFirst();
                        d.pollLast();
                        break;
                }
                it.remove();
            } catch (Throwable e) {
                Out.ex(e);
            }
            Out.state(show(d));
            for (int m = 0; m < 6; m++) {
                StringBuilder sb = new StringBuilder();
                try {
                    switch (m) {
                        case 0:
                            d.stream().forEach(x -> sb.append(x).append(' '));
                            break;
                        case 1:
                            d.forEach(x -> sb.append(x).append(' '));
                            break;
                        case 2:
                            sb.append(d.contains("a")).append(d.size());
                            break;
                        case 3:
                            sb.append(Arrays.toString(d.toArray()));
                            break;
                        case 4:
                            sb.append(d.removeIf(x -> x == null));
                            break;
                        default:
                            sb.append(d.pollFirst()).append(d.pollLast());
                            break;
                    }
                    Out.val("m" + m + " " + sb);
                } catch (Throwable e) {
                    Out.val("m" + m + " " + sb);
                    Out.ex(e);
                }
            }
        }
        for (int round = 0; round < 120; round++) {
            ArrayDeque<Object> d = new ArrayDeque<>();
            int n = rng.between(0, 12);
            fill(d, n, 2);
            for (int r = rng.nextInt(10); r > 0; r--) {
                if (!d.isEmpty()) {
                    d.addLast(d.pollFirst());
                }
            }
            int at = 1 + rng.nextInt(4);
            int mode = rng.nextInt(7);
            int[] calls = {0};
            Runnable fire = () -> {
                if (++calls[0] != at) {
                    return;
                }
                switch (mode) {
                    case 1:
                        throw new Boom("hook " + calls[0]);
                    case 2:
                        d.addLast("h");
                        break;
                    case 3:
                        d.pollFirst();
                        break;
                    case 4:
                        d.clear();
                        break;
                    case 5:
                        d.addFirst("f");
                        break;
                    case 6:
                        d.pollLast();
                        break;
                    default:
                        break;
                }
            };
            int k = rng.nextInt(9);
            Out.op("callbacks " + d + " mode " + mode + "@" + at + " case " + k);
            try {
                switch (k) {
                    case 0:
                        Out.val(d.removeIf(x -> {
                            fire.run();
                            return x != null && x.hashCode() % 3 == 0;
                        }));
                        break;
                    case 1: {
                        StringBuilder b = new StringBuilder();
                        d.forEach(x -> {
                            fire.run();
                            b.append(x).append(' ');
                        });
                        Out.val(b);
                        break;
                    }
                    case 2: {
                        StringBuilder b = new StringBuilder();
                        d.stream().forEach(x -> {
                            fire.run();
                            b.append(x).append(' ');
                        });
                        Out.val(b);
                        break;
                    }
                    case 3: {
                        StringBuilder b = new StringBuilder();
                        d.iterator().forEachRemaining(x -> {
                            fire.run();
                            b.append(x).append(' ');
                        });
                        Out.val(b);
                        break;
                    }
                    case 4:
                        Out.val(d.removeIf(x -> {
                            fire.run();
                            return true;
                        }));
                        break;
                    case 5:
                        Out.val(d.removeAll(List.of(0, 2, 4)));
                        fire.run();
                        break;
                    case 6:
                        Out.val(d.retainAll(List.of(1, 3, 5, 7)));
                        fire.run();
                        break;
                    case 7: {
                        Iterator<Object> it = d.descendingIterator();
                        StringBuilder b = new StringBuilder();
                        while (it.hasNext()) {
                            b.append(it.next()).append(' ');
                            fire.run();
                            if (rng.chance(30)) {
                                it.remove();
                            }
                        }
                        Out.val(b);
                        break;
                    }
                    default:
                        Out.val(Arrays.toString(d.toArray(new Object[rng.nextInt(4)])));
                        fire.run();
                        break;
                }
            } catch (Throwable e) {
                Out.ex(e);
            }
            Out.state(show(d));
        }
    }

    public static void main(String[] args) {
        long seed = Long.parseLong(args[0]);
        int ops = Integer.parseInt(args[1]);
        rng = new Rng(seed);
        add(new Subject("ad0", new ArrayDeque<>(fresh()), null));
        for (int n = 0; n < ops; n++) {
            int k = rng.nextInt(100);
            if (k < 7) {
                opNew();
            } else if (k < 25 && !iters.isEmpty()) {
                opIter();
            } else {
                op(subjects.get(rng.nextInt(subjects.size())));
            }
        }
        layout();
        Out.flush();
    }
}
