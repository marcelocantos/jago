package cases.r2_erasure_generic_array;

/** Generic array store: a wrong element is ArrayStoreException, a right one writes through. */
public class Main {
    static <T> T[] put(T[] a, T v) {
        a[0] = v;
        return a;
    }
    @SuppressWarnings("unchecked")
    static <T> T[] putObj(T[] a, Object v) {
        a[0] = (T) v;
        return a;
    }

    public static void main(String[] args) {
        String[] ss = {"a", "b"};
        put(ss, "z");
        System.out.println(ss[0] + ss[1]);
        try {
            putObj(ss, Integer.valueOf(7));
            System.out.println("stored " + ss[0]);
        } catch (Throwable t) {
            System.out.println("store " + t.getClass().getName() + " kept=" + ss[0]);
        }
        String[] one = {"q"};
        System.out.println(put(one, "r")[0]);
    }
}
