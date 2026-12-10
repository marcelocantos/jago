package cases.r2_eq_lookthrough;

/**
 * A local assigned once is looked through: an Integer never holds a String.
 * A reassigned local, and a local whose initialiser is a String, are refused
 * in methods main does not call.
 */
public class Main {
    static boolean boxedOnce() {
        Object o = Integer.valueOf(200);
        return o == Integer.valueOf(200);
    }
    static boolean boxedCached() {
        Object o = Integer.valueOf(3);
        return o == Integer.valueOf(3);
    }
    static boolean reassigned(boolean c) {
        Object a = Integer.valueOf(1);
        if (c) {
            a = "text";
        }
        return a == Integer.valueOf(1);
    }
    static boolean fromString() {
        Object a = new String("ab");
        Object b = "ab";
        return a == b;
    }

    public static void main(String[] args) {
        System.out.println(boxedOnce() + " " + boxedCached());
    }
}
