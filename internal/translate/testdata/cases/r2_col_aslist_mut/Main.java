package cases.r2_col_aslist_mut;

import java.util.Arrays;
import java.util.Collections;
import java.util.List;

/** Arrays.asList set, sort, replaceAll, and a raw set of the wrong type. */
public class Main {
    static String ex(Runnable r) {
        try {
            r.run();
            return "ok";
        } catch (Throwable t) {
            return t.getClass().getName();
        }
    }

    public static void main(String[] args) {
        String[] arr = {"c", "a", "b"};
        List<String> view = Arrays.asList(arr);
        view.set(0, "C");
        System.out.println(arr[0] + " " + view.get(0));
        arr[1] = "A";
        System.out.println(view.get(1));
        view.replaceAll(s -> s + "!");
        System.out.println(Arrays.toString(arr) + " " + view);
        Collections.sort(view);
        System.out.println(Arrays.toString(arr));
        List raw = Arrays.asList("p", "q");
        System.out.println(ex(() -> raw.set(0, Integer.valueOf(1))));
        System.out.println(raw.get(0));
    }
}
