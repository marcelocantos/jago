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
        Out.flush();
    }
}
