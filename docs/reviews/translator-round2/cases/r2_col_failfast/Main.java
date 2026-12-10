package cases.r2_col_failfast;

import java.util.ArrayList;
import java.util.Iterator;
import java.util.List;

/** Fail-fast iterators on a list and on a subList view. */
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
        List<String> a = new ArrayList<>(List.of("a", "b", "c", "d"));
        Iterator<String> it = a.iterator();
        it.next();
        a.add("e");
        System.out.println("root " + ex(it::next));
        List<String> sub = a.subList(1, 3);
        Iterator<String> sit = sub.iterator();
        sit.next();
        a.remove(0);
        System.out.println("view " + ex(sit::next));
        Iterator<String> it2 = a.iterator();
        System.out.println("fresh " + it2.next());
        it2.remove();
        System.out.println("removed " + a);
    }
}
