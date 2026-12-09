package demo;

import java.util.List;

public class Shapes {
    private final int base = Integer.parseInt("7");
    static final List<String> NAMES = List.of("a", "b");

    enum Colour {
        RED(1), GREEN("g");

        final String label;

        Colour(int n) {
            this.label = String.valueOf(n);
        }

        Colour(String s) {
            this.label = s.trim();
        }
    }

    class Inner {
        final long v;

        Inner(int n) {
            this.v = Math.abs(n);
        }

        Inner(long n, String why) {
            this.v = n + why.length();
        }
    }

    record Pair(int a, int b) {
        int sum() {
            return Math.addExact(a, b);
        }
    }

    public Shapes() {
        this(3);
    }

    public Shapes(int n) {
        new Inner(n);
    }

    Number first(List<? extends Number> xs) {
        return xs.get(0);
    }
}
