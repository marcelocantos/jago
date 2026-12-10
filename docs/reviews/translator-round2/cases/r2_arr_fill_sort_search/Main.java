package cases.r2_arr_fill_sort_search;

import java.util.Arrays;

/** Arrays.fill, sort, binarySearch, equals and deepToString, including NaN and negatives. */
public class Main {
    public static void main(String[] args) {
        int[] a = new int[5];
        Arrays.fill(a, 1, 4, 7);
        System.out.println(Arrays.toString(a));
        char[] cs = {'b', 'a', 'c'};
        Arrays.sort(cs);
        System.out.println(Arrays.toString(cs) + " " + Arrays.binarySearch(cs, 'b') + " " + Arrays.binarySearch(cs, 'd'));
        double[] ds = {3.0, Double.NaN, -0.0, 0.0, -1.0};
        Arrays.sort(ds);
        System.out.println(Arrays.toString(ds));
        System.out.println(Arrays.equals(new int[]{1, 2}, new int[]{1, 2}) + " " + Arrays.equals(new int[]{1}, new int[]{1, 2}));
        Object[] deep = {new int[]{1, 2}, "x", null};
        System.out.println(Arrays.deepToString(deep));
        System.out.println(Arrays.deepEquals(new Object[]{new int[]{1}}, new Object[]{new int[]{1}}));
        String[] ss = {"b", "a"};
        Arrays.sort(ss);
        System.out.println(Arrays.toString(ss));
    }
}
