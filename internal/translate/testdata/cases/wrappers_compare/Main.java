package cases.wrappers_compare;

import java.util.ArrayList;
import java.util.Arrays;
import java.util.Collections;
import java.util.Comparator;
import java.util.List;

public class Main {
    static <T extends Comparable<T>> String order(T a, T b) {
        int c = a.compareTo(b);
        return c < 0 ? "<" : c > 0 ? ">" : "=";
    }

    public static void main(String[] args) {
        System.out.println(order(1, 2) + order(2, 2) + order(3, 2) + " " + order(-1L, 1L) + " " + order(1.5, 1.5) + order(Double.NaN, 1.0) + order(0.0, -0.0) + order(-0.0, 0.0) + " " + order("apple", "banana") + order("b", "B") + order("", "a") + order("abc", "ab") + " " + order('a', 'b') + " " + order(true, false) + order(false, false) + " " + order((byte) 1, (byte) -1) + order((short) 5, (short) 5) + " " + order(1.5f, 2.5f) + " " + Integer.compare(5, 3) + Long.compare(3, 5) + Double.compare(1, 1) + Character.compare('b', 'a') + Boolean.compare(true, false) + Short.compare((short) 1, (short) 2) + Byte.compare((byte) 2, (byte) 1) + Float.compare(Float.NaN, 0f) + " " + "b".compareTo("a") + "a".compareTo("c") + "abc".compareTo("abd") + "abc".compareTo("abcde") + "B".compareToIgnoreCase("a") + " " + Integer.valueOf(7).compareTo(7) + Double.valueOf(1).compareTo(2.0));
        List<Integer> ints = new ArrayList<>(Arrays.asList(5, -2, 9, 0, -2, 7));
        List<Double> doubles = new ArrayList<>(Arrays.asList(2.5, -0.0, Double.NaN, 0.0, -1.0, Double.NEGATIVE_INFINITY));
        List<String> strs = new ArrayList<>(Arrays.asList("b", "A", "a", "B", "aa", "", "é", "Z", "10", "9"));
        List<Character> chars = new ArrayList<>(Arrays.asList('z', 'A', 'a', '0', ' '));
        List<Boolean> bools = new ArrayList<>(Arrays.asList(true, false, true));
        Collections.sort(ints);
        Collections.sort(doubles);
        Collections.sort(strs);
        Collections.sort(chars);
        Collections.sort(bools);
        System.out.println(ints + " " + doubles + " " + strs + " " + chars + " " + bools + " " + Collections.max(ints) + Collections.min(strs).length() + " " + Collections.max(strs) + " " + Collections.max(doubles) + " " + Collections.min(doubles));
        strs.sort(Comparator.comparing(String::length).thenComparing(String.CASE_INSENSITIVE_ORDER).thenComparing(Comparator.naturalOrder()));
        ints.sort(Comparator.comparingInt(Math::abs));
        List<Integer> withNull = new ArrayList<>(Arrays.asList(3, null, 1, null, 2));
        withNull.sort(Comparator.nullsFirst(Comparator.naturalOrder()));
        String nullsFirst = withNull.toString();
        withNull.sort(Comparator.nullsLast(Comparator.reverseOrder()));
        System.out.println(strs + " " + ints + " " + nullsFirst + " " + withNull + " " + Comparator.<Integer>naturalOrder().compare(1, 2) + Comparator.<Integer>reverseOrder().compare(1, 2) + Comparator.<String>naturalOrder().reversed().compare("a", "b") + " " + Integer.signum(Comparator.comparing(String::length).compare("aa", "b")));
        try {
            List<Integer> bad = new ArrayList<>(Arrays.asList(1, null));
            Collections.sort(bad);
        } catch (NullPointerException e) {
            System.out.println("null in natural sort");
        }
        Integer max = Integer.MAX_VALUE;
        Integer min = Integer.MIN_VALUE;
        System.out.println(max.compareTo(min) + " " + (max - min) + " " + Integer.compare(max, min) + " " + Long.valueOf(Long.MIN_VALUE).compareTo(Long.MAX_VALUE) + " " + Integer.sum(max, 1) + " " + Integer.max(min, max) + " " + Double.valueOf(0.1 + 0.2).compareTo(0.3) + " " + Double.compare(0.1 + 0.2, 0.3) + " " + Float.valueOf(0.1f).equals(0.1f) + " " + Double.valueOf(0.1f).equals(0.1) + " " + Integer.valueOf(65).equals((int) 'A') + " " + Character.valueOf('A').compareTo('B'));
    }
}
