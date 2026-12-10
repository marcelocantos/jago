package cases.gatherer_custom;

import java.util.List;
import java.util.stream.Gatherer;
import java.util.stream.Gatherers;
import java.util.stream.Stream;

/**
 * Only the built-in gatherers windowFixed, windowSliding, fold and scan
 * are modelled. A gatherer someone writes (Gatherer.ofSequential, with an
 * integrator and a downstream), Gatherers.mapConcurrent (virtual threads)
 * and the other factories are diagnostics.
 */
public class Main {
    static List<Integer> builtIn() {
        return Stream.of(1, 2, 3, 4).gather(Gatherers.windowFixed(2)).map(List::size).toList();
    }

    static List<Integer> custom() {
        Gatherer<Integer, ?, Integer> twice = Gatherer.ofSequential((state, element, downstream) -> downstream.push(element * 2));
        return Stream.of(1, 2, 3).gather(twice).toList();
    }

    static List<Integer> concurrent() {
        return Stream.of(1, 2, 3).gather(Gatherers.mapConcurrent(2, x -> x + 1)).toList();
    }

    public static void main(String[] args) {
        System.out.println(builtIn());
    }
}
