package cases.col_streams_ops;

import java.util.*;
import java.util.stream.*;

public class Main {
    record Rec(int k, String id) {}

    public static void main(String[] args) {
        // Laziness & short-circuit side-effect ordering
        List<String> trace = new ArrayList<>();
        Optional<Integer> first = Stream.of(1, 2, 3, 4, 5)
            .peek(x -> trace.add("p1:" + x))
            .filter(x -> { trace.add("f:" + x); return x % 2 == 0; })
            .map(x -> { trace.add("m:" + x); return x * 10; })
            .findFirst();
        System.out.println("lazy findFirst=" + first + " trace=" + trace);

        trace.clear();
        boolean any = Stream.of(1, 2, 3, 4).peek(x -> trace.add("a:" + x)).anyMatch(x -> x == 2);
        System.out.println("anyMatch=" + any + " trace=" + trace);

        // sorted stability
        List<Rec> recs = List.of(new Rec(2, "a"), new Rec(1, "b"), new Rec(2, "c"), new Rec(1, "d"), new Rec(2, "e"));
        List<String> sortedIds = recs.stream().sorted(Comparator.comparingInt(Rec::k)).map(Rec::id).collect(Collectors.toList());
        System.out.println("stableSort=" + sortedIds);

        // flatMap, distinct (encounter order), skip, limit
        List<String> flat = List.of("a b", "b c", "a d").stream()
            .flatMap(s -> Arrays.stream(s.split(" ")))
            .distinct()
            .skip(1)
            .limit(2)
            .collect(Collectors.toList());
        System.out.println("flatDistinct=" + flat);

        // reduce 1-arg, 2-arg, 3-arg
        System.out.println("red1=" + Stream.of(1, 2, 3, 4).reduce(Integer::sum) + " empty=" + Stream.<Integer>empty().reduce(Integer::sum));
        System.out.println("red2=" + Stream.of(1, 2, 3, 4).reduce(10, Integer::sum));
        System.out.println("red3=" + Stream.of("a", "bb", "ccc").reduce(0, (acc, s) -> acc + s.length(), Integer::sum));

        // IntStream.range, rangeClosed, boxed, mapToInt, takeWhile, dropWhile
        System.out.println("range=" + IntStream.range(1, 5).boxed().collect(Collectors.toList()));
        System.out.println("rangeClosed=" + IntStream.rangeClosed(1, 5).sum());
        System.out.println("takeWhile=" + Stream.of(2, 4, 6, 3, 8).takeWhile(x -> x % 2 == 0).collect(Collectors.toList()));
        System.out.println("dropWhile=" + Stream.of(2, 4, 6, 3, 8).dropWhile(x -> x % 2 == 0).collect(Collectors.toList()));
    }
}
