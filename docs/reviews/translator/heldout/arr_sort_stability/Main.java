package cases.arr_sort_stability;

import java.util.*;

public class Main {
    record Item(int key, int order) {}

    public static void main(String[] args) {
        // Stability on equal keys
        Item[] items = new Item[20];
        for (int i = 0; i < 20; i++) {
            items[i] = new Item(i % 4, i);
        }
        Arrays.sort(items, Comparator.comparingInt(Item::key));
        StringBuilder sb = new StringBuilder();
        for (Item it : items) {
            sb.append(it.key()).append(':').append(it.order()).append(' ');
        }
        System.out.println("stable: " + sb.toString().trim());

        // Primitive double[] sort with -0.0, 0.0, NaN, infinities
        double[] ds = {1.0, Double.NaN, 0.0, -0.0, -1.0, Double.NEGATIVE_INFINITY, Double.POSITIVE_INFINITY, -0.0, 0.0};
        Arrays.sort(ds);
        System.out.println("double sort: " + Arrays.toString(ds));

        // Int array partial sort
        int[] nums = {9, 5, 2, 8, 1, 7, 3};
        Arrays.sort(nums, 1, 6);
        System.out.println("range sort: " + Arrays.toString(nums));

        // Comparator violating contract (non-transitive / inconsistent) on 40 elements
        Integer[] bad = new Integer[40];
        for (int i = 0; i < 40; i++) bad[i] = i;
        try {
            Arrays.sort(bad, (a, b) -> {
                if (a % 3 == 0 && b % 3 == 1) return -1;
                if (a % 3 == 1 && b % 3 == 2) return -1;
                if (a % 3 == 2 && b % 3 == 0) return -1;
                return Integer.compare(a, b);
            });
            System.out.println("bad cmp: sorted without throwing, len=" + bad.length);
        } catch (IllegalArgumentException e) {
            System.out.println("bad cmp: " + e.getClass().getSimpleName() + ": " + e.getMessage());
        }
    }
}
