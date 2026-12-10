package cases.arrays_basic;

import java.util.Arrays;

public class Main {
    static int sum(int... nums) {
        int t = 0;
        for (int n : nums) {
            t += n;
        }
        return t;
    }

    static String join(String sep, Object... parts) {
        StringBuilder sb = new StringBuilder();
        for (int i = 0; i < parts.length; i++) {
            if (i > 0) sb.append(sep);
            sb.append(parts[i]);
        }
        return sb.toString() + "#" + parts.length;
    }

    public static void main(String[] args) {
        int[] a = {5, 3, 9};
        int[] alias = a;
        int[] copy = a.clone();
        alias[0] = 50;
        copy[1] = 30;
        System.out.println(Arrays.toString(a) + Arrays.toString(copy) + (a == alias) + (a == copy) + a.equals(alias) + Arrays.equals(a, new int[] {50, 3, 9}) + " " + Arrays.hashCode(a) + " " + a.length);
        int[][] grid = new int[3][2];
        grid[2][1] = 7;
        int[] row = grid[2];
        row[0] = 6;
        grid[0] = new int[] {1, 2, 3};
        System.out.println(Arrays.toString(grid[0]) + Arrays.toString(grid[1]) + Arrays.toString(grid[2]) + grid[0].length + grid.length);
        String[][] names = {{"a", "b"}, {}, null, {"c"}};
        System.out.println(names[0][1] + names[1].length + (names[2] == null) + names[3][0] + names.length);
        long[] longs = new long[2];
        double[] doubles = new double[2];
        boolean[] flags = new boolean[2];
        char[] chars = new char[2];
        String[] strs = new String[2];
        Object[] objs = new Object[2];
        Integer[] boxed = new Integer[2];
        System.out.println(longs[0] + " " + doubles[1] + " " + flags[0] + " " + (int) chars[0] + " " + strs[1] + " " + objs[0] + " " + boxed[1]);
        Arrays.fill(longs, 9L);
        Arrays.fill(chars, 'z');
        System.arraycopy(a, 0, copy, 1, 2);
        int[] grown = Arrays.copyOf(a, 5);
        int[] slice = Arrays.copyOfRange(a, 1, 3);
        System.out.println(Arrays.toString(longs) + Arrays.toString(chars) + Arrays.toString(copy) + Arrays.toString(grown) + Arrays.toString(slice) + Arrays.toString(strs) + Arrays.toString(flags) + Arrays.toString(doubles));
        System.out.println(sum() + " " + sum(1) + " " + sum(1, 2, 3) + " " + sum(a) + " " + join("-") + " " + join("-", "x") + " " + join("-", 1, 'c', 2.5, null, "s") + " " + join("-", (Object[]) new Object[] {"p", "q"}) + " " + join("-", (Object) new String[] {"p", "q"}).endsWith("#1"));
        try {
            a[3] = 1;
        } catch (ArrayIndexOutOfBoundsException e) {
            System.out.println(e.getMessage());
        }
        try {
            System.out.println(a[-1]);
        } catch (ArrayIndexOutOfBoundsException e) {
            System.out.println(e.getMessage());
        }
        try {
            int size = -2;
            int[] bad = new int[size];
            System.out.println(bad.length);
        } catch (NegativeArraySizeException e) {
            System.out.println(e.getMessage());
        }
        try {
            System.arraycopy(a, 0, copy, 2, 5);
        } catch (ArrayIndexOutOfBoundsException e) {
            System.out.println(e.getMessage());
        }
        try {
            names[2][0] = "x";
        } catch (NullPointerException e) {
            System.out.println(e.getMessage());
        }
        int idx = 0;
        int[] seq = new int[4];
        seq[idx++] = idx++;
        seq[idx] += idx * 10;
        seq[++idx] = seq[idx - 1]++;
        System.out.println(Arrays.toString(seq) + idx);
        Object o = a;
        int[] back = (int[]) o;
        System.out.println(back[2] + " " + (o instanceof int[]) + " " + (o instanceof Object[]) + " " + o.getClass().getSimpleName() + " " + names.getClass().getName() + " " + strs.getClass().getSimpleName());
        Integer[] sorted = {3, 1, 2};
        Arrays.sort(sorted);
        String[] words = {"pear", "Apple", "fig"};
        Arrays.sort(words);
        System.out.println(Arrays.toString(sorted) + Arrays.toString(words) + Arrays.asList(sorted).indexOf(2) + Arrays.stream(words).count());
        final int[] counter = {0};
        Runnable inc = () -> counter[0]++;
        inc.run();
        inc.run();
        System.out.println(counter[0]);
    }
}
