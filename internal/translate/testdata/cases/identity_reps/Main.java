package cases.identity_reps;

import java.util.ArrayList;
import java.util.Arrays;
import java.util.HashMap;
import java.util.HashSet;
import java.util.List;
import java.util.Map;
import java.util.Objects;
import java.util.Set;
import java.util.function.IntSupplier;
import java.util.function.Supplier;

// Reference identity of every Java reference type whose Go
// representation is not a plain pointer (round 4, finding 2): arrays
// (empty ones too, clones, literals, copies), lambdas and method
// references (capturing, non-capturing at one site and at two, static
// and bound references), boxes, enums and records; through ==,
// Objects.equals, System.identityHashCode and hashed collections.
public class Main {
    enum Color { RED, GREEN }

    record Point(int x, int y) {
    }

    static int seven() {
        return 7;
    }

    int base = 3;

    int plus() {
        return base + 1;
    }

    static boolean same(int[] a, int[] b) {
        return a == b;
    }

    static boolean same(Object[] a, Object[] b) {
        return a == b;
    }

    static boolean same(IntSupplier a, IntSupplier b) {
        return a == b;
    }

    static boolean same(Supplier<String> a, Supplier<String> b) {
        return a == b;
    }

    static boolean same(Integer a, Integer b) {
        return a == b;
    }

    static boolean same(Long a, Long b) {
        return a == b;
    }

    static boolean same(Character a, Character b) {
        return a == b;
    }

    static boolean same(Boolean a, Boolean b) {
        return a == b;
    }

    static boolean same(Color a, Color b) {
        return a == b;
    }

    static boolean same(Point a, Point b) {
        return a == b;
    }


    static IntSupplier capture(int v) {
        return () -> v;
    }

    static IntSupplier fixed() {
        return () -> 42;
    }

    public static void main(String[] args) {
        int[] e1 = new int[0];
        int[] e2 = new int[0];
        int[] lit = {};
        int[] lit2 = new int[] {};
        int[] cl = e1.clone();
        int[] cp = Arrays.copyOf(e1, 0);
        System.out.println("empty arrays " + (e1 == e2) + " " + (e1 == e1) + " " + (e1 == cl) + " " + (lit == lit2) + " "
                + (e1 == cp) + " " + same(e1, e2) + " " + same(e1, e1) + " " + Objects.equals(e1, e2) + " "
                + Objects.equals(e1, e1) + " " + (System.identityHashCode(e1) == System.identityHashCode(e1)));
        Object[] s1 = new Object[0];
        Object[] t1 = new ArrayList<String>().toArray();
        Object[] t2 = new ArrayList<String>().toArray();
        System.out.println("other empties " + same(s1, new Object[0]) + " " + same(t1, t2) + " " + same(t1, t1));
        int[] a = {1, 2};
        int[] b = {1, 2};
        System.out.println("arrays " + (a == b) + " " + (a == a) + " " + same(a, a.clone()) + " " + a.equals(b) + " " + a.equals(a));

        Set<Object> arrays = new HashSet<>();
        arrays.add(e1);
        arrays.add(e2);
        arrays.add(e1);
        arrays.add(a);
        arrays.add(b);
        arrays.add(a);
        System.out.println("array set " + arrays.size() + " " + arrays.contains(e1) + " " + arrays.contains(new int[0]) + " "
                + arrays.contains(a) + " " + arrays.contains(new int[] {1, 2}));
        Map<Object, String> byArray = new HashMap<>();
        byArray.put(a, "a");
        byArray.put(b, "b");
        byArray.put(a, "a2");
        byArray.put(e1, "e1");
        System.out.println("array map " + byArray.size() + " " + byArray.get(a) + " " + byArray.get(b) + " " + byArray.get(e1)
                + " " + byArray.get(e2) + " " + byArray.containsKey(new int[] {1, 2}));
        List<Object> list = new ArrayList<>(List.of(a, e1));
        System.out.println("array list " + list.contains(a) + " " + list.contains(b) + " " + list.indexOf(e1) + " "
                + list.indexOf(e2) + " " + list.remove(b) + " " + list.size());

        IntSupplier c2 = capture(2);
        IntSupplier c3 = capture(3);
        IntSupplier c2b = capture(2);
        System.out.println("capturing " + same(c2, c3) + " " + same(c2, c2b) + " " + same(c2, c2) + " " + c2.getAsInt()
                + c3.getAsInt() + c2b.getAsInt());
        System.out.println("non-capturing one site " + same(fixed(), fixed()));
        Supplier<String> n1 = () -> "n";
        Supplier<String> n2 = () -> "n";
        System.out.println("non-capturing two sites " + same(n1, n2) + " " + same(n1, n1));
        IntSupplier r1 = Main::seven;
        IntSupplier r2 = Main::seven;
        System.out.println("static refs two sites " + same(r1, r2) + " " + same(r1, r1));
        Main m = new Main();
        IntSupplier b1 = m::plus;
        IntSupplier b2 = m::plus;
        System.out.println("bound refs " + same(b1, b2) + " " + same(b1, b1) + " " + b1.getAsInt());
        Set<Object> fns = new HashSet<>();
        fns.add(c2);
        fns.add(c3);
        fns.add(c2b);
        fns.add(c2);
        fns.add(b1);
        fns.add(b2);
        System.out.println("function set " + fns.size() + " " + fns.contains(c2) + " " + fns.contains(capture(2)) + " "
                + fns.remove(c3) + " " + fns.size());
        List<IntSupplier> listeners = new ArrayList<>(List.of(c2, c3, c2b));
        listeners.remove(c3);
        System.out.println("listeners " + listeners.size() + " " + listeners.indexOf(c2b) + " "
                + (System.identityHashCode(c2) == System.identityHashCode(c2)));

        Integer i1 = 100;
        Integer i2 = 100;
        Integer i3 = 1000;
        Integer i4 = 1000;
        Long l1 = 5L;
        Long l2 = 5L;
        Character ch1 = 'a';
        Character ch2 = 'a';
        Boolean bo1 = true;
        Boolean bo2 = Boolean.valueOf("TRUE");
        System.out.println("boxes " + same(i1, i2) + " " + same(i3, i4) + " " + same(i3, i3) + " " + same(l1, l2) + " "
                + same(ch1, ch2) + " " + same(bo1, bo2) + " " + same(Integer.valueOf(-128), Integer.valueOf(-128)) + " "
                + same(Integer.valueOf(128), Integer.valueOf(128)));
        System.out.println("enums " + same(Color.RED, Color.valueOf("RED")) + " " + same(Color.RED, Color.GREEN));
        Point p1 = new Point(1, 2);
        Point p2 = new Point(1, 2);
        System.out.println("records " + same(p1, p2) + " " + same(p1, p1) + " " + p1.equals(p2));
    }
}
