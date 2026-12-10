package cases.functional_compose;

import java.util.ArrayList;
import java.util.List;
import java.util.function.BiConsumer;
import java.util.function.BiFunction;
import java.util.function.BiPredicate;
import java.util.function.BinaryOperator;
import java.util.function.Consumer;
import java.util.function.Function;
import java.util.function.IntBinaryOperator;
import java.util.function.IntPredicate;
import java.util.function.IntUnaryOperator;
import java.util.function.Predicate;
import java.util.function.Supplier;
import java.util.function.ToIntFunction;
import java.util.function.UnaryOperator;

public class Main {
    @FunctionalInterface
    interface TriFunction<A, B, C, R> {
        R apply(A a, B b, C c);

        default <V> TriFunction<A, B, C, V> andThen(Function<? super R, ? extends V> after) {
            return (a, b, c) -> after.apply(apply(a, b, c));
        }
    }

    static <T> Predicate<T> all(List<Predicate<T>> ps) {
        Predicate<T> out = t -> true;
        for (Predicate<T> p : ps) {
            out = out.and(p);
        }
        return out;
    }

    static <T> Function<T, T> pipeline(List<UnaryOperator<T>> steps) {
        Function<T, T> f = Function.identity();
        for (UnaryOperator<T> s : steps) {
            f = f.andThen(s);
        }
        return f;
    }

    static int apply(IntBinaryOperator op, int a, int b) {
        return op.applyAsInt(a, b);
    }

    public static void main(String[] args) {
        Predicate<String> nonEmpty = s -> !s.isEmpty();
        Predicate<String> shortish = s -> s.length() < 5;
        Predicate<String> startsA = s -> s.startsWith("a");
        Predicate<String> combined = nonEmpty.and(shortish).or(startsA.negate().and(s -> s.length() > 8));
        StringBuilder sb = new StringBuilder();
        for (String s : new String[] {"", "abc", "abcdef", "bcdefghij", "apple pie!"}) {
            sb.append(combined.test(s) ? 'T' : 'F').append(all(List.of(nonEmpty, shortish)).test(s) ? 't' : 'f');
        }
        System.out.println(sb + " " + Predicate.not(nonEmpty).test("") + " " + Predicate.<String>isEqual("x").test("x") + Predicate.isEqual(null).test(null) + " " + nonEmpty.negate().negate().test("y"));
        Function<Integer, Integer> inc = x -> x + 1, dbl = x -> x * 2;
        Function<Integer, String> show = x -> "<" + x + ">";
        UnaryOperator<String> upper = String::toUpperCase;
        BinaryOperator<Integer> maxOp = BinaryOperator.maxBy(Integer::compare), minOp = BinaryOperator.minBy(Integer::compare);
        BiFunction<Integer, Integer, Integer> add = Integer::sum;
        System.out.println(inc.andThen(dbl).apply(5) + " " + inc.compose(dbl).apply(5) + " " + inc.andThen(dbl).andThen(show).apply(1) + " " + show.compose(inc).apply(9) + " " + Function.<String>identity().andThen(upper).apply("id") + " " + pipeline(List.<UnaryOperator<String>>of(String::trim, upper, s -> s + "!")).apply("  hey ") + " " + maxOp.apply(3, 7) + minOp.apply(3, 7) + " " + add.andThen(x -> x * x).apply(2, 3) + " " + UnaryOperator.<Integer>identity().apply(4));
        List<String> log = new ArrayList<>();
        Consumer<String> a = s -> log.add("a:" + s), b = s -> log.add("b:" + s.length());
        a.andThen(b).andThen(a).accept("xy");
        BiConsumer<String, Integer> pair = (k, v) -> log.add(k + "=" + v);
        pair.andThen((k, v) -> log.add(k.repeat(v))).accept("z", 2);
        Supplier<List<String>> fresh = ArrayList::new;
        List<String> made = fresh.get();
        made.add("made");
        Supplier<Supplier<String>> lazy = () -> () -> "deep";
        BiPredicate<String, Integer> longer = (s, n) -> s.length() > n;
        System.out.println(log + " " + made + " " + (fresh.get() != fresh.get()) + " " + lazy.get().get() + " " + longer.test("abc", 2) + longer.negate().test("abc", 2) + longer.and((s, n) -> n > 0).test("abc", 0) + longer.or((s, n) -> n == 9).test("", 9));
        IntUnaryOperator square = x -> x * x, plusOne = x -> x + 1;
        IntPredicate even = x -> x % 2 == 0;
        ToIntFunction<String> len = String::length;
        TriFunction<Integer, Integer, Integer, Integer> vol = (x, y, z) -> x * y * z;
        Function<Integer, Function<Integer, Function<Integer, Integer>>> curried = x -> y -> z -> x + y * z;
        System.out.println(square.andThen(plusOne).applyAsInt(4) + " " + square.compose(plusOne).applyAsInt(4) + " " + IntUnaryOperator.identity().applyAsInt(7) + " " + even.negate().test(3) + even.and(x -> x > 10).test(12) + even.or(x -> x == 3).test(3) + " " + len.applyAsInt("four") + " " + apply(Math::max, 3, 9) + apply((x, y) -> x << y, 1, 10) + apply(Integer::sum, 2, 2) + " " + vol.andThen(v -> "v=" + v).apply(2, 3, 4) + " " + curried.apply(1).apply(2).apply(3));
        Runnable r = () -> log.add("ran");
        Runnable twice = () -> {
            r.run();
            r.run();
        };
        twice.run();
        Function<Object, String> describe = o -> o == null ? "null" : o.getClass().getSimpleName();
        Function<String, Object> widen = s -> s;
        System.out.println(log.subList(log.size() - 2, log.size()) + " " + describe.apply(1) + describe.apply("s") + describe.apply(null) + describe.compose(widen).apply("x") + " " + ((Function<Integer, Integer>) x -> x + 1).apply(1) + " " + ((Supplier<String>) () -> "cast").get());
    }
}
