package gen.streams;

import gen.common.Out;
import gen.common.Rng;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Comparator;
import java.util.List;
import java.util.Map;
import java.util.TreeMap;
import java.util.TreeSet;
import java.util.function.Supplier;
import java.util.stream.Collectors;
import java.util.stream.DoubleStream;
import java.util.stream.IntStream;
import java.util.stream.LongStream;
import java.util.stream.Stream;

/**
 * Streams and collectors: pipelines of random intermediate operations
 * over Integer and String sources (with nulls and duplicates), their
 * terminal operations and short-circuiting, the order peek observes,
 * reuse of a consumed stream, the primitive streams, and every
 * collector, including duplicate keys and null values.
 *
 * Arguments: seed, number of operations.
 */
public class Main {
    static Rng rng;

    static void r(String what, Supplier<Object> s) {
        Out.op(what);
        try {
            Out.val(s.get());
        } catch (Throwable t) {
            Out.ex(t);
        }
    }

    static List<Integer> ints(boolean nulls) {
        List<Integer> l = new ArrayList<>();
        int n = rng.between(0, 9);
        for (int i = 0; i < n; i++) {
            l.add(nulls && rng.chance(10) ? null : rng.between(-6, 9));
        }
        return l;
    }

    static List<String> strs() {
        String[] pool = {"a", "bb", "c", "dd", "a", "eee", "", "B", "cc", "f"};
        List<String> l = new ArrayList<>();
        int n = rng.between(0, 8);
        for (int i = 0; i < n; i++) {
            l.add(pool[rng.nextInt(pool.length)]);
        }
        return l;
    }

    /** A random pipeline of intermediate operations: {kind, value} pairs, described in d. */
    static int[][] pipelineSpec(StringBuilder d) {
        int n = rng.between(0, 4);
        int[][] spec = new int[n][];
        String[] names = {".filter(>", ".map(*", ".limit(", ".skip(", ".distinct(", ".sorted(", ".sorted(rev", ".peek(", ".takeWhile(<", ".dropWhile(<", ".flatMap(x,x+", ".map(abs"};
        for (int i = 0; i < n; i++) {
            int k = rng.nextInt(12);
            int v = rng.between(-2, 6);
            spec[i] = new int[] {k, v};
            d.append(names[k]);
            if (k <= 3 || (k >= 8 && k <= 10)) {
                d.append(v);
            }
            d.append(')');
        }
        return spec;
    }

    /** Builds the pipeline (inside the operation: limit(-1) throws here). */
    static Stream<Integer> pipeline(List<Integer> src, int[][] spec, List<String> seen) {
        Stream<Integer> s = src.stream();
        for (int[] op : spec) {
            int v = op[1];
            switch (op[0]) {
                case 0: s = s.filter(x -> x > v); break;
                case 1: s = s.map(x -> x * v); break;
                case 2: s = s.limit(v); break;
                case 3: s = s.skip(v); break;
                case 4: s = s.distinct(); break;
                case 5: s = s.sorted(); break;
                case 6: s = s.sorted(Comparator.reverseOrder()); break;
                case 7: s = s.peek(x -> seen.add("p" + x)); break;
                case 8: s = s.takeWhile(x -> x < v); break;
                case 9: s = s.dropWhile(x -> x < v); break;
                case 10: s = s.flatMap(x -> Stream.of(x, x + v)); break;
                default: s = s.map(x -> Math.abs(x)); break;
            }
        }
        return s;
    }

    static void opPipeline() {
        List<Integer> src = ints(false);
        StringBuilder d = new StringBuilder(src.toString());
        List<String> seen = new ArrayList<>();
        int[][] spec = pipelineSpec(d);
        int t = rng.nextInt(20);
        int v = rng.between(-2, 6);
        Supplier<Stream<Integer>> mk = () -> pipeline(src, spec, seen);
        switch (t) {
            case 0: r(d + ".toList()", () -> mk.get().toList() + " " + seen); break;
            case 1: r(d + ".count()", () -> mk.get().count() + " " + seen); break;
            case 2: r(d + ".findFirst()", () -> mk.get().findFirst() + " " + seen); break;
            case 3: r(d + ".findAny()", () -> mk.get().findAny() + " " + seen); break;
            case 4: r(d + ".anyMatch(>" + v + ")", () -> mk.get().anyMatch(x -> x > v) + " " + seen); break;
            case 5: r(d + ".allMatch(>" + v + ")", () -> mk.get().allMatch(x -> x > v) + " " + seen); break;
            case 6: r(d + ".noneMatch(>" + v + ")", () -> mk.get().noneMatch(x -> x > v) + " " + seen); break;
            case 7: r(d + ".reduce(+)", () -> mk.get().reduce(Integer::sum) + " " + seen); break;
            case 8: r(d + ".reduce(" + v + ", *)", () -> mk.get().reduce(v, (a, b) -> a * b) + " " + seen); break;
            case 9: r(d + ".reduce(\"\", concat, concat)", () -> mk.get().reduce("", (a, b) -> a + b, (a, b) -> a + b) + " " + seen); break;
            case 10: r(d + ".max/min", () -> {
                List<Integer> l = mk.get().toList();
                return l.stream().max(Comparator.naturalOrder()) + " " + l.stream().min(Comparator.naturalOrder()) + " " + seen;
            }); break;
            case 11: r(d + ".toArray()", () -> Arrays.toString(mk.get().toArray()) + " " + seen); break;
            case 12: r(d + ".toArray(Integer[]::new)", () -> Arrays.toString(mk.get().toArray(Integer[]::new)) + " " + seen); break;
            case 13: r(d + ".forEach", () -> {
                List<Integer> out = new ArrayList<>();
                mk.get().forEach(out::add);
                return out + " " + seen;
            }); break;
            case 14: r(d + ".forEachOrdered", () -> {
                List<Integer> out = new ArrayList<>();
                mk.get().forEachOrdered(out::add);
                return out + " " + seen;
            }); break;
            case 15: r(d + ".iterator()", () -> {
                List<Integer> out = new ArrayList<>();
                var it = mk.get().iterator();
                while (it.hasNext()) {
                    out.add(it.next());
                }
                return out + " " + seen;
            }); break;
            case 16: r(d + " used twice", () -> {
                Stream<Integer> once = mk.get();
                long c = once.count();
                return c + " " + once.count();
            }); break;
            case 17: r(d + ".mapToInt.sum/summaryStatistics", () -> mk.get().mapToInt(x -> x).summaryStatistics() + " " + seen); break;
            case 18: r(d + ".mapToLong/mapToDouble", () -> {
                List<Integer> l = mk.get().toList();
                return l.stream().mapToLong(x -> x * 10000000000L).sum() + " " + l.stream().mapToDouble(x -> x / 4.0).sum() + " " + seen;
            }); break;
            default: r(d + ".collect(toList())", () -> mk.get().collect(Collectors.toList()) + " " + seen);
        }
    }

    static void opCollectors() {
        List<String> src = strs();
        List<Integer> nums = ints(rng.chance(20));
        int t = rng.nextInt(30);
        switch (t) {
            case 0: r(src + " groupingBy(length)", () -> src.stream().collect(Collectors.groupingBy(String::length))); break;
            case 1: r(src + " groupingBy(length, counting)", () -> src.stream().collect(Collectors.groupingBy(String::length, Collectors.counting()))); break;
            case 2: r(src + " groupingBy(length, TreeMap, toSet)", () -> src.stream().collect(Collectors.groupingBy(String::length, TreeMap::new, Collectors.toCollection(TreeSet::new)))); break;
            case 3: r(src + " partitioningBy(len>1)", () -> src.stream().collect(Collectors.partitioningBy(s -> s.length() > 1))); break;
            case 4: r(src + " partitioningBy(len>1, joining)", () -> src.stream().collect(Collectors.partitioningBy(s -> s.length() > 1, Collectors.joining("+")))); break;
            case 5: r(src + " toMap(identity, length)", () -> src.stream().collect(Collectors.toMap(s -> s, String::length))); break;
            case 6: r(src + " toMap(merge)", () -> src.stream().collect(Collectors.toMap(s -> s, s -> 1, Integer::sum))); break;
            case 7: r(src + " toMap(merge, TreeMap)", () -> src.stream().collect(Collectors.toMap(s -> s, s -> 1, Integer::sum, TreeMap::new))); break;
            case 8: r(nums + " toMap(null values)", () -> nums.stream().collect(Collectors.toMap(x -> "k" + x, x -> x))); break;
            case 9: r(src + " joining", () -> src.stream().collect(Collectors.joining()) + "|" + src.stream().collect(Collectors.joining(", ")) + "|" + src.stream().collect(Collectors.joining(", ", "<", ">"))); break;
            case 10: r(src + " mapping/filtering/flatMapping", () -> src.stream().collect(Collectors.mapping(String::length, Collectors.toList())) + " " + src.stream().collect(Collectors.filtering(s -> !s.isEmpty(), Collectors.toList()))
                + " " + src.stream().collect(Collectors.flatMapping(s -> s.chars().boxed(), Collectors.toList()))); break;
            case 11: r(src + " collectingAndThen(size)", () -> src.stream().collect(Collectors.collectingAndThen(Collectors.toList(), List::size))); break;
            case 12: r(src + " maxBy/minBy", () -> src.stream().collect(Collectors.maxBy(Comparator.naturalOrder())) + " " + src.stream().collect(Collectors.minBy(Comparator.naturalOrder()))); break;
            case 13: r(nums + " averaging/summing", () -> nums.stream().collect(Collectors.averagingInt(x -> x)) + " " + nums.stream().collect(Collectors.averagingLong(x -> x)) + " " + nums.stream().collect(Collectors.averagingDouble(x -> x / 3.0))
                + " " + nums.stream().collect(Collectors.summingInt(x -> x)) + " " + nums.stream().collect(Collectors.summingLong(x -> x)) + " " + nums.stream().collect(Collectors.summingDouble(x -> x / 3.0))); break;
            case 14: r(nums + " summarizingInt", () -> nums.stream().collect(Collectors.summarizingInt(x -> x))); break;
            case 15: r(nums + " reducing", () -> nums.stream().collect(Collectors.reducing(0, Integer::sum)) + " " + nums.stream().collect(Collectors.reducing(Integer::max))); break;
            case 16: r(src + " toSet/toUnmodifiable", () -> {
                var set = src.stream().collect(Collectors.toSet());
                var ul = src.stream().collect(Collectors.toUnmodifiableList());
                var us = src.stream().collect(Collectors.toUnmodifiableSet());
                return new TreeSet<>(set) + " " + ul + " " + new TreeSet<>(us) + " " + us.size();
            }); break;
            case 17: r(src + " toUnmodifiableList add", () -> {
                List<String> ul = src.stream().collect(Collectors.toUnmodifiableList());
                ul.add("x");
                return ul;
            }); break;
            case 18: r(src + " toCollection(ArrayList)", () -> src.stream().collect(Collectors.toCollection(ArrayList::new))); break;
            case 19: r(nums + " counting", () -> nums.stream().collect(Collectors.counting())); break;
            case 20: r(src + " concat", () -> Stream.concat(src.stream(), Stream.of("z", "y")).toList()); break;
            case 21: r("Stream.of/ofNullable/empty", () -> Stream.of(1).toList() + " " + Stream.of(1, 2, 3).toList() + " " + Stream.ofNullable(null).toList() + " " + Stream.ofNullable("n").toList() + " " + Stream.empty().count()); break;
            case 22: {
                int lim = rng.between(0, 8);
                r("Stream.iterate/generate limit " + lim, () -> Stream.iterate(1, x -> x * 2).limit(lim).toList() + " " + Stream.iterate(1, x -> x < 50, x -> x * 3).toList() + " " + Stream.generate(() -> "g").limit(lim).toList());
                break;
            }
            case 23: r(src + " sorted(comparator)/distinct", () -> src.stream().sorted(Comparator.comparing(String::length)).toList() + " " + src.stream().distinct().toList() + " " + src.stream().sorted().toList()); break;
            case 24: r(nums + " sorted with nulls", () -> nums.stream().sorted().toList()); break;
            case 25: r(nums + " map to null then toList", () -> nums.stream().map(x -> x == null ? null : x + 1).toList()); break;
            case 26: r(src + " groupingBy(null key)", () -> src.stream().collect(Collectors.groupingBy(s -> s.isEmpty() ? null : s.length()))); break;
            case 27: r(src + " Collectors.toList().add", () -> {
                List<String> l = src.stream().collect(Collectors.toList());
                l.add("added");
                return l + " " + src.stream().toList().size();
            }); break;
            default: r(src + " toList().add", () -> {
                List<String> l = src.stream().toList();
                l.add("x");
                return l;
            });
        }
    }

    static void opPrimitive() {
        int a = rng.between(-3, 5), b = rng.between(-3, 8);
        int[] arr = new int[rng.between(0, 7)];
        for (int i = 0; i < arr.length; i++) {
            arr[i] = rng.between(-5, 9);
        }
        int t = rng.nextInt(16);
        switch (t) {
            case 0: r("IntStream.range(" + a + ", " + b + ")", () -> Arrays.toString(IntStream.range(a, b).toArray()) + " " + Arrays.toString(IntStream.rangeClosed(a, b).toArray()) + " " + IntStream.range(a, b).sum()); break;
            case 1: r("IntStream.of " + Arrays.toString(arr), () -> IntStream.of(arr).sum() + " " + IntStream.of(arr).max() + " " + IntStream.of(arr).min() + " " + IntStream.of(arr).average() + " " + IntStream.of(arr).count() + " " + IntStream.of(a).count()); break;
            case 2: r("IntStream ops " + Arrays.toString(arr), () -> Arrays.toString(IntStream.of(arr).filter(x -> x > 0).map(x -> x * 3).distinct().sorted().skip(1).limit(3).toArray())); break;
            case 3: r("IntStream match " + Arrays.toString(arr), () -> IntStream.of(arr).anyMatch(x -> x > 5) + " " + IntStream.of(arr).allMatch(x -> x > -5) + " " + IntStream.of(arr).noneMatch(x -> x == 0) + " " + IntStream.of(arr).findFirst()); break;
            case 4: r("IntStream boxed/mapToObj " + Arrays.toString(arr), () -> IntStream.of(arr).boxed().toList() + " " + IntStream.of(arr).mapToObj(x -> "i" + x).toList() + " " + IntStream.of(arr).asLongStream().sum() + " " + IntStream.of(arr).asDoubleStream().sum()); break;
            case 5: r("IntStream reduce/summary " + Arrays.toString(arr), () -> IntStream.of(arr).reduce(1, (x, y) -> x * y) + " " + IntStream.of(arr).summaryStatistics() + " " + IntStream.of(arr).mapToLong(x -> x).sum() + " " + IntStream.of(arr).mapToDouble(x -> x / 2.0).sum()); break;
            case 6: r("IntStream.iterate " + a, () -> Arrays.toString(IntStream.iterate(a, x -> x + 2).limit(Math.max(b, 0)).toArray()) + " " + IntStream.empty().sum()); break;
            case 7: r("IntStream.forEach " + Arrays.toString(arr), () -> {
                StringBuilder sb = new StringBuilder();
                IntStream.of(arr).forEach(x -> sb.append(x).append(';'));
                return sb.toString();
            }); break;
            case 8: {
                long[] la = new long[arr.length];
                for (int i = 0; i < arr.length; i++) {
                    la[i] = arr[i] * 3000000000L;
                }
                r("LongStream " + Arrays.toString(la), () -> LongStream.of(la).sum() + " " + LongStream.of(la).max() + " " + LongStream.of(la).min() + " " + LongStream.of(la).average() + " " + LongStream.of(la).count()
                    + " " + Arrays.toString(LongStream.of(la).filter(x -> x > 0).map(x -> x / 7).toArray()) + " " + LongStream.of(la).boxed().toList() + " " + LongStream.of(la).mapToObj(x -> "l" + x).toList()
                    + " " + LongStream.of(la).reduce(0, Long::sum) + " " + Arrays.toString(LongStream.range(a, b).toArray()) + " " + Arrays.toString(LongStream.rangeClosed(a, b).toArray()));
                break;
            }
            case 9: {
                double[] da = new double[arr.length];
                for (int i = 0; i < arr.length; i++) {
                    da[i] = arr[i] / 3.0;
                }
                r("DoubleStream " + Arrays.toString(da), () -> DoubleStream.of(da).sum() + " " + DoubleStream.of(da).max() + " " + DoubleStream.of(da).min() + " " + DoubleStream.of(da).average() + " " + DoubleStream.of(da).count()
                    + " " + Arrays.toString(DoubleStream.of(da).filter(x -> x > 0).map(x -> x * 2).toArray()) + " " + DoubleStream.of(da).boxed().toList() + " " + DoubleStream.of(da).mapToObj(x -> "d" + x).toList()
                    + " " + DoubleStream.of(da).reduce(0, Double::sum));
                break;
            }
            case 10: r("mapToInt " + Arrays.toString(arr), () -> Stream.of("a", "bb", "ccc").mapToInt(String::length).sum()); break;
            default: r("IntStream.range(" + a + ", " + b + ") toList", () -> IntStream.range(a, b).boxed().collect(Collectors.toList()));
        }
    }

    public static void main(String[] args) {
        long seed = Long.parseLong(args[0]);
        int ops = Integer.parseInt(args[1]);
        rng = new Rng(seed);
        for (int n = 0; n < ops; n++) {
            int k = rng.nextInt(100);
            if (k < 45) {
                opPipeline();
            } else if (k < 80) {
                opCollectors();
            } else {
                opPrimitive();
            }
        }
        Out.flush();
    }
}
