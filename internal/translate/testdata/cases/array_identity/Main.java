package cases.array_identity;

import java.util.*;

/**
 * Arrays seen through Object keep their identity: what the translator
 * supports of array covariance. An array of a narrower element type
 * used as an Object[] is refused (diagnostics of the refusals tests).
 */
public class Main {
    static void fill(Object[] a, Object v) {
        for (int i = 0; i < a.length; i++) a[i] = v;
    }

    static String join(String sep, Object... xs) {
        StringBuilder sb = new StringBuilder();
        for (Object x : xs) sb.append(sb.length() == 0 ? "" : sep).append(x);
        return sb.toString();
    }

    public static void main(String[] args) {
        Object[] objs = {"a", 1, null};
        Object asObject = objs;
        Object[] back = (Object[]) asObject;
        back[2] = "set";
        System.out.println(Arrays.toString(objs) + " " + (back == objs) + " " + (asObject instanceof Object[]) + " " + (asObject instanceof String[]));
        String[] strs = {"x", "y"};
        Object so = strs;
        String[] sback = (String[]) so;
        sback[0] = "changed";
        System.out.println(Arrays.toString(strs) + " " + (sback == strs) + " " + (so instanceof Object[]) + " " + (so instanceof String[]) + " " + (so instanceof Integer[]));
        try {
            Integer[] wrong = (Integer[]) so;
            System.out.println(wrong.length);
        } catch (ClassCastException e) {
            System.out.println("CCE " + e.getMessage());
        }
        int[] ints = {1, 2};
        Object io = ints;
        System.out.println((io instanceof int[]) + " " + (io instanceof Object[]) + " " + ((int[]) io)[1]);
        Object[][] grid = {{1, 2}, {3}};
        Object go = grid;
        Object[][] gback = (Object[][]) go;
        gback[1][0] = 30;
        System.out.println(Arrays.deepToString(grid) + " " + (go instanceof Object[]) + " " + (go instanceof Object[][]));
        fill(objs, "z");
        System.out.println(Arrays.toString(objs));
        // A varargs call with an Object[] passes the array itself.
        Object[] shared = {"p", "q"};
        System.out.println(join("+", shared) + " " + join("+", "r", "s") + " " + join("+") + " " + join("+", (Object) shared).startsWith("[Ljava.lang.Object;"));
        // JDK members that only read their varargs take a narrower array.
        String[] words = {"u", "v"};
        System.out.println(String.format("%s-%s", (Object[]) words) + " " + String.join("/", words) + " " + Arrays.asList(words) + " " + List.of(words) + " " + Objects.hash((Object[]) words));
    }
}
