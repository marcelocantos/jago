package r3;

import java.util.function.BiFunction;
import java.util.function.Function;
import java.util.function.IntFunction;
import java.util.function.Supplier;

/** Array and generic constructor references. */
public class Refs {
    static class Holder<T> {
        final T v;

        Holder(T v) {
            this.v = v;
        }
    }

    static class Two<A, B> {
        Two(A a) {
            tick("twoA");
            use(a);
        }

        Two(A a, B b) {
            tick("twoAB");
            use(a);
            use(b);
        }
    }

    void arrays() {
        IntFunction<int[]> ints = int[]::new;
        IntFunction<String[]> strings = String[]::new;
        IntFunction<String[][]> grids = String[][]::new;
        IntFunction<Holder[]> raw = Holder[]::new;
        use(ints.apply(1));
        use(strings.apply(2));
        use(grids.apply(3));
        use(raw.apply(4));
    }

    void genericRefs() {
        Function<String, Holder<String>> one = Holder::new;
        Function<String, Two<String, Integer>> first = Two::new;
        BiFunction<String, Integer, Two<String, Integer>> both = Two::new;
        Supplier<Records.Box<Integer>> emptyBox = () -> Records.Box.of(1);
        Function<Integer, Records.Box<Integer>> byInt = Records.Box::new;
        use(one.apply("h"));
        use(first.apply("a"));
        use(both.apply("a", 1));
        use(emptyBox.get());
        use(byInt.apply(3));
    }

    static void tick(String s) {}

    static void use(Object o) {
        o.hashCode();
    }
}
