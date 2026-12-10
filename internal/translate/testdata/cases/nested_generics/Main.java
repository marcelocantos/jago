package cases.nested_generics;

import java.util.ArrayList;
import java.util.Collections;
import java.util.HashMap;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.Set;
import java.util.TreeMap;
import java.util.TreeSet;
import java.util.function.Function;
import java.util.stream.Collectors;

public class Main {
    record Employee(String name, String dept, String city, int salary, List<String> skills) {
    }

    static <K, V extends Comparable<V>> Optional<K> argMax(Map<K, V> map) {
        K best = null;
        V bestV = null;
        for (Map.Entry<K, V> e : map.entrySet()) {
            if (bestV == null || e.getValue().compareTo(bestV) > 0) {
                best = e.getKey();
                bestV = e.getValue();
            }
        }
        return Optional.ofNullable(best);
    }

    static <T, K> Map<K, List<T>> groupBy(List<T> items, Function<? super T, ? extends K> key) {
        Map<K, List<T>> out = new LinkedHashMap<>();
        for (T t : items) {
            out.computeIfAbsent(key.apply(t), k -> new ArrayList<>()).add(t);
        }
        return out;
    }

    static <A, B> Map<B, Set<A>> invert(Map<A, ? extends Iterable<B>> map) {
        Map<B, Set<A>> out = new TreeMap<>();
        for (Map.Entry<A, ? extends Iterable<B>> e : map.entrySet()) {
            for (B b : e.getValue()) {
                out.computeIfAbsent(b, k -> new TreeSet<>()).add(e.getKey());
            }
        }
        return out;
    }

    public static void main(String[] args) {
        List<Employee> staff = List.of(
                new Employee("ann", "eng", "oslo", 120, List.of("go", "java")),
                new Employee("bob", "eng", "rome", 100, List.of("java")),
                new Employee("cid", "ops", "oslo", 90, List.of("bash", "go")),
                new Employee("dee", "eng", "oslo", 130, List.of("rust", "go", "java")),
                new Employee("eve", "ops", "lima", 95, List.of()));
        Map<String, Map<String, List<String>>> byDeptCity = new TreeMap<>();
        for (Employee e : staff) {
            byDeptCity.computeIfAbsent(e.dept(), d -> new TreeMap<>()).computeIfAbsent(e.city(), c -> new ArrayList<>()).add(e.name());
        }
        Map<String, Integer> payroll = new HashMap<>();
        Map<String, List<Integer>> salaries = new TreeMap<>();
        Map<String, List<String>> skillsOf = new LinkedHashMap<>();
        for (Employee e : staff) {
            payroll.merge(e.dept(), e.salary(), Integer::sum);
            salaries.computeIfAbsent(e.city(), c -> new ArrayList<>()).add(e.salary());
            skillsOf.put(e.name(), e.skills());
        }
        System.out.println(byDeptCity + " " + new TreeMap<>(payroll) + " " + salaries + " " + argMax(payroll).orElse("?") + " " + argMax(new HashMap<String, Integer>()).isPresent() + " " + invert(skillsOf));
        Map<String, List<Employee>> grouped = groupBy(staff, Employee::dept);
        Map<Boolean, List<String>> rich = staff.stream().collect(Collectors.partitioningBy(e -> e.salary() >= 100, Collectors.mapping(Employee::name, Collectors.toList())));
        Map<String, Map<String, Long>> counts = staff.stream().collect(Collectors.groupingBy(Employee::dept, TreeMap::new, Collectors.groupingBy(Employee::city, TreeMap::new, Collectors.counting())));
        Map<String, Optional<Employee>> topPaid = staff.stream().collect(Collectors.groupingBy(Employee::dept, TreeMap::new, Collectors.maxBy((x, y) -> Integer.compare(x.salary(), y.salary()))));
        List<Map.Entry<String, Integer>> entries = new ArrayList<>(payroll.entrySet());
        entries.sort(Map.Entry.<String, Integer>comparingByValue().reversed());
        System.out.println(grouped.keySet() + " " + grouped.get("ops").size() + " " + rich + " " + counts + " " + topPaid.get("eng").map(Employee::name).orElse("") + topPaid.get("ops").get().salary() + " " + entries + " " + entries.get(0).getKey());
        List<List<List<Integer>>> cube = new ArrayList<>();
        for (int i = 0; i < 2; i++) {
            List<List<Integer>> plane = new ArrayList<>();
            for (int j = 0; j < 2; j++) {
                List<Integer> row = new ArrayList<>();
                for (int k = 0; k < 3; k++) {
                    row.add(i * 100 + j * 10 + k);
                }
                plane.add(row);
            }
            cube.add(plane);
        }
        int total = 0;
        for (List<List<Integer>> plane : cube) {
            for (List<Integer> row : plane) {
                for (int v : row) {
                    total += v;
                }
            }
        }
        Map<String, Map<Integer, List<Map<String, Object>>>> deep = new TreeMap<>();
        Map<String, Object> leaf = new TreeMap<>();
        leaf.put("n", 1);
        leaf.put("tags", List.of("a", "b"));
        leaf.put("nested", Map.of("k", List.of(1, 2)));
        deep.computeIfAbsent("root", r -> new TreeMap<>()).computeIfAbsent(7, n -> new ArrayList<>()).add(leaf);
        Object tags = deep.get("root").get(7).get(0).get("tags");
        @SuppressWarnings("unchecked")
        List<String> typed = (List<String>) tags;
        @SuppressWarnings("unchecked")
        Map<String, List<Integer>> inner = (Map<String, List<Integer>>) deep.get("root").get(7).get(0).get("nested");
        System.out.println(cube + " " + total + " " + cube.get(1).get(0).get(2) + " " + deep + " " + typed.get(1).toUpperCase() + " " + (inner.get("k").get(1) + 1) + " " + Collections.unmodifiableMap(deep).get("root").size() + " " + cube.stream().flatMap(List::stream).flatMap(List::stream).mapToInt(Integer::intValue).max().getAsInt());
    }
}
