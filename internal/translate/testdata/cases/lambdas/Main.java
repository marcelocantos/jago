package cases.lambdas;

import java.util.ArrayList;
import java.util.List;
import java.util.function.BiFunction;
import java.util.function.BinaryOperator;
import java.util.function.Consumer;
import java.util.function.Function;
import java.util.function.IntBinaryOperator;
import java.util.function.Predicate;
import java.util.function.Supplier;
import java.util.function.ToIntFunction;
import java.util.function.UnaryOperator;

public class Main {
    interface Transformer {
        String apply(String in, int times);

        default Transformer twice() {
            return (s, n) -> apply(apply(s, n), n);
        }
    }

    interface Check<T> {
        boolean test(T t);
    }

    static int base = 100;
    int field = 7;

    static String shout(String s) {
        return s.toUpperCase() + "!";
    }

    String decorate(String s) {
        return "<" + s + field + ">";
    }

    static <T, R> List<R> mapAll(List<T> in, Function<? super T, ? extends R> f) {
        List<R> out = new ArrayList<>();
        for (T t : in) {
            out.add(f.apply(t));
        }
        return out;
    }

    static <T> int count(List<T> in, Check<T> c) {
        int n = 0;
        for (T t : in) {
            if (c.test(t)) n++;
        }
        return n;
    }

    Supplier<String> supplier(String prefix) {
        return () -> prefix + field++;
    }

    public static void main(String[] args) {
        Function<String, Integer> len = String::length;
        Function<String, String> up = Main::shout;
        Main m = new Main();
        Function<String, String> deco = m::decorate;
        Supplier<List<String>> maker = ArrayList::new;
        Function<Integer, int[]> arr = int[]::new;
        BiFunction<String, String, Boolean> eq = String::equals;
        System.out.println(len.apply("hello"));
        System.out.println(up.apply("hey"));
        System.out.println(deco.apply("x"));
        m.field = 9;
        System.out.println(deco.apply("y"));
        List<String> made = maker.get();
        made.add("made");
        System.out.println(made);
        System.out.println(arr.apply(3).length);
        System.out.println(eq.apply("a", "a") + " " + eq.apply("a", "b"));
        Function<Integer, Integer> plus1 = x -> x + 1;
        Function<Integer, Integer> times2 = x -> x * 2;
        System.out.println(plus1.andThen(times2).apply(5));
        System.out.println(plus1.compose(times2).apply(5));
        System.out.println(Function.<Integer>identity().apply(8));
        int local = 3;
        IntBinaryOperator op = (a, b) -> a * b + local + base;
        System.out.println(op.applyAsInt(4, 5));
        base = 200;
        System.out.println(op.applyAsInt(4, 5));
        BinaryOperator<String> join = (a, b) -> a + "+" + b;
        System.out.println(join.apply("l", "r"));
        UnaryOperator<String> twice = s -> s + s;
        System.out.println(twice.apply("ab"));
        Predicate<String> empty = String::isEmpty;
        Predicate<String> longish = s -> s.length() > 3;
        System.out.println(empty.negate().and(longish).test("abcd") + " " + empty.or(longish).test("") + " " + longish.test("abc"));
        ToIntFunction<String> hash = String::hashCode;
        System.out.println(hash.applyAsInt("a"));
        List<String> words = List.of("one", "three", "five", "eleven");
        System.out.println(mapAll(words, String::length));
        System.out.println(mapAll(words, w -> w.charAt(0)));
        System.out.println(count(words, w -> w.length() > 3));
        Transformer rep = (s, n) -> s.repeat(n);
        System.out.println(rep.apply("ab", 2));
        System.out.println(rep.twice().apply("ab", 2));
        Supplier<String> sup = m.supplier("n");
        System.out.println(sup.get() + sup.get() + m.field);
        List<Runnable> actions = new ArrayList<>();
        StringBuilder log = new StringBuilder();
        for (int i = 0; i < 3; i++) {
            int captured = i;
            actions.add(() -> log.append(captured).append(';'));
        }
        for (Runnable r : actions) {
            r.run();
        }
        System.out.println(log);
        Consumer<String> printer = System.out::println;
        printer.accept("via consumer");
        Consumer<String> both = printer.andThen(s -> System.out.println(s.length()));
        both.accept("chain");
        Runnable block = () -> {
            int x = 1;
            x += local;
            System.out.println("block " + x);
        };
        block.run();
        Supplier<Supplier<String>> nested = () -> () -> "nested " + local;
        System.out.println(nested.get().get());
        Function<Integer, Function<Integer, Integer>> adder = a -> b -> a + b;
        System.out.println(adder.apply(3).apply(4));
        Object o = (Runnable) () -> System.out.println("cast lambda");
        ((Runnable) o).run();
        Function<String, Integer> nullFn = null;
        try {
            nullFn.apply("x");
        } catch (NullPointerException e) {
            System.out.println(e.getMessage());
        }
        try {
            Function<String, Integer> thrower = s -> {
                throw new IllegalStateException("from lambda " + s);
            };
            mapAll(words, thrower);
        } catch (IllegalStateException e) {
            System.out.println(e.getMessage());
        }
        try {
            String n = null;
            Supplier<Integer> bound = n::length;
            System.out.println(bound.get());
        } catch (NullPointerException e) {
            System.out.println("bound receiver null");
        }
    }
}
