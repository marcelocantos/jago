package cases.aslist_writethrough_reviewer;

import java.util.*;

public class Main {
    public static void main(String[] args) {
        String[] arr = {"a", "b", "c"};
        List<String> list = Arrays.asList(arr);
        list.set(1, "B");
        System.out.println("after list.set: arr=" + Arrays.toString(arr) + " list=" + list);
        arr[2] = "C";
        System.out.println("after arr[2]=: arr=" + Arrays.toString(arr) + " list=" + list);

        try {
            list.add("d");
        } catch (UnsupportedOperationException e) {
            System.out.println("asList.add: " + e.getClass().getSimpleName());
        }
        try {
            list.remove(0);
        } catch (UnsupportedOperationException e) {
            System.out.println("asList.remove: " + e.getClass().getSimpleName());
        }

        int[] nums = {1, 2, 3, 4};
        System.out.println("copyOf5=" + Arrays.toString(Arrays.copyOf(nums, 6)));
        System.out.println("copyOfRange=" + Arrays.toString(Arrays.copyOfRange(nums, 1, 5)));
        System.out.println("eq=" + Arrays.equals(nums, new int[]{1, 2, 3, 4}) + " neq=" + Arrays.equals(nums, new int[]{1, 2, 3}));
        int[][] d1 = {{1, 2}, {3, 4}};
        int[][] d2 = {{1, 2}, {3, 4}};
        System.out.println("deepEq=" + Arrays.deepEquals(d1, d2) + " deepStr=" + Arrays.deepToString(d1));

        int[] f = new int[5];
        Arrays.fill(f, 1, 4, 7);
        System.out.println("fill=" + Arrays.toString(f));
        int[] sorted = {10, 20, 30, 40, 50};
        System.out.println("binSearch: " + Arrays.binarySearch(sorted, 30) + " " + Arrays.binarySearch(sorted, 25));
    }
}
