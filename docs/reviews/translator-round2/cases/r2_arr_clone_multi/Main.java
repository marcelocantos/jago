package cases.r2_arr_clone_multi;

import java.util.Arrays;

/** clone is shallow; multi-dimensional arrays keep the inner identity. */
public class Main {
    public static void main(String[] args) {
        String[] a = {"a", "b"};
        String[] c = a.clone();
        System.out.println((a == c) + " " + (a[0] == c[0]));
        c[0] = "z";
        System.out.println(a[0] + " " + c[0]);
        int[][] m = {{1, 2}, {3}};
        int[][] n = m.clone();
        System.out.println((m == n) + " " + (m[0] == n[0]));
        n[0][0] = 9;
        n[1] = new int[]{7};
        System.out.println(m[0][0] + " " + m[1][0] + " " + Arrays.deepToString(m) + " " + Arrays.deepToString(n));
        int[] empty = {};
        System.out.println(empty.clone().length);
    }
}
