package cases.record_accessor_merge;

import java.util.ArrayList;
import java.util.List;

// Two labels of one switch deconstruct a record whose accessor is not a
// plain read. javac merges such labels, and how often the accessor is
// called differs between JDK 21 and JDK 25: refused (a single label,
// instanceof, and a plain accessor are not).
public class Main {
    static List<String> log = new ArrayList<>();

    record Noisy(int x, int y) {
        public int x() {
            log.add("x");
            return x;
        }
    }

    record Plain(int x, int y) {
        public int x() {
            return Math.abs(x);
        }
    }

    static String merged(Object o) {
        return switch (o) {
            case Noisy(int x, int y) when x > y -> "gt";
            case Noisy(int x, int y) -> "le";
            default -> "other";
        };
    }

    static String single(Object o) {
        return switch (o) {
            case Noisy(int x, int y) -> "n" + x + y;
            default -> "other";
        };
    }

    static String viaInstanceof(Object o) {
        if (o instanceof Noisy(int x, int y) && x > y) {
            return "gt";
        }
        return o instanceof Noisy(int x, int y) ? "le" : "other";
    }

    static String plainMerged(Object o) {
        return switch (o) {
            case Plain(int x, int y) when x > y -> "gt";
            case Plain(int x, int y) -> "le";
            default -> "other";
        };
    }

    public static void main(String[] args) {
        System.out.println(merged(new Noisy(1, 2)) + single(new Noisy(1, 2)) + viaInstanceof(new Noisy(1, 2)) + plainMerged(new Plain(1, 2)));
    }
}
