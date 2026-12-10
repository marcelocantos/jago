package cases.gatherers_scoped_values;

import java.util.ArrayList;
import java.util.List;
import java.util.NoSuchElementException;
import java.util.concurrent.Executors;
import java.util.concurrent.ExecutorService;
import java.util.function.Supplier;
import java.util.stream.Gatherer;
import java.util.stream.Gatherers;
import java.util.stream.Stream;

// Stream gatherers (Java 24, JEP 485) and ScopedValue (Java 25, JEP 506).
public class Main {
    static final ScopedValue<String> USER = ScopedValue.newInstance();
    static final ScopedValue<Integer> DEPTH = ScopedValue.newInstance();
    static final ScopedValue<String> NULLABLE = ScopedValue.newInstance();

    static String attempt(Supplier<Object> s) {
        try {
            return String.valueOf(s.get());
        } catch (Exception e) {
            return e.getClass().getName() + (e.getMessage() == null ? "" : ": " + e.getMessage());
        }
    }

    static String describe() {
        return (USER.isBound() ? USER.get() : "nobody") + "@" + DEPTH.orElse(0);
    }

    static void gatherers() {
        System.out.println(Stream.of(1, 2, 3, 4, 5, 6, 7).gather(Gatherers.windowFixed(3)).toList());
        System.out.println(Stream.of(1, 2, 3, 4, 5, 6).gather(Gatherers.windowFixed(3)).toList() + " " + Stream.of(1, 2).gather(Gatherers.windowFixed(5)).toList() + " " + Stream.<Integer>empty().gather(Gatherers.windowFixed(2)).toList() + " " + Stream.of(1, 2, 3).gather(Gatherers.windowFixed(1)).toList());
        System.out.println(Stream.of(1, 2, 3, 4, 5).gather(Gatherers.windowSliding(2)).toList() + " " + Stream.of(1, 2, 3, 4, 5).gather(Gatherers.windowSliding(5)).toList() + " " + Stream.of(1, 2).gather(Gatherers.windowSliding(4)).toList() + " " + Stream.<Integer>empty().gather(Gatherers.windowSliding(2)).toList() + " " + Stream.of(1, 2, 3).gather(Gatherers.windowSliding(1)).toList());
        List<List<String>> windows = Stream.of("a", null, "c", "d").gather(Gatherers.windowFixed(2)).toList();
        System.out.println(windows + " " + windows.get(0).contains(null) + " " + windows.get(0).getClass().getSimpleName().isEmpty() + " " + attempt(() -> {
            windows.get(0).add("x");
            return "added";
        }) + " " + attempt(() -> {
            windows.add(null);
            return "added";
        }));
        System.out.println(Stream.of(1, 2, 3, 4).gather(Gatherers.fold(() -> 0, (acc, x) -> acc + x)).toList() + " " + Stream.<Integer>empty().gather(Gatherers.fold(() -> "init", (acc, x) -> acc + x)).toList() + " " + Stream.of("a", "b", "c").gather(Gatherers.fold(() -> "", (acc, x) -> acc + x)).findFirst().get());
        System.out.println(Stream.of(1, 2, 3, 4).gather(Gatherers.scan(() -> 0, (acc, x) -> acc + x)).toList() + " " + Stream.<Integer>empty().gather(Gatherers.scan(() -> 0, (acc, x) -> acc + x)).toList() + " " + Stream.of("a", "b", "c").gather(Gatherers.scan(() -> "", (acc, x) -> acc + x)).toList());
        System.out.println(Stream.of(1, 2, 3, 4, 5, 6).gather(Gatherers.<Integer>windowFixed(2).andThen(Gatherers.<List<Integer>, Integer>fold(() -> 0, (acc, w) -> acc + w.get(0) * w.get(1)))).toList() + " " + Stream.of(1, 2, 3, 4).gather(Gatherers.scan(() -> 0, (a, x) -> a + x)).gather(Gatherers.windowSliding(2)).toList());
        // laziness: an infinite stream and a limit
        List<String> log = new ArrayList<>();
        System.out.println(Stream.iterate(1, x -> x + 1).peek(x -> log.add("p" + x)).gather(Gatherers.windowFixed(2)).limit(2).toList() + " " + log);
        log.clear();
        System.out.println(Stream.of(1, 2, 3, 4, 5).peek(x -> log.add("p" + x)).gather(Gatherers.scan(() -> 0, (a, x) -> a + x)).filter(x -> x > 2).findFirst() + " " + log);
        System.out.println(attempt(() -> Gatherers.windowFixed(0)) + " | " + attempt(() -> Gatherers.windowSliding(-1)) + " | " + attempt(() -> Stream.of(1).gather(null)) + " | " + attempt(() -> {
            Stream<Integer> s = Stream.of(1, 2);
            s.gather(Gatherers.windowFixed(1)).toList();
            return s.toList();
        }));
        Gatherer<Integer, ?, List<Integer>> pairs = Gatherers.windowFixed(2);
        System.out.println(Stream.of(10, 20, 30).gather(pairs).map(List::size).toList() + " " + Stream.of(5, 6, 7, 8).gather(pairs).toList());
    }

    static void scopedValues() throws Exception {
        System.out.println(describe() + " " + USER.isBound() + " " + USER.orElse("dflt") + " " + attempt(USER::get) + " " + attempt(() -> USER.orElseThrow(() -> new IllegalStateException("no user"))));
        ScopedValue.where(USER, "ann").run(() -> {
            System.out.println(describe() + " " + USER.get() + " " + USER.isBound() + " " + DEPTH.isBound() + " " + USER.orElse("dflt") + " " + USER.orElseThrow(() -> new IllegalStateException("no user")));
            ScopedValue.where(USER, "bob").where(DEPTH, 2).run(() -> {
                System.out.println(describe());
                ScopedValue.where(DEPTH, 3).run(() -> System.out.println(describe()));
                System.out.println(describe());
            });
            System.out.println(describe());
        });
        System.out.println(describe());
        String result = ScopedValue.where(USER, "carol").call(() -> "called " + describe());
        System.out.println(result);
        // a binding is removed when the body throws
        System.out.println(attempt(() -> {
            ScopedValue.where(USER, "dave").run(() -> {
                throw new IllegalArgumentException("boom " + USER.get());
            });
            return "done";
        }) + " " + describe());
        System.out.println(attempt(() -> ScopedValue.where(USER, "erin").call(() -> {
            if (USER.get().length() > 0) {
                throw new IllegalStateException("from call");
            }
            return 1;
        })) + " " + describe());
        // the carrier's own view
        ScopedValue.Carrier carrier = ScopedValue.where(USER, "frank").where(DEPTH, 7).where(USER, "frank2");
        System.out.println(carrier.get(USER) + " " + carrier.get(DEPTH) + " " + attempt(() -> carrier.get(NULLABLE)) + " " + USER.isBound());
        carrier.run(() -> System.out.println(describe()));
        // a null value may be bound; orElse refuses null
        ScopedValue.where(NULLABLE, null).run(() -> System.out.println(NULLABLE.isBound() + " " + NULLABLE.get() + " " + NULLABLE.orElse("x")));
        System.out.println(attempt(() -> NULLABLE.orElse(null)) + " | " + attempt(() -> { ScopedValue.where(NULLABLE, "v").run(null); return 1; }) + " | " + attempt(() -> ScopedValue.where(null, "v")));
        // another thread does not see the binding
        ScopedValue.where(USER, "gina").run(() -> {
            List<String> seen = new ArrayList<>();
            Thread t = new Thread(() -> seen.add(describe()));
            t.start();
            try {
                t.join();
            } catch (InterruptedException e) {
                throw new IllegalStateException(e);
            }
            ExecutorService pool = Executors.newSingleThreadExecutor();
            try {
                seen.add(pool.submit(Main::describe).get());
            } catch (Exception e) {
                seen.add("failed " + e);
            } finally {
                pool.shutdown();
            }
            seen.add(describe());
            System.out.println(seen);
        });
        // a lambda created in the scope, called outside it
        Supplier<String>[] leaked = new Supplier[1];
        ScopedValue.where(USER, "hal").run(() -> leaked[0] = Main::describe);
        System.out.println(leaked[0].get());
        // two different keys do not interfere
        ScopedValue<String> other = ScopedValue.newInstance();
        ScopedValue.where(USER, "u1").where(other, "o1").run(() -> System.out.println(USER.get() + other.get() + " " + (USER == other)));
    }

    public static void main(String[] args) throws Exception {
        gatherers();
        scopedValues();
    }
}
