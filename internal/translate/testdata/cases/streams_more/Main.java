package cases.streams_more;

import java.util.ArrayList;
import java.util.Arrays;
import java.util.Comparator;
import java.util.IntSummaryStatistics;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.Set;
import java.util.TreeMap;
import java.util.function.Function;
import java.util.stream.Collectors;
import java.util.stream.IntStream;
import java.util.stream.Stream;

public class Main {
    record Person(String name, String city, int age) {
    }

    public static void main(String[] args) {
        List<Person> people = List.of(new Person("Ann", "Oslo", 31), new Person("Bob", "Rome", 25), new Person("Cid", "Oslo", 44), new Person("Dee", "Lima", 25), new Person("Eve", "Rome", 38), new Person("Fay", "Oslo", 19));
        Map<String, Long> counted = people.stream().collect(Collectors.groupingBy(Person::city, TreeMap::new, Collectors.counting()));
        System.out.println(counted);
        Map<String, String> joined = people.stream().collect(Collectors.groupingBy(Person::city, TreeMap::new, Collectors.mapping(Person::name, Collectors.joining("+", "[", "]"))));
        System.out.println(joined);
        System.out.println(people.stream().collect(Collectors.groupingBy(Person::age, TreeMap::new, Collectors.toList())).keySet());
        System.out.println(people.stream().collect(Collectors.partitioningBy(p -> p.age() >= 30, Collectors.mapping(Person::name, Collectors.toList()))));
        Map<String, Integer> summed = people.stream().collect(Collectors.toMap(Person::city, Person::age, Integer::sum, LinkedHashMap::new));
        System.out.println(summed);
        System.out.println(new TreeMap<>(people.stream().collect(Collectors.groupingBy(Person::city, Collectors.summingInt(Person::age)))) + " " + new TreeMap<>(people.stream().collect(Collectors.groupingBy(Person::city, Collectors.averagingInt(Person::age)))));
        System.out.println(people.stream().sorted(Comparator.comparing(Person::age).thenComparing(Person::name, Comparator.reverseOrder())).map(Person::name).collect(Collectors.toList()) + " " + people.stream().max(Comparator.comparingInt(Person::age)).map(Person::name).orElse("?") + " " + people.stream().min(Comparator.comparing(Person::name)).get().name() + " " + people.stream().mapToInt(Person::age).sum() + " " + people.stream().mapToInt(Person::age).average().getAsDouble() + " " + people.stream().mapToInt(Person::age).max().getAsInt());
        IntSummaryStatistics stats = people.stream().mapToInt(Person::age).summaryStatistics();
        System.out.println(stats.getMin() + " " + stats.getMax() + " " + stats.getSum() + " " + stats.getCount() + " " + stats.getAverage() + " " + stats);
        try {
            people.stream().collect(Collectors.toMap(Person::city, Person::name));
        } catch (IllegalStateException e) {
            System.out.println(e.getMessage());
        }

        List<List<Integer>> nested = List.of(List.of(1, 2), List.of(), List.of(3), List.of(4, 5, 6));
        System.out.println(nested.stream().flatMap(List::stream).map(x -> x * x).collect(Collectors.toList()) + " " + nested.stream().mapToInt(List::size).boxed().collect(Collectors.toList()) + " " + nested.stream().flatMap(l -> l.stream().limit(1)).reduce(0, Integer::sum) + " " + Stream.of("b", "a", "c", "a", "b").distinct().sorted().collect(Collectors.joining()) + " " + Stream.of(5, 3, 8, 1).sorted(Comparator.reverseOrder()).skip(1).limit(2).collect(Collectors.toList()) + " " + Stream.iterate(1, x -> x * 2).limit(10).reduce(Integer::sum).get() + " " + Stream.iterate(1, x -> x < 50, x -> x * 3).collect(Collectors.toList()) + " " + Stream.of(1, 2, 3, 4, 5, 1).takeWhile(x -> x < 4).collect(Collectors.toList()) + Stream.of(1, 2, 3, 4, 5, 1).dropWhile(x -> x < 4).collect(Collectors.toList()));
        List<String> order = new ArrayList<>();
        List<Integer> lazy = Stream.of(1, 2, 3, 4, 5, 6).peek(x -> order.add("p" + x)).filter(x -> x % 2 == 0).peek(x -> order.add("f" + x)).map(x -> x * 10).limit(2).collect(Collectors.toList());
        System.out.println(lazy + " " + order + " " + Stream.of(1, 2, 3).anyMatch(x -> x > 2) + Stream.of(1, 2, 3).allMatch(x -> x > 2) + Stream.of(1, 2, 3).noneMatch(x -> x > 5) + Stream.empty().allMatch(x -> false) + " " + Stream.of("x").findAny().isPresent() + Stream.empty().findFirst().isPresent() + " " + Stream.of(1, 2, 3, 4).count() + " " + Stream.of("a", "bb", "ccc").collect(Collectors.toMap(Function.identity(), String::length)).get("bb"));
        System.out.println(IntStream.range(0, 5).boxed().collect(Collectors.toList()) + " " + IntStream.rangeClosed(1, 5).map(x -> x * x).filter(x -> x % 2 == 1).sum() + " " + IntStream.of(3, 1, 2).sorted().mapToObj(Integer::toString).collect(Collectors.joining(",")) + " " + IntStream.range(0, 0).max().isPresent() + " " + IntStream.rangeClosed(1, 5).reduce(1, (a, b) -> a * b) + " " + IntStream.range(0, 10).skip(3).limit(4).mapToLong(x -> (long) x << 33).sum() + " " + IntStream.range(0, 4).mapToDouble(x -> x / 2.0).sum() + " " + Arrays.stream(new int[] {4, 2, 9}).min().getAsInt() + " " + Arrays.stream(new String[] {"q", "r"}).map(String::toUpperCase).toList() + " " + IntStream.iterate(1, x -> x * 2).limit(5).boxed().collect(Collectors.toList()) + " " + "hello".chars().distinct().count() + " " + IntStream.range(0, 5).anyMatch(x -> x == 4) + " " + IntStream.rangeClosed(1, 4).asLongStream().sum());
        Optional<String> first = people.stream().map(Person::name).filter(n -> n.startsWith("Z")).findFirst();
        Set<Integer> ages = people.stream().map(Person::age).collect(Collectors.toCollection(java.util.TreeSet::new));
        System.out.println(first.isPresent() + " " + first.orElse("none") + " " + first.map(String::length).orElseGet(() -> -1) + " " + first.or(() -> Optional.of("alt")).get() + " " + ages + " " + people.stream().map(Person::city).collect(Collectors.toSet()).size() + " " + people.stream().map(Person::name).collect(Collectors.collectingAndThen(Collectors.toList(), List::size)) + " " + people.stream().collect(Collectors.summarizingInt(Person::age)).getMax() + " " + people.stream().map(Person::age).reduce(0, (a, b) -> a + b, Integer::sum) + " " + Stream.of("a", "b").collect(Collectors.toUnmodifiableList()).size() + " " + Stream.concat(Stream.of(1), Stream.of(2, 3)).map(String::valueOf).collect(Collectors.joining("|")) + " " + Stream.of(1, 2, 3, 4).filter(x -> x > 9).mapToInt(x -> x).max().orElse(-1) + " " + Stream.generate(() -> "z").limit(3).collect(Collectors.joining()));
        Map<Boolean, Long> parts = IntStream.rangeClosed(1, 10).boxed().collect(Collectors.partitioningBy(x -> x % 3 == 0, Collectors.counting()));
        Object[] arr = Stream.of(3, 1, 2).sorted().toArray();
        Integer[] typed = Stream.of(3, 1, 2).toArray(Integer[]::new);
        int[] ints = Stream.of("a", "bbb").mapToInt(String::length).toArray();
        System.out.println(parts + " " + Arrays.toString(arr) + Arrays.toString(typed) + Arrays.toString(ints) + " " + Stream.of(1.5, 2.5).mapToDouble(Double::doubleValue).sum() + " " + Stream.of(10, 20).mapToLong(Integer::longValue).max().getAsLong() + " " + List.of(1, 2, 3).stream().map(x -> x + 1).toList());
        try {
            Stream<Integer> once = Stream.of(1, 2);
            once.count();
            once.count();
        } catch (IllegalStateException e) {
            System.out.println(e.getMessage());
        }
        try {
            Stream.of(1, 2).toList().add(3);
        } catch (UnsupportedOperationException e) {
            System.out.println("toList is unmodifiable");
        }
    }
}
