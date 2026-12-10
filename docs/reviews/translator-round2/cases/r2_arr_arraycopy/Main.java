package cases.r2_arr_arraycopy;

import java.util.Arrays;

/** System.arraycopy overlap in both directions, and a store into the wrong array type. */
public class Main {
    static String ex(Runnable r) {
        try { r.run(); return "ok"; }
        catch (Throwable t) { return t.getClass().getName(); }
    }

    public static void main(String[] args) {
        int[] right = {1, 2, 3, 4, 5};
        System.arraycopy(right, 0, right, 1, 3);
        System.out.println("right " + Arrays.toString(right));
        int[] left = {1, 2, 3, 4, 5};
        System.arraycopy(left, 1, left, 0, 3);
        System.out.println("left " + Arrays.toString(left));
        String[] src = {"x", "y"};
        String[] dst = {"", ""};
        System.arraycopy(src, 0, dst, 0, 2);
        System.out.println("str " + Arrays.toString(dst) + " same0=" + (dst[0] == src[0]));
        Integer[] bad = new Integer[2];
        System.out.println("type " + ex(() -> System.arraycopy(src, 0, bad, 0, 1)));
        System.out.println("null-src " + ex(() -> System.arraycopy(null, 0, dst, 0, 1)));
        System.out.println("bounds " + ex(() -> System.arraycopy(src, 1, dst, 0, 2)));
    }
}
