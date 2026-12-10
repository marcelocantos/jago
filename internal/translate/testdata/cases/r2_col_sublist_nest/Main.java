package cases.r2_col_sublist_nest;

import java.util.ArrayList;
import java.util.List;

/** Nested subList: set and a structural add must be visible on the root. */
public class Main {
    public static void main(String[] args) {
        List<String> a = new ArrayList<>(List.of("a", "b", "c", "d", "e"));
        List<String> s1 = a.subList(1, 4);
        List<String> s2 = s1.subList(1, 3);
        System.out.println(s2);
        s2.set(0, "C");
        System.out.println("after-set " + a + " | " + s1 + " | " + s2);
        s2.add("X");
        System.out.println("after-add " + a + " | " + s1 + " | " + s2);
        try {
            s1.remove(0);
            System.out.println("after-remove " + a + " | " + s2);
        } catch (Throwable t) {
            System.out.println("remove " + t.getClass().getName() + " root=" + a);
        }
    }
}
