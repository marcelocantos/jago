package cases.diagnosed;

import java.util.List;
import java.util.Random;

/**
 * Constructs the translator refuses. Each is in a method that main
 * does not call: the method becomes a stub, the diagnostics are in
 * diagnostics.txt, and the rest of the program still runs.
 */
public class Main {
    record Point(int x, int y) {
    }

    static boolean stringIdentity(String a, String b) {
        return a == b;
    }

    static boolean stringIdentityNot(String a, String b) {
        return a != b;
    }

    static Object[] arrayCovariance(String[] strings) {
        Object[] objects = strings;
        return objects;
    }

    static <T> T genericArray(T[] items) {
        return items[0];
    }

    static String callsGenericArray() {
        return genericArray(new String[] {"a"});
    }

    static int deconstruction(Object o) {
        if (o instanceof Point(int x, int y)) {
            return x + y;
        }
        return 0;
    }

    static int unmodelledMember() {
        return new Random(42).nextInt(10);
    }

    static long unmodelledStatic() {
        return Runtime.getRuntime().availableProcessors();
    }

    static String reflection(Object o) {
        return o.getClass().getDeclaredMethods()[0].getName();
    }

    static int parallel(List<Integer> list) {
        return list.parallelStream().mapToInt(Integer::intValue).sum();
    }

    // Comparing with null and with a constant through equals is fine.
    static String fine(String a) {
        if (a == null) {
            return "null";
        }
        return "x".equals(a) ? "x" : a;
    }

    static int tainted() {
        return unmodelledMember() + 1;
    }

    public static void main(String[] args) {
        System.out.println(fine(null) + " " + fine("x") + " " + fine("y") + " " + new Point(1, 2));
    }
}
