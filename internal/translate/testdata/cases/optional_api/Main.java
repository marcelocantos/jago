package cases.optional_api;

import java.util.ArrayList;
import java.util.List;
import java.util.NoSuchElementException;
import java.util.Optional;
import java.util.OptionalDouble;
import java.util.OptionalInt;
import java.util.stream.Collectors;

public class Main {
    record User(String name, Optional<String> email, Integer age) {
    }

    static Optional<User> find(List<User> users, String name) {
        return users.stream().filter(u -> u.name().equals(name)).findFirst();
    }

    static Optional<Integer> parse(String s) {
        try {
            return Optional.of(Integer.parseInt(s));
        } catch (NumberFormatException e) {
            return Optional.empty();
        }
    }

    public static void main(String[] args) {
        List<User> users = List.of(new User("ann", Optional.of("ann@x.org"), 30), new User("bob", Optional.empty(), null));
        Optional<String> some = Optional.of("value");
        Optional<String> none = Optional.empty();
        Optional<String> nullable = Optional.ofNullable(null);
        System.out.println(some + " " + none + " " + nullable + " " + some.isPresent() + none.isPresent() + some.isEmpty() + none.isEmpty() + " " + some.get() + " " + none.orElse("dflt") + " " + none.orElseGet(() -> "lazy") + " " + some.orElse(null) + " " + none.orElse(null) + " " + some.equals(Optional.of("value")) + none.equals(Optional.empty()) + some.equals(none) + some.equals("value") + " " + (some.hashCode() == "value".hashCode()) + " " + none.hashCode() + " " + Optional.of(5).get() + " " + Optional.of(List.of(1)));
        System.out.println(some.map(String::length) + " " + none.map(String::length) + " " + some.map(s -> (String) null) + " " + some.filter(s -> s.startsWith("v")) + some.filter(s -> s.isEmpty()) + " " + some.flatMap(s -> Optional.of(s + "!")) + none.flatMap(s -> Optional.of(s + "!")) + some.flatMap(s -> Optional.empty()) + " " + some.or(() -> Optional.of("alt")) + none.or(() -> Optional.of("alt")) + " " + some.stream().count() + none.stream().count() + " " + some.map(String::toUpperCase).filter(s -> s.length() > 3).orElse("short") + " " + Optional.ofNullable((String) null).map(String::trim).orElse("was null"));
        List<String> log = new ArrayList<>();
        some.ifPresent(v -> log.add("present " + v));
        none.ifPresent(v -> log.add("never"));
        some.ifPresentOrElse(v -> log.add("p:" + v), () -> log.add("absent"));
        none.ifPresentOrElse(v -> log.add("p:" + v), () -> log.add("absent"));
        System.out.println(log);
        for (String op : new String[] {"get", "orElseThrow", "custom", "ofNull", "mapNullFn"}) {
            try {
                switch (op) {
                    case "get" -> none.get();
                    case "orElseThrow" -> none.orElseThrow();
                    case "custom" -> none.orElseThrow(() -> new IllegalStateException("missing value"));
                    case "ofNull" -> Optional.of(null);
                    default -> some.map(null);
                }
            } catch (NoSuchElementException | IllegalStateException | NullPointerException e) {
                System.out.println(op + ": " + e.getClass().getSimpleName() + ": " + e.getMessage());
            }
        }
        System.out.println(find(users, "ann").flatMap(User::email).map(e -> e.substring(e.indexOf('@') + 1)).orElse("no email") + " " + find(users, "bob").flatMap(User::email).orElse("no email") + " " + find(users, "zed").map(User::name).orElse("no user") + " " + find(users, "bob").map(User::age).orElse(-1) + " " + find(users, "ann").map(User::age).filter(a -> a >= 18).isPresent() + " " + users.stream().map(User::email).flatMap(Optional::stream).collect(Collectors.toList()) + " " + users.stream().map(User::email).filter(Optional::isPresent).count() + " " + parse("12").map(x -> x * 2).orElse(0) + parse("x").map(x -> x * 2).orElse(0) + " " + parse("7").flatMap(a -> parse("8").map(b -> a * b)).get());
        OptionalInt oi = OptionalInt.of(5);
        OptionalInt emptyInt = OptionalInt.empty();
        OptionalDouble od = OptionalDouble.of(2.5);
        System.out.println(oi + " " + emptyInt + " " + od + " " + oi.getAsInt() + " " + emptyInt.orElse(-1) + " " + oi.isPresent() + emptyInt.isPresent() + " " + od.getAsDouble() + " " + OptionalDouble.empty().orElse(Double.NaN) + " " + oi.equals(OptionalInt.of(5)) + " " + emptyInt.orElseGet(() -> 9) + " " + java.util.OptionalLong.of(7L).getAsLong() + " " + java.util.stream.IntStream.empty().max() + " " + java.util.stream.IntStream.of(3, 9).max());
        try {
            emptyInt.getAsInt();
        } catch (NoSuchElementException e) {
            System.out.println(e.getMessage());
        }
    }
}
