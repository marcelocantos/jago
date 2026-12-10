package cases.varargs;

import java.util.Arrays;
import java.util.List;

public class Main {
    static String show(Object... xs) {
        return xs == null ? "null-array" : xs.length + Arrays.toString(xs);
    }

    static String ints(int... xs) {
        return xs.length + ":" + Arrays.stream(xs).sum();
    }

    static String mixed(String first, int... rest) {
        return first + rest.length;
    }

    static String over(int a) {
        return "one";
    }

    static String over(int a, int b) {
        return "two";
    }

    static String over(int... xs) {
        return "var" + xs.length;
    }

    static String over2(Object o) {
        return "object";
    }

    static String over2(Object... os) {
        return "objects" + os.length;
    }

    static String strs(String... ss) {
        return String.join("|", ss) + "#" + ss.length;
    }

    static <T> List<T> listOf(T... items) {
        return Arrays.asList(items);
    }

    static double avg(double first, double... more) {
        double sum = first;
        for (double m : more) {
            sum += m;
        }
        return sum / (1 + more.length);
    }

    static long longs(long... xs) {
        long t = 0;
        for (long x : xs) {
            t += x;
        }
        return t;
    }

    static String chars(char... cs) {
        return new String(cs) + cs.length;
    }

    static int count(Object[]... arrays) {
        int n = 0;
        for (Object[] a : arrays) {
            n += a == null ? 100 : a.length;
        }
        return n;
    }

    public static void main(String[] args) {
        System.out.println(show() + " " + show(1) + " " + show(1, "two", 3.0, 'c', null) + " " + show((Object[]) null) + " " + show((Object) null) + " " + show(null, null) + " " + show(new Object[] {"a", "b"}) + " " + show(new Object[0]) + " " + show(1, new int[] {1}.length) + " " + show(List.of(1, 2)));
        System.out.println(ints() + " " + ints(5) + " " + ints(1, 2, 3) + " " + ints(new int[] {4, 5}) + " " + mixed("m") + " " + mixed("m", 1, 2) + " " + over(1) + " " + over(1, 2) + " " + over() + " " + over(1, 2, 3) + " " + over(new int[] {1}) + " " + over2("x") + " " + over2("x", "y") + " " + over2() + " " + over2((Object) new String[] {"a"}));
        String[] words = {"p", "q"};
        System.out.println(strs() + " " + strs("a") + " " + strs("a", "b", "c") + " " + strs(words) + " " + listOf(1, 2, 3) + " " + listOf("x").size() + " " + listOf().isEmpty() + " " + avg(10) + " " + avg(1, 2, 3, 4) + " " + longs(1, 2, 3L) + " " + longs() + " " + chars('o', 'k') + " " + chars() + " " + count() + " " + count(new Object[2], new Object[3]) + " " + count((Object[]) null) + " " + String.format("%s-%s", "a", "b") + " " + String.format("%d", 5) + " " + String.format("none") + " " + String.format("%s %s", (Object[]) words));
        Object[] passed = {1, 2};
        Object single = passed;
        System.out.println(show(passed) + " " + show(single).startsWith("1[[Ljava.lang.Object;@") + " " + show(passed, passed).substring(0, 1) + " " + show((Object) passed).substring(0, 1) + " " + Arrays.asList(1, 2).size() + " " + Arrays.asList(new Integer[] {1, 2, 3}).size() + " " + Arrays.asList(new int[] {1, 2, 3}).size() + " " + List.of(words).size() + " " + Math.max(1, 2) + String.valueOf(new char[] {'h', 'i'}));
    }
}
