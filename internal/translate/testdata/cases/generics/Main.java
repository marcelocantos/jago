package cases.generics;

import java.util.ArrayList;
import java.util.HashMap;
import java.util.List;
import java.util.Map;

public class Main {
    static class Box<T> {
        private T value;

        Box(T value) {
            this.value = value;
        }

        T get() {
            return value;
        }

        void set(T v) {
            value = v;
        }

        <R> Box<R> map(java.util.function.Function<T, R> f) {
            return new Box<>(f.apply(value));
        }

        @Override
        public String toString() {
            return "Box(" + value + ")";
        }
    }

    static class Pair<A extends Comparable<A>, B> {
        final A first;
        final B second;

        Pair(A first, B second) {
            this.first = first;
            this.second = second;
        }

        boolean firstBefore(Pair<A, ?> other) {
            return first.compareTo(other.first) < 0;
        }
    }

    static class NumberBox<N extends Number> extends Box<N> {
        NumberBox(N n) {
            super(n);
        }

        double doubled() {
            return get().doubleValue() * 2;
        }
    }

    interface Repo<T, ID> {
        T find(ID id);

        void save(ID id, T t);
    }

    static class MemRepo<T> implements Repo<T, Long> {
        private final Map<Long, T> data = new HashMap<>();

        public T find(Long id) {
            return data.get(id);
        }

        public void save(Long id, T t) {
            data.put(id, t);
        }
    }

    static class Version implements Comparable<Version> {
        final int major;

        Version(int major) {
            this.major = major;
        }

        @Override
        public int compareTo(Version o) {
            return Integer.compare(major, o.major);
        }

        @Override
        public String toString() {
            return "v" + major;
        }
    }

    static <T extends Comparable<T>> T max(List<T> items) {
        T best = items.get(0);
        for (T t : items) {
            if (t.compareTo(best) > 0) {
                best = t;
            }
        }
        return best;
    }

    static <T> T firstOr(List<? extends T> items, T fallback) {
        return items.isEmpty() ? fallback : items.get(0);
    }

    static double sum(List<? extends Number> nums) {
        double total = 0;
        for (Number n : nums) {
            total += n.doubleValue();
        }
        return total;
    }

    static void fill(List<? super Integer> sink) {
        sink.add(1);
        sink.add(2);
    }

    @SafeVarargs
    static <T> List<T> listOf(T... items) {
        List<T> out = new ArrayList<>();
        for (T t : items) {
            out.add(t);
        }
        return out;
    }

    @SuppressWarnings("unchecked")
    public static void main(String[] args) {
        Box<String> bs = new Box<>("hello");
        String s = bs.get();
        System.out.println(s.length());
        Box<Integer> bi = bs.map(String::length);
        int n = bi.get();
        System.out.println(n + 1);
        bi.set(41);
        System.out.println(bi.get() + 1);
        System.out.println(bs + " " + bi);
        Box<Box<String>> nested = new Box<>(bs);
        System.out.println(nested.get().get().toUpperCase());
        Pair<String, Integer> p1 = new Pair<>("a", 1);
        Pair<String, Double> p2 = new Pair<>("b", 2.0);
        System.out.println(p1.firstBefore(p2) + " " + p2.firstBefore(p1));
        NumberBox<Integer> nb = new NumberBox<>(21);
        System.out.println(nb.doubled());
        Box<? extends Number> wild = nb;
        Number num = wild.get();
        System.out.println(num.intValue());
        Repo<String, Long> repo = new MemRepo<>();
        repo.save(1L, "one");
        System.out.println(repo.find(1L) + " " + repo.find(2L));
        System.out.println(max(listOf(3, 9, 4)));
        System.out.println(max(listOf("pear", "apple", "zebra")));
        System.out.println(max(listOf(new Version(2), new Version(7), new Version(5))));
        System.out.println(firstOr(new ArrayList<String>(), "fallback"));
        System.out.println(firstOr(listOf(1.5), 0.0));
        System.out.println(sum(listOf(1, 2.5, 3L)));
        List<Number> sink = new ArrayList<>();
        fill(sink);
        List<Object> objs = new ArrayList<>();
        fill(objs);
        System.out.println(sink + " " + objs);
        Box raw = bs;
        raw.set(42);
        try {
            String bad = bs.get();
            System.out.println(bad);
        } catch (ClassCastException e) {
            System.out.println(e.getMessage());
        }
        Object viaObject = bs.get();
        System.out.println(viaObject);
        List<String> strings = (List<String>) (List<?>) listOf(1, 2);
        System.out.println(strings.size());
        try {
            for (String each : strings) {
                System.out.println(each);
            }
        } catch (ClassCastException e) {
            System.out.println("pollution detected");
        }
        Comparable<Version> cmp = new Version(1);
        System.out.println(cmp.compareTo(new Version(3)));
        Map<String, List<Integer>> multi = new HashMap<>();
        multi.computeIfAbsent("k", k -> new ArrayList<>()).add(5);
        multi.computeIfAbsent("k", k -> new ArrayList<>()).add(6);
        int firstOfK = multi.get("k").get(0);
        System.out.println(firstOfK + " " + multi);
    }
}
