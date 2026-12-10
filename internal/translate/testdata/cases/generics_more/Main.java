package cases.generics_more;

import java.util.ArrayList;
import java.util.Arrays;
import java.util.Collection;
import java.util.Comparator;
import java.util.HashMap;
import java.util.List;
import java.util.Map;
import java.util.function.BiFunction;
import java.util.function.Function;
import java.util.function.Supplier;

public class Main {
    static class Pair<A, B> {
        final A first;
        final B second;

        Pair(A first, B second) {
            this.first = first;
            this.second = second;
        }

        <C> Pair<A, C> withSecond(C c) {
            return new Pair<>(first, c);
        }

        Pair<B, A> swap() {
            return new Pair<>(second, first);
        }

        static <X> Pair<X, X> twin(X x) {
            return new Pair<>(x, x);
        }

        @Override
        public String toString() {
            return "(" + first + ", " + second + ")";
        }
    }

    interface Transformer<I, O> {
        O apply(I in);

        default <R> Transformer<I, R> then(Transformer<? super O, ? extends R> next) {
            return in -> next.apply(apply(in));
        }

        static <T> Transformer<T, T> identity() {
            return t -> t;
        }
    }

    static abstract class Shape implements Comparable<Shape> {
        abstract double area();

        @Override
        public int compareTo(Shape o) {
            return Double.compare(area(), o.area());
        }

        @Override
        public String toString() {
            return getClass().getSimpleName() + String.format("(%.1f)", area());
        }
    }

    static class Square extends Shape {
        final double side;

        Square(double side) {
            this.side = side;
        }

        double area() {
            return side * side;
        }
    }

    static class Circle extends Shape {
        final double r;

        Circle(double r) {
            this.r = r;
        }

        double area() {
            return 3 * r * r;
        }
    }

    static class Box<T extends Comparable<T>> {
        private final List<T> items = new ArrayList<>();

        Box<T> add(T t) {
            items.add(t);
            return this;
        }

        T max() {
            T best = items.get(0);
            for (T t : items) {
                if (t.compareTo(best) > 0) {
                    best = t;
                }
            }
            return best;
        }
    }

    static class Cache<K, V> {
        private final Map<K, V> map = new HashMap<>();
        private final Function<? super K, ? extends V> loader;
        int loads;

        Cache(Function<? super K, ? extends V> loader) {
            this.loader = loader;
        }

        V get(K key) {
            V v = map.get(key);
            if (v == null) {
                v = loader.apply(key);
                map.put(key, v);
                loads++;
            }
            return v;
        }
    }

    static abstract class Node<T extends Node<T>> {
        final List<T> children = new ArrayList<>();

        @SuppressWarnings("unchecked")
        T self() {
            return (T) this;
        }

        T add(T child) {
            children.add(child);
            return self();
        }

        int size() {
            int n = 1;
            for (T c : children) {
                n += c.size();
            }
            return n;
        }
    }

    static class Dir extends Node<Dir> {
        final String name;

        Dir(String name) {
            this.name = name;
        }

        String path() {
            StringBuilder sb = new StringBuilder(name);
            for (Dir d : children) {
                sb.append('/').append(d.path());
            }
            return sb.toString();
        }
    }

    static <T extends Comparable<? super T>> T maxOf(Collection<? extends T> items) {
        T best = null;
        for (T t : items) {
            if (best == null || t.compareTo(best) > 0) {
                best = t;
            }
        }
        return best;
    }

    static double total(List<? extends Number> numbers) {
        double sum = 0;
        for (Number n : numbers) {
            sum += n.doubleValue();
        }
        return sum;
    }

    static void fill(List<? super Integer> sink, int n) {
        for (int i = 0; i < n; i++) {
            sink.add(i);
        }
    }

    @SafeVarargs
    static <T> List<T> listOf(T... items) {
        return new ArrayList<>(Arrays.asList(items));
    }

    static <T, R> List<R> mapAll(List<T> in, Function<? super T, ? extends R> f) {
        List<R> out = new ArrayList<>();
        for (T t : in) {
            out.add(f.apply(t));
        }
        return out;
    }

    static <A, B, C> Function<A, C> compose(Function<A, B> f, Function<B, C> g) {
        return a -> g.apply(f.apply(a));
    }

    static <T> T firstNonNull(Supplier<? extends T>... suppliers) {
        for (Supplier<? extends T> s : suppliers) {
            T t = s.get();
            if (t != null) {
                return t;
            }
        }
        return null;
    }

    public static void main(String[] args) {
        Pair<String, Integer> p = new Pair<>("a", 1);
        Pair<Integer, String> q = p.swap();
        Pair<String, List<String>> r = p.withSecond(List.of("x"));
        System.out.println(p + " " + q + " " + r + " " + Pair.twin(2.5) + " " + (q.first + 1) + " " + r.second.get(0).length() + " " + p.swap().swap().first.toUpperCase() + " " + Pair.<Long>twin(7L).first.getClass().getSimpleName());
        Transformer<String, Integer> length = String::length;
        Transformer<String, String> described = length.then(n -> n * n).then(n -> "len^2=" + n);
        System.out.println(described.apply("four") + " " + Transformer.<String>identity().then(length).apply("xyz") + " " + length.then(Integer::toBinaryString).apply("12345"));
        List<Shape> shapes = listOf(new Square(3), new Circle(1), new Square(1.5));
        shapes.sort(null);
        Shape biggest = maxOf(shapes);
        System.out.println(shapes + " " + biggest + " " + maxOf(List.of(3, 9, 4)) + " " + maxOf(List.of("pear", "apple")) + " " + new Box<String>().add("b").add("z").add("m").max() + " " + new Box<Integer>().add(4).add(-1).max() + " " + maxOf(new ArrayList<Integer>()) + " " + shapes.get(0).compareTo(shapes.get(2)));
        List<Number> sink = new ArrayList<>();
        fill(sink, 4);
        List<Object> objects = new ArrayList<>(List.of("s"));
        fill(objects, 2);
        System.out.println(total(List.of(1, 2.5, 3L)) + " " + total(sink) + " " + sink + " " + objects + " " + mapAll(List.of("a", "bb"), String::length) + " " + mapAll(List.of(1, 2), x -> "n" + x) + " " + compose((String s) -> s.length(), n -> n % 2 == 0).apply("even") + " " + firstNonNull(() -> null, () -> "second", () -> "third") + " " + Main.<String>firstNonNull());
        Cache<String, Integer> cache = new Cache<>(String::length);
        int sum = cache.get("abc") + cache.get("abc") + cache.get("de") + cache.get("abc");
        Cache<Integer, List<Integer>> lists = new Cache<>(n -> new ArrayList<>(List.of(n, n * 2)));
        lists.get(5).add(99);
        System.out.println(sum + " " + cache.loads + " " + lists.get(5) + " " + lists.loads);
        Dir root = new Dir("root").add(new Dir("a").add(new Dir("a1")).add(new Dir("a2"))).add(new Dir("b"));
        System.out.println(root.size() + " " + root.path() + " " + root.children.get(0).children.size() + " " + root.self().name);
        Integer[] nums = {1, 2, 3};
        String[] strs = {"x", "y"};
        Map<String, List<Pair<Integer, String>>> index = new HashMap<>();
        index.computeIfAbsent("k", k -> new ArrayList<>()).add(new Pair<>(1, "one"));
        index.computeIfAbsent("k", k -> new ArrayList<>()).add(new Pair<>(2, "two"));
        BiFunction<Integer, Integer, Integer> add = Integer::sum;
        Function<Integer, Function<Integer, Integer>> curried = a -> b -> a * b;
        Comparator<Pair<Integer, String>> bySecond = Comparator.comparing(x -> x.second);
        List<Pair<Integer, String>> pairs = index.get("k");
        pairs.sort(bySecond.reversed());
        System.out.println(Arrays.toString(nums) + Arrays.toString(strs) + " " + index + " " + add.andThen(x -> x * 2).apply(3, 4) + " " + curried.apply(6).apply(7) + " " + pairs.get(0).second + " " + index.get("k").get(1).first);
        List raw = new ArrayList();
        raw.add("text");
        raw.add(5);
        List<String> polluted = raw;
        try {
            String s = polluted.get(1);
            System.out.println(s);
        } catch (ClassCastException e) {
            System.out.println("heap pollution surfaces at the read: " + polluted.size() + " " + polluted.get(0));
        }
        Object viaObject = polluted.get(1);
        System.out.println(viaObject + " " + raw.contains(5));
    }
}
