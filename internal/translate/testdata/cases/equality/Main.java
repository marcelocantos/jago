package cases.equality;

import java.util.ArrayList;
import java.util.Arrays;
import java.util.HashMap;
import java.util.HashSet;
import java.util.LinkedList;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.TreeSet;

public class Main {
    enum Size {
        S, M, L
    }

    record Pair(int a, String b) {
    }

    static class Ref {
    }

    public static void main(String[] args) {
        int i = 1000;
        long l = 1000L;
        double d = 1000.0;
        float f = 1000f;
        char c = 'A';
        short s = 65;
        byte b = 65;
        System.out.println((i == l) + " " + (i == d) + " " + (l == f) + " " + (c == s) + " " + (c == b) + " " + (c == 65) + " " + (c == 65.0) + " " + (0.1 + 0.2 == 0.3) + " " + (0.1f + 0.2f == 0.3f) + " " + ((float) 0.1 == 0.1) + " " + (16777217 == 16777217f) + " " + (Long.MAX_VALUE == (double) Long.MAX_VALUE) + " " + (0.0 == -0.0) + " " + (Double.NaN == Double.NaN) + " " + (Double.NaN != Double.NaN) + " " + ('a' + 1 == 'b') + " " + (1 / 3 == 0) + " " + (true == !false) + " " + (i != l));
        Integer i1 = 127, i2 = 127, i3 = 1000, i4 = 1000;
        Long l1 = 127L;
        Integer n = null;
        Double d1 = 0.0, d2 = -0.0, nan1 = Double.NaN, nan2 = Double.NaN;
        System.out.println((i1 == i2) + " " + (i3 == i4) + " " + i3.equals(i4) + " " + (i3 == 1000) + " " + (i3 >= i4 && i3 <= i4) + " " + i1.equals(l1) + " " + l1.equals(127L) + " " + l1.equals(127) + " " + (i1.intValue() == l1) + " " + (n == null) + " " + d1.equals(d2) + " " + (d1.doubleValue() == d2) + " " + nan1.equals(nan2) + " " + (nan1.doubleValue() == nan2) + " " + (d1.compareTo(d2)) + " " + new Integer(5).equals(5) + " " + (Integer.valueOf(5) == Integer.valueOf(5)) + " " + (Integer.valueOf(500) == Integer.valueOf(500)) + " " + Boolean.valueOf(true).equals(true) + " " + Character.valueOf('x').equals('x') + " " + Character.valueOf('x').equals("x"));
        Ref r1 = new Ref(), r2 = new Ref(), r3 = r1;
        Object o = r1;
        int[] a1 = {1, 2}, a2 = {1, 2}, a3 = a1;
        System.out.println((r1 == r2) + " " + (r1 == r3) + " " + (o == r1) + " " + r1.equals(r2) + r1.equals(r3) + " " + (a1 == a2) + (a1 == a3) + a1.equals(a2) + Arrays.equals(a1, a2) + " " + (Size.M == Size.valueOf("M")) + Size.M.equals(Size.M) + (Size.S != Size.L) + " " + (new Pair(1, "x") == new Pair(1, "x")) + new Pair(1, "x").equals(new Pair(1, "x")) + new Pair(1, "x").equals(new Pair(1, "y")) + new Pair(1, null).equals(new Pair(1, null)) + " " + "abc".equals("abc") + "abc".equals("ABC") + "abc".equalsIgnoreCase("ABC") + "".equals(null) + " " + (null == null) + " " + ((Object) null == (Object) n));
        List<Integer> al = new ArrayList<>(List.of(1, 2, 3)), ll = new LinkedList<>(List.of(1, 2, 3));
        Set<Integer> hs = new HashSet<>(al), ts = new TreeSet<>(al);
        Map<String, Integer> m1 = new HashMap<>(), m2 = new HashMap<>();
        m1.put("a", 1);
        m2.put("a", 1);
        List<Object> mixed = new ArrayList<>(Arrays.asList(1, 1L, 1.0, "1", '1', null));
        System.out.println(al.equals(ll) + " " + al.equals(List.of(1, 2, 3)) + " " + al.equals(hs) + " " + hs.equals(ts) + " " + (al.hashCode() == ll.hashCode()) + " " + (hs.hashCode() == ts.hashCode()) + " " + m1.equals(m2) + " " + m1.equals(Map.of("a", 1)) + " " + m1.equals(Map.of("a", 1L)) + " " + List.of(1, 2).equals(Arrays.asList(1, 2)) + " " + List.of(1L).equals(List.of(1)) + " " + mixed.indexOf(1L) + mixed.indexOf(1.0) + mixed.indexOf("1") + mixed.indexOf('1') + mixed.indexOf(null) + mixed.indexOf(2) + " " + mixed.contains(1) + mixed.contains((short) 1) + " " + new ArrayList<>().equals(new LinkedList<>()) + " " + List.of().equals(Set.of()) + " " + Arrays.asList(a1).equals(Arrays.asList(a2)) + " " + List.of(List.of(1), List.of(2)).equals(List.of(List.of(1), List.of(2))));
        StringBuilder sb1 = new StringBuilder("x"), sb2 = new StringBuilder("x");
        System.out.println(sb1.equals(sb2) + " " + sb1.toString().equals(sb2.toString()) + " " + (sb1.compareTo(sb2) == 0) + " " + "x".contentEquals(sb1) + " " + "x".equals(sb1) + " " + new Object().equals(new Object()) + " " + java.util.Objects.equals(1, 1L) + java.util.Objects.equals("a", "a") + java.util.Objects.deepEquals(a1, a2) + " " + java.math.BigDecimal.ONE.equals(new java.math.BigDecimal("1.0")) + " " + java.time.LocalDate.of(2024, 1, 1).equals(java.time.LocalDate.parse("2024-01-01")) + " " + java.util.Optional.of("v").equals(java.util.Optional.of("v")));
    }
}
