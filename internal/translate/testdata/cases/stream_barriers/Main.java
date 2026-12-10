package cases.stream_barriers;

import java.util.*;
import java.util.stream.*;

// Round 3, service_sorted: a sorted() is a barrier that takes every
// upstream element when the terminal operation starts, whatever the
// stages after it, including conversions to and from primitive streams.
public class Main {
    static int seen;
    static StringBuilder log = new StringBuilder();

    static void report(String what, Object result) {
        System.out.println(what + " -> " + result + " seen=" + seen + " log=" + log);
        seen = 0;
        log.setLength(0);
    }

    public static void main(String[] args) {
        report("mapToInt limit0 sum", Stream.of(3, 1, 2).peek(x -> seen++).sorted().mapToInt(x -> x).limit(0).sum());
        report("mapToLong sum", Stream.of(3, 1, 2).peek(x -> seen++).sorted().mapToLong(x -> x).sum());
        report("mapToDouble max", Stream.of(3, 1, 2).peek(x -> seen++).sorted().mapToDouble(x -> x).max());
        report("int sorted limit0", IntStream.of(5, 4, 3).map(x -> { seen++; return x; }).sorted().limit(0).sum());
        report("int sorted boxed limit0", IntStream.of(5, 4, 3).map(x -> { seen++; return x; }).sorted().boxed().limit(0).collect(Collectors.toList()));
        report("int sorted mapToObj findFirst", IntStream.of(5, 4, 3).map(x -> { seen++; return x; }).sorted().mapToObj(x -> "v" + x).findFirst());
        report("int sorted asDouble sum", IntStream.of(9, 8).map(x -> { seen++; return x; }).sorted().asDoubleStream().sum());
        report("sorted mapToInt anyMatch", Stream.of(3, 1, 2).peek(x -> log.append(x)).sorted().mapToInt(x -> x).anyMatch(x -> x == 1));
        report("sorted mapToInt map limit2", Stream.of(3, 1, 2).peek(x -> log.append('u').append(x)).sorted().mapToInt(x -> x).map(x -> { log.append('d').append(x); return x; }).limit(2).sum());
        report("sorted mapToInt iterator", Stream.of(3, 1, 2).peek(x -> seen++).sorted().mapToInt(x -> x).limit(0).toArray().length);
        report("sorted mapToInt count", Stream.of(3, 1, 2).peek(x -> seen++).sorted().mapToInt(x -> x).count());
        report("filter sorted mapToInt count", Stream.of(3, 1, 2).filter(x -> x > 1).peek(x -> seen++).sorted().mapToInt(x -> x).count());
        report("sorted mapToInt reduce", Stream.of(3, 1, 2).peek(x -> seen++).sorted().mapToInt(x -> x).limit(0).reduce(7, Integer::sum));
        report("sorted mapToInt average", Stream.of(3, 1, 2).peek(x -> seen++).sorted().mapToInt(x -> x).limit(0).average());
        report("sorted mapToInt noneMatch", Stream.of(3, 1, 2).peek(x -> seen++).sorted().mapToInt(x -> x).limit(0).noneMatch(x -> true));
        report("sorted mapToInt forEach", Stream.of(3, 1, 2).peek(x -> seen++).sorted().mapToInt(x -> x).limit(0).summaryStatistics());
    }
}
