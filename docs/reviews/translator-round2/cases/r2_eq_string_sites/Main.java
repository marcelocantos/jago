package cases.r2_eq_string_sites;

/**
 * String-capable == in positions the maker's identity case does not use.
 * main does not call them, so each site must be its own diagnostic.
 */
public class Main {
    static Object field = "kept";
    static Object other = new String("kept");
    static boolean fieldCmp() { return field == other; }

    static boolean arrayElem(Object[] a, int i, int j) { return a[i] == a[j]; }

    static Object produce() { return new String("z"); }
    static boolean methodResult() { return produce() == produce(); }

    static <T> boolean tvar(T a, T b) { return a == b; }

    static boolean wild(java.util.List<?> a, java.util.List<?> b) { return a.get(0) == b.get(0); }

    static boolean ternary(boolean c, Object a, Object b) { return (c ? a : b) == "x"; }

    static boolean inIf(Object a) {
        if (a == "no") {
            return true;
        }
        return false;
    }

    static int index(Object a, int[] xs) { return xs[a == "k" ? 0 : 1]; }

    static final Object CONST_OBJ = "lit";
    static boolean constObj() { return CONST_OBJ == "lit"; }

    public static void main(String[] args) {
        System.out.println("sites-host");
    }
}
