package cases.adv_varargs_null;

// Varargs: a null argument alone is the array itself; (Object) null is one
// element; an array of a subtype passed to Object... is the array; zero
// arguments make an empty array, not null.
public class Main {
    static String count(Object... xs) { return xs == null ? "null array" : xs.length + ""; }
    static String ints(int... xs) { return xs.length + ":" + (xs.length > 0 ? xs[0] : -1); }

    public static void main(String[] args) {
        System.out.println(count() + " " + count((Object[]) null) + " " + count((Object) null) + " " + count(null, null));
        System.out.println(count(new Object[]{1, 2, 3}) + " " + count((Object) new Integer[]{1, 2}) + " " + count(1, "a", null));
        System.out.println(ints() + " " + ints(7) + " " + ints(new int[]{4, 5}));
        System.out.println(String.format("%s-%s", "a", "b") + " " + String.format("%s", (Object) null));
    }
}
