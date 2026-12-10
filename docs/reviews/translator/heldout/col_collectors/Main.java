package cases.col_collectors;

import java.util.*;
import java.util.stream.*;

public class Main {
    record Item(String cat, String name, int price) {}

    public static void main(String[] args) {
        List<Item> items = List.of(
            new Item("fruit", "apple", 10),
            new Item("veg", "carrot", 5),
            new Item("fruit", "banana", 7),
            new Item("veg", "pea", 3),
            new Item("fruit", "cherry", 12)
        );

        // groupingBy 1-arg, 2-arg, 3-arg
        Map<String, List<Item>> g1 = items.stream().collect(Collectors.groupingBy(Item::cat));
        System.out.println("g1 keys=" + new TreeSet<>(g1.keySet()) + " fruit=" + g1.get("fruit").size());

        Map<String, Long> g2 = items.stream().collect(Collectors.groupingBy(Item::cat, Collectors.counting()));
        System.out.println("g2=" + new TreeMap<>(g2));

        LinkedHashMap<String, Integer> g3 = items.stream().collect(
            Collectors.groupingBy(Item::cat, LinkedHashMap::new, Collectors.summingInt(Item::price)));
        System.out.println("g3=" + g3);

        Map<String, List<String>> g4 = items.stream().collect(
            Collectors.groupingBy(Item::cat, LinkedHashMap::new, Collectors.mapping(Item::name, Collectors.toList())));
        System.out.println("g4=" + g4);

        // partitioningBy
        Map<Boolean, List<String>> part = items.stream().collect(
            Collectors.partitioningBy(i -> i.price() >= 7, Collectors.mapping(Item::name, Collectors.toList())));
        System.out.println("part=" + part);

        // joining
        System.out.println("join0=" + items.stream().map(Item::name).collect(Collectors.joining()));
        System.out.println("join1=" + items.stream().map(Item::name).collect(Collectors.joining(",")));
        System.out.println("join3=" + items.stream().map(Item::name).collect(Collectors.joining(", ", "[", "]")));

        // summarizingInt
        IntSummaryStatistics stats = items.stream().collect(Collectors.summarizingInt(Item::price));
        System.out.println("stats: cnt=" + stats.getCount() + " sum=" + stats.getSum() + " min=" + stats.getMin() + " max=" + stats.getMax() + " avg=" + stats.getAverage());

        // toMap: duplicate key exception message, merge function, null value NPE
        try {
            items.stream().collect(Collectors.toMap(Item::cat, Item::name));
        } catch (IllegalStateException e) {
            System.out.println("toMap dup: " + e.getClass().getSimpleName() + ": " + e.getMessage());
        }
        Map<String, String> merged = items.stream().collect(
            Collectors.toMap(Item::cat, Item::name, (a, b) -> a + "+" + b, LinkedHashMap::new));
        System.out.println("toMap merged=" + merged);
        try {
            Stream.of("a").collect(Collectors.toMap(s -> s, s -> null));
        } catch (NullPointerException e) {
            System.out.println("toMap null val: " + e.getClass().getSimpleName());
        }

        // collectingAndThen
        int cnt = items.stream().collect(Collectors.collectingAndThen(Collectors.toList(), List::size));
        System.out.println("collectingAndThen=" + cnt);
    }
}
