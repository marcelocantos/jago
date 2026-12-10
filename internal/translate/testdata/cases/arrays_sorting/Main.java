package cases.arrays_sorting;

import java.util.Arrays;
import java.util.Collections;
import java.util.Comparator;

public class Main {
    public static void main(String[] args) {
        int[] ints = {5, -3, 9, 0, -3, 7, Integer.MIN_VALUE, 2};
        long[] longs = {3L, 1L << 40, -1L};
        double[] doubles = {2.5, -0.0, Double.NaN, 0.0, -1e10, Double.NEGATIVE_INFINITY, 1.5};
        char[] chars = "sorting".toCharArray();
        String[] strs = {"pear", "Apple", "fig", "apple", "Fig", ""};
        Integer[] boxed = {3, 1, 2, null == null ? 5 : 0};
        int[] part = ints.clone();
        Arrays.sort(part, 2, 6);
        Arrays.sort(ints);
        Arrays.sort(longs);
        Arrays.sort(doubles);
        Arrays.sort(chars);
        String[] natural = strs.clone();
        Arrays.sort(natural);
        String[] ci = strs.clone();
        Arrays.sort(ci, String.CASE_INSENSITIVE_ORDER);
        String[] byLen = strs.clone();
        Arrays.sort(byLen, Comparator.comparing(String::length).thenComparing(Comparator.reverseOrder()));
        Arrays.sort(boxed, Collections.reverseOrder());
        System.out.println(Arrays.toString(ints) + Arrays.toString(part) + Arrays.toString(longs) + Arrays.toString(doubles) + new String(chars) + Arrays.toString(natural) + Arrays.toString(ci) + Arrays.toString(byLen) + Arrays.toString(boxed));
        int[] filled = new int[5];
        Arrays.fill(filled, 7);
        Arrays.fill(filled, 1, 3, 9);
        int[] range = Arrays.copyOfRange(ints, 2, 5);
        int[] grown = Arrays.copyOf(range, 6);
        String[] grownS = Arrays.copyOf(strs, 8);
        boolean[] flags = new boolean[3];
        Arrays.fill(flags, true);
        System.out.println(Arrays.toString(filled) + Arrays.toString(range) + Arrays.toString(grown) + Arrays.toString(grownS) + Arrays.toString(flags) + " " + Arrays.equals(range, new int[] {range[0], range[1], range[2]}) + Arrays.equals(range, grown) + Arrays.equals(strs, strs.clone()) + " " + Arrays.hashCode(range) + " " + Arrays.hashCode(new String[] {"a", null}) + " " + Arrays.asList(strs).indexOf("fig") + " " + Arrays.stream(ints).filter(x -> x > 0).sum() + " " + Arrays.stream(strs).filter(s -> !s.isEmpty()).count() + " " + Arrays.binarySearch(ints, 7) + Arrays.binarySearch(ints, 8) + " " + Arrays.deepToString(new String[][] {{"a", null}, {}, null}) + " " + Arrays.deepEquals(new int[][] {{1}, {2, 3}}, new int[][] {{1}, {2, 3}}) + " " + Arrays.equals(new int[][] {{1}}, new int[][] {{1}}));
        int[][] jagged = new int[4][];
        for (int i = 0; i < jagged.length; i++) {
            jagged[i] = new int[i + 1];
            for (int j = 0; j <= i; j++) {
                jagged[i][j] = i * j;
            }
        }
        int[][][] cube = new int[2][3][2];
        cube[1][2][1] = 5;
        long total = 0;
        for (int[] row : jagged) {
            for (int v : row) {
                total += v;
            }
        }
        Arrays.sort(jagged, (x, y) -> y.length - x.length);
        System.out.println(Arrays.deepToString(jagged) + " " + total + " " + Arrays.deepToString(cube) + " " + cube.length + cube[0].length + cube[0][0].length + " " + jagged[0][3]);
    }
}
