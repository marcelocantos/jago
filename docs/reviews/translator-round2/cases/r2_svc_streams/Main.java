package cases.r2_svc_streams;

import java.util.List;
import java.util.Map;
import java.util.TreeMap;
import java.util.stream.Collectors;

/** groupingBy, partitioningBy, flatMap, stable sorted, limit and skip. */
public class Main {
    record Row(String city, int k, int seq) {}

    public static void main(String[] args) {
        List<Row> rows = List.of(
                new Row("a", 1, 0),
                new Row("b", 2, 1),
                new Row("a", 1, 2),
                new Row("b", 1, 3));
        Map<String, List<Row>> g = rows.stream().collect(Collectors.groupingBy(
                Row::city, TreeMap::new, Collectors.toList()));
        System.out.println("groups " + g.keySet() + " " + g.get("a").size() + " " + g.get("b").size());
        Map<Boolean, Long> p = rows.stream().collect(Collectors.partitioningBy(
                r -> r.k() > 1, Collectors.counting()));
        System.out.println("part " + p.get(true) + " " + p.get(false));
        List<Integer> flat = rows.stream()
                .map(r -> List.of(r.k(), r.seq()))
                .flatMap(List::stream)
                .toList();
        System.out.println("flat " + flat);
        List<Integer> stable = rows.stream()
                .sorted((x, y) -> Integer.compare(x.k(), y.k()))
                .map(Row::seq)
                .toList();
        System.out.println("stable " + stable);
        System.out.println("win " + List.of(1, 2, 3, 4, 5).stream().skip(1).limit(2).toList());
        System.out.println("sum " + List.of(1, 2, 3, 4).stream().filter(n -> n % 2 == 0).mapToInt(n -> n).sum());
    }
}
