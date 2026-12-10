package cases.identity_refusals;

import java.io.Serializable;
import java.util.ArrayList;
import java.util.List;

/**
 * Reference comparison (D3). A Go string has no identity, so every ==
 * or != whose operands can both be a String at run time is refused,
 * whatever their static types; main calls none of the refused methods.
 * The comparisons below the line are not refused: a value of one of
 * those types is never a String, so its identity is a pointer.
 */
public class Main {
    static boolean strStr(String a, String b) { return a == b; }
    static boolean strObj(String a, Object b) { return a == b; }
    static boolean objStr(Object a, String b) { return a != b; }
    static boolean objObj(Object a, Object b) { return a == b; }
    static boolean csCs(CharSequence a, CharSequence b) { return a == b; }
    static boolean cmpCmp(Comparable<?> a, Comparable<?> b) { return a != b; }
    static boolean serSer(Serializable a, Serializable b) { return a == b; }
    static boolean csObj(CharSequence a, Object b) { return a == b; }
    static <T> boolean tvar(T a, T b) { return a == b; }
    static <T extends Comparable<T>> boolean tvarCmp(T a, T b) { return a == b; }
    static <T extends CharSequence> boolean tvarCs(T a, Object b) { return a != b; }
    static boolean ternary(boolean c, Object a, Object b, Object d) { return (c ? a : b) == d; }
    static boolean fromList(List<String> l, Object o) { return l.get(0) == o; }
    static boolean wildcard(List<?> l, List<?> m) { return l.get(0) == m.get(0); }
    static boolean reassigned(boolean c) {
        Object a = Integer.valueOf(1);
        Object b = Integer.valueOf(1);
        if (c) {
            b = "text";
        }
        return a == b;
    }
    static boolean fromString() {
        Object a = "lit", b = new StringBuilder("li").append("t").toString();
        return a == b;
    }
    static boolean inLambda(Object o) {
        java.util.function.Supplier<Boolean> s = () -> o == "x";
        return s.get();
    }

    // ---- not refused ----

    static class Node { int v; Node(int v) { this.v = v; } }
    enum Color { RED, GREEN }
    interface Shape {}
    static class Sq implements Shape {}

    static <T extends Node> boolean tvarNode(T a, T b) { return a == b; }
    static <T extends Shape> boolean tvarShape(T a, Object b) { return a == b; }

    public static void main(String[] args) {
        Node n1 = new Node(1), n2 = new Node(1);
        Object o1 = n1;
        System.out.println((n1 == n2) + " " + (n1 == n1) + " " + (n1 != n2));
        System.out.println((o1 == n1) + " " + (n2 == o1) + " " + (o1 != n2));
        Integer i1 = 127, i2 = 127, i3 = 1000, i4 = 1000;
        Object oi = i3;
        System.out.println((i1 == i2) + " " + (i3 == i4) + " " + (oi == i3) + " " + (oi == i4));
        Color c = Color.RED;
        Object oc = Color.RED;
        System.out.println((c == Color.RED) + " " + (oc == c) + " " + (c != Color.GREEN));
        int[] a1 = {1}, a2 = {1};
        Object oa = a1;
        System.out.println((a1 == a2) + " " + (oa == a1) + " " + (oa != a2));
        Shape s = new Sq();
        Object os = s;
        System.out.println((s == os) + " " + tvarNode(n1, n1) + " " + tvarNode(n1, n2) + " " + tvarShape(new Sq(), os) + " " + tvarShape((Sq) s, os));
        List<Node> nodes = new ArrayList<>();
        nodes.add(n1);
        System.out.println((nodes.get(0) == n1) + " " + (nodes.get(0) == o1));
        Object nul = null;
        String sn = null;
        System.out.println((nul == null) + " " + (sn == null) + " " + (o1 != null));
        final String lit = "lit";
        System.out.println(lit == "lit");
        System.out.println("a" + "b" == "ab");
        // Casts and conditionals are looked through: these operands are
        // boxes or application objects whatever their static type says.
        // A local assigned once holds what its initialiser can.
        Object oi1 = Integer.valueOf(127), oi2 = Integer.valueOf(127), oi3 = Integer.valueOf(128), oi4 = Integer.valueOf(128);
        Object on1 = n1, on2 = n2;
        System.out.println((oi1 == oi2) + " " + (oi3 == oi4) + " " + (on1 == on2) + " " + (on1 == n1) + " " + (on1 != on2));
        boolean flag = args.length == 0;
        System.out.println(((Object) 5 == (Object) 5) + " " + ((Object) 500 == (Object) 500) + " " + ((Object) 'a' == (Object) 'a')
                + " " + ((Object) n1 == o1) + " " + ((flag ? n1 : n2) == o1) + " " + ((flag ? n2 : n1) != o1));
    }
}
