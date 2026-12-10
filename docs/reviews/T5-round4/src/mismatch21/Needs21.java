package rel;

import java.util.List;

/** Compiles only on a release that has List.getFirst (21). */
public class Needs21 {
    public static Object first(List<String> xs) {
        return xs.getFirst();
    }
}
