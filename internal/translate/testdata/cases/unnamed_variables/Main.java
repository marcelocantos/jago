package cases.unnamed_variables;

import java.util.ArrayList;
import java.util.List;
import java.util.Map;
import java.util.TreeMap;
import java.util.function.BiFunction;
import java.util.function.BinaryOperator;
import java.util.function.Function;
import java.util.function.Supplier;
import java.util.function.IntBinaryOperator;
import java.util.stream.Collectors;

// Unnamed variables (JEP 456, Java 22): `_` as a lambda parameter, a
// local variable, an enhanced-for variable, a catch parameter and a
// try-with-resources variable. javac keeps each declaration and gives
// it no name; the initialiser still runs, the resource is still closed.
public class Main {
    static final List<String> log = new ArrayList<>();

    static int sideEffect(String what, int v) {
        log.add("side:" + what);
        return v;
    }

    static class Res implements AutoCloseable {
        final String name;

        Res(String name) {
            this.name = name;
            log.add("open:" + name);
        }

        @Override
        public void close() {
            log.add("close:" + name);
        }
    }

    static Res open(String name) {
        return new Res(name);
    }

    static class Counter {
        int n;
        // a lambda field initialiser with an unnamed second parameter,
        // as the pilot's RowMapper fields are
        final BiFunction<String, Integer, String> mapper = (s, _) -> s + "!";
        final BiFunction<String, Integer, String> second = (_, i) -> "#" + i;
        final BinaryOperator<Integer> ignoreBoth = (_, _) -> 42;
    }

    static void flush(String title) {
        System.out.println(title + ": " + log);
        log.clear();
    }

    public static void main(String[] args) {
        // lambda parameters: one, several, mixed with named ones
        Function<String, Integer> one = _ -> 7;
        BiFunction<String, String, String> firstOnly = (a, _) -> a;
        BiFunction<String, String, String> secondOnly = (_, b) -> b;
        BinaryOperator<Integer> both = (_, _) -> 99;
        IntBinaryOperator three = (a, _) -> a * 2;
        Supplier<Integer> none = () -> 5;
        System.out.println(one.apply("x") + " " + firstOnly.apply("a", "b") + " " + secondOnly.apply("a", "b") + " " + both.apply(1, 2) + " " + three.applyAsInt(21, 0) + " " + none.get());
        Counter c = new Counter();
        System.out.println(c.mapper.apply("hi", 3) + " " + c.second.apply("hi", 3) + " " + c.ignoreBoth.apply(1, 2));

        // unnamed lambda parameters with explicit types
        BiFunction<Integer, String, Integer> typed = (Integer a, String _) -> a + 1;
        System.out.println(typed.apply(4, "ignored"));

        // a lambda with a block body and an unnamed parameter
        Function<Integer, String> block = _ -> {
            log.add("in lambda");
            return "block";
        };
        System.out.println(block.apply(1));
        flush("lambda block");

        // streams: a collector with an unnamed merge parameter
        Map<String, Integer> merged = List.of("a", "bb", "a", "ccc", "bb").stream()
            .collect(Collectors.toMap(s -> s, s -> 1, (x, _) -> x + 1, TreeMap::new));
        System.out.println(merged);

        // an unnamed local: the initialiser still runs, once
        var _ = sideEffect("local", 1);
        int _ = sideEffect("typed local", 2);
        var _ = sideEffect("third", 3);
        flush("locals");

        // an unnamed local inside nested scopes and a loop
        for (int i = 0; i < 3; i++) {
            var _ = sideEffect("loop" + i, i);
            if (i == 1) {
                var _ = sideEffect("inner", i);
            }
        }
        flush("scopes");

        // enhanced for over an array, a list, a map's entries
        int count = 0;
        for (var _ : new int[] {10, 20, 30}) {
            count++;
        }
        for (String _ : List.of("a", "b")) {
            count += 10;
        }
        for (var _ : Map.of("k", 1).entrySet()) {
            count += 100;
        }
        for (var _ : new ArrayList<String>()) {
            count += 1000;
        }
        System.out.println("count=" + count);

        // nested enhanced for with two unnamed variables
        int pairs = 0;
        for (var _ : List.of(1, 2, 3)) {
            for (var _ : List.of("x", "y")) {
                pairs++;
            }
        }
        System.out.println("pairs=" + pairs);

        // catch parameters
        try {
            throw new IllegalStateException("boom");
        } catch (IllegalStateException _) {
            System.out.println("caught ISE");
        }
        try {
            Integer.parseInt("zz");
        } catch (NumberFormatException | NullPointerException _) {
            System.out.println("caught multi");
        } finally {
            System.out.println("finally");
        }
        try {
            try {
                throw new RuntimeException("inner");
            } catch (RuntimeException _) {
                throw new IllegalArgumentException("outer");
            }
        } catch (IllegalArgumentException e) {
            System.out.println("rethrown " + e.getMessage());
        }

        // try-with-resources: the resource is still closed
        try (var _ = open("r1")) {
            log.add("body1");
        }
        flush("twr one");
        try (var _ = open("a"); var _ = open("b"); Res named = open("c")) {
            log.add("body2 " + named.name);
        }
        flush("twr three");
        try (var _ = open("x")) {
            throw new RuntimeException("fail");
        } catch (RuntimeException e) {
            log.add("caught " + e.getMessage());
        }
        flush("twr throw");
        try (Res _ = open("typed")) {
            log.add("typed body");
        }
        flush("twr typed");

        // a switch rule that ignores its binding with a plain type
        Object o = 3;
        String kind = switch (o) {
            case Integer _ -> "integer";
            case String _ -> "string";
            default -> "other";
        };
        System.out.println(kind);
        Object s = "s";
        System.out.println(switch (s) {
            case Integer _ -> "integer";
            case String _ -> "string";
            default -> "other";
        });
        Object d = 2.5;
        switch (d) {
            case Integer _, Long _ -> System.out.println("whole");
            case Double _ -> System.out.println("double");
            default -> System.out.println("other");
        }
        System.out.println(o instanceof Integer _);
        System.out.println(s instanceof Integer _);
    }
}
