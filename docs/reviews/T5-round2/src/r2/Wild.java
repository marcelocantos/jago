package r2;

import java.util.List;

/**
 * Captures, an F-bounded enum, a {@code Comparable<? super T>} chain, and
 * a capture whose bound mentions that same capture.
 */
public class Wild {
    <E extends Enum<E>> E decl(E value) {
        return value;
    }

    void enumCap(List<? extends Enum<?>> values) {
        Enum<?> value = values.get(0);
        Class<?> type = value.getDeclaringClass();
        use(type);
    }

    <T extends Comparable<? super T>> T min(T a, T b) {
        return a.compareTo(b) <= 0 ? a : b;
    }

    void superChain(List<? super Integer> below, List<? extends Comparable<? super Integer>> above) {
        Object low = below.get(0);
        Comparable<? super Integer> high = above.get(0);
        use(low);
        use(high);
    }

    void self(List<? extends Self<?>> values) {
        Self<?> value = values.get(0);
        use(value);
    }

    void box(List<? extends Box<?>> values) {
        Box<?> value = values.get(0);
        use(value.self());
    }

    void plain(List<? extends Number> xs, List<? super Integer> ys) {
        Number n = xs.get(0);
        Object o = ys.get(0);
        use(n);
        use(o);
    }

    static void use(Object value) {
        if (value == null) {
            throw new IllegalStateException("null");
        }
    }

    interface Self<T extends Self<T>> {}

    static class Box<T extends Box<T>> {
        T self() {
            return null;
        }
    }
}
