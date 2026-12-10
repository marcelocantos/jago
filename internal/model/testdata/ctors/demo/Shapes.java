package demo;

import java.util.List;

public class Shapes {
    private final int base = Integer.parseInt("7");
    static final List<String> NAMES = List.of("a", "b");

    enum Colour {
        RED(1), GREEN("g"), BLUE(2) {
            @Override
            String shade() {
                return "deep";
            }
        };

        String shade() {
            return label.toLowerCase();
        }

        static int rank(Colour c) {
            switch (c) {
                case RED:
                    return 1;
                default:
                    return 0;
            }
        }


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

    static final int[] SIZES;

    static {
        SIZES = new int[Math.max(1, 2)];
    }

    java.util.function.IntFunction<int[]> maker() {
        return int[]::new;
    }

    Object locals(int a, String b) {
        class Local {
            final String s;

            Local(int n) {
                this.s = b + n + a;
            }

            Local(int n, String extra) {
                this.s = extra.concat(b) + n;
            }
        }
        return new Local(a).s + new Local(a, b).s;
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
