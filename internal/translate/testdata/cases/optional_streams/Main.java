package cases.optional_streams;

import java.util.ArrayList;
import java.util.Arrays;
import java.util.Comparator;
import java.util.List;
import java.util.Map;
import java.util.NoSuchElementException;
import java.util.Optional;
import java.util.Set;
import java.util.TreeMap;
import java.util.stream.Collectors;
import java.util.stream.IntStream;
import java.util.stream.Stream;

public class Main {
    record Person(String name, int age, String city) {
    }

    static Optional<String> find(List<String> items, String prefix) {
        for (String s : items) {
            if (s.startsWith(prefix)) {
                return Optional.of(s);
            }
        }
        return Optional.empty();
    }

    public static void main(String[] args) {
        List<String> items = List.of("apple", "avocado", "banana", "cherry");
        Optional<String> a = find(items, "av");
        Optional<String> none = find(items, "z");
        System.out.println(a + " " + none + " " + a.isPresent() + " " + none.isEmpty());
        System.out.println(a.get() + " " + none.orElse("fallback") + " " + none.orElseGet(() -> "supplied"));
        System.out.println(a.map(String::length) + " " + none.map(String::length) + " " + a.filter(s -> s.length() > 10));
        System.out.println(a.flatMap(s -> Optional.of(s.charAt(0))) + " " + a.equals(Optional.of("avocado")) + " " + (none == Optional.<String>empty()));
        a.ifPresent(s -> System.out.println("present " + s));
        none.ifPresentOrElse(s -> System.out.println("present"), () -> System.out.println("absent"));
        try {
            none.get();
        } catch (NoSuchElementException e) {
            System.out.println(e.getMessage());
        }
        try {
            none.orElseThrow(() -> new IllegalStateException("custom"));
        } catch (IllegalStateException e) {
            System.out.println(e.getMessage());
        }
        try {
            Optional.of(null);
        } catch (NullPointerException e) {
            System.out.println("of(null)");
        }
        System.out.println(Optional.ofNullable(null).isPresent() + " " + Optional.ofNullable("x").orElseThrow());

        List<Person> people = List.of(
            new Person("Ann", 34, "Oslo"), new Person("Bob", 25, "Rome"), new Person("Cy", 41, "Oslo"),
            new Person("Di", 25, "Lima"), new Person("Ed", 19, "Rome"), new Person("Flo", 60, "Oslo"));
        System.out.println(people.stream().map(Person::name).collect(Collectors.toList()));
        System.out.println(people.stream().filter(p -> p.age() > 30).map(Person::name).collect(Collectors.joining(", ", "[", "]")));
        System.out.println(people.stream().sorted(Comparator.comparingInt(Person::age).thenComparing(Person::name, Comparator.reverseOrder())).map(Person::name).toList());
        System.out.println(people.stream().mapToInt(Person::age).sum() + " " + people.stream().mapToInt(Person::age).average().getAsDouble() + " " + people.stream().mapToInt(Person::age).max().getAsInt());
        Map<String, List<String>> byCity = people.stream().collect(Collectors.groupingBy(Person::city, Collectors.mapping(Person::name, Collectors.toList())));
        System.out.println(byCity);
        Map<String, Long> counts = people.stream().collect(Collectors.groupingBy(Person::city, Collectors.counting()));
        System.out.println(counts);
        Map<String, Integer> ages = people.stream().collect(Collectors.toMap(Person::name, Person::age));
        System.out.println(ages);
        Map<Integer, String> byAge = people.stream().collect(Collectors.toMap(Person::age, Person::name, (x, y) -> x + "&" + y));
        System.out.println(byAge);
        Map<String, Double> avg = people.stream().collect(Collectors.groupingBy(Person::city, TreeMap::new, Collectors.averagingInt(Person::age)));
        System.out.println(avg);
        Map<Boolean, List<Integer>> parts = people.stream().map(Person::age).collect(Collectors.partitioningBy(n -> n >= 30));
        System.out.println(parts);
        Set<String> cities = people.stream().map(Person::city).collect(Collectors.toSet());
        System.out.println(cities);
        System.out.println(people.stream().map(Person::city).distinct().count() + " " + people.stream().anyMatch(p -> p.age() < 20) + " " + people.stream().allMatch(p -> p.age() < 60) + " " + people.stream().noneMatch(p -> p.city().isEmpty()));
        System.out.println(people.stream().min(Comparator.comparing(Person::age)).get().name() + " " + people.stream().max(Comparator.comparing(Person::name)).map(Person::name).orElse("?"));
        System.out.println(people.stream().map(Person::age).reduce(0, Integer::sum) + " " + people.stream().map(Person::name).reduce((x, y) -> x + y).get());
        System.out.println(people.stream().skip(1).limit(3).map(Person::name).findFirst().get() + " " + people.stream().filter(p -> p.age() > 100).findAny().isPresent());
        try {
            people.stream().collect(Collectors.toMap(Person::city, Person::name));
        } catch (IllegalStateException e) {
            System.out.println(e.getMessage());
        }
        List<String> trace = new ArrayList<>();
        List<Integer> out = Stream.of(5, 3, 8, 1)
            .peek(n -> trace.add("in" + n))
            .filter(n -> n > 2)
            .map(n -> {
                trace.add("map" + n);
                return n * 10;
            })
            .sorted()
            .peek(n -> trace.add("out" + n))
            .collect(Collectors.toList());
        System.out.println(out + " " + trace);
        List<String> lazy = new ArrayList<>();
        Stream<Integer> pending = Stream.of(1, 2, 3).peek(n -> lazy.add("seen" + n));
        System.out.println(lazy);
        System.out.println(pending.count() + " " + lazy);
        System.out.println(Stream.of(1, 2, 3).filter(n -> n > 1).peek(n -> lazy.add("f" + n)).count() + " " + lazy);
        System.out.println(IntStream.range(0, 5).boxed().collect(Collectors.toList()) + " " + IntStream.rangeClosed(1, 5).map(n -> n * n).sum() + " " + IntStream.of(3, 1, 2).sorted().boxed().toList());
        System.out.println(IntStream.range(0, 4).mapToObj(i -> "i" + i).collect(Collectors.joining("|")) + " " + Arrays.stream(new int[] {4, 5}).max().getAsInt() + " " + IntStream.empty().average());
        System.out.println(Stream.of("a,b", "c").flatMap(s -> Arrays.stream(s.split(","))).toList() + " " + Stream.iterate(1, n -> n * 2).limit(6).toList() + " " + Stream.concat(Stream.of(1), Stream.of(2)).toList());
        System.out.println(Stream.of(0.1, 0.2, 0.3).mapToDouble(Double::doubleValue).sum() + " " + Stream.of(0.1, 0.2, 0.3).collect(Collectors.summingDouble(d -> d)) + " " + (0.1 + 0.2 + 0.3));
        System.out.println(people.stream().collect(Collectors.summingInt(Person::age)) + " " + people.stream().collect(Collectors.averagingDouble(p -> p.age() * 1.5)) + " " + people.stream().map(Person::name).collect(Collectors.toCollection(java.util.TreeSet::new)));
        String[] names = people.stream().map(Person::name).toArray(String[]::new);
        System.out.println(names.length + names[5]);
        Stream<String> used = Stream.of("x");
        used.count();
        try {
            used.count();
        } catch (IllegalStateException e) {
            System.out.println(e.getMessage());
        }
        try {
            List<String> immutable = Stream.of("a").toList();
            immutable.add("b");
        } catch (UnsupportedOperationException e) {
            System.out.println("toList is immutable");
        }
    }
}
