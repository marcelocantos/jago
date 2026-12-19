package cases.string_eq;

/**
 * Converted String == shapes (🎯T47). Compile-time constants are
 * interned by the JVM, including across classes, so identity and
 * value agree. Comparison with null is a reference test Go keeps.
 * javac folds constant == constant; the translator still sees the
 * source comparison.
 */
public class Main {
    static final String LIT = "shared";

    public static void main(String[] args) {
        final String lit = "lit";
        String n = args.length == 0 ? null : "x";
        System.out.println(lit == "lit");
        System.out.println("a" + "b" == "ab");
        System.out.println(LIT == "shared");
        System.out.println(LIT == Other.LIT);
        System.out.println("shared" == Other.LIT);
        System.out.println(LIT != "other");
        System.out.println(n == null);
        System.out.println(null == n);
        System.out.println(n != null);
        String s = null;
        System.out.println(s == null);
        System.out.println(s != null);
    }
}
