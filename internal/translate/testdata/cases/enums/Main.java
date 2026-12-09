package cases.enums;

import java.util.EnumMap;
import java.util.Map;

public class Main {
    enum Color {
        RED, GREEN, BLUE;

        Color next() {
            return values()[(ordinal() + 1) % values().length];
        }
    }

    enum Planet {
        MERCURY(3.303e+23, 2.4397e6),
        EARTH(5.976e+24, 6.37814e6);

        private final double mass;
        private final double radius;
        static final double G = 6.67300E-11;

        Planet(double mass, double radius) {
            this.mass = mass;
            this.radius = radius;
        }

        double surfaceGravity() {
            return G * mass / (radius * radius);
        }
    }

    enum Op {
        ADD("+") {
            int apply(int a, int b) {
                return a + b;
            }
        },
        MUL("*") {
            int apply(int a, int b) {
                return a * b;
            }

            @Override
            public String toString() {
                return "times";
            }
        };

        final String symbol;

        Op(String symbol) {
            this.symbol = symbol;
        }

        abstract int apply(int a, int b);
    }

    enum Level {
        LOW(1), HIGH(10);

        private static final Map<Integer, Level> BY_WEIGHT = new java.util.HashMap<>();

        static {
            for (Level l : values()) {
                BY_WEIGHT.put(l.weight, l);
            }
        }

        final int weight;

        Level(int weight) {
            this.weight = weight;
        }

        static Level of(int w) {
            return BY_WEIGHT.get(w);
        }
    }

    static String describe(Color c) {
        switch (c) {
            case RED:
                return "warm";
            case BLUE:
                return "cool";
            default:
                return "neutral";
        }
    }

    public static void main(String[] args) {
        Color c = Color.RED;
        System.out.println(c);
        System.out.println(c.name() + " " + c.ordinal());
        System.out.println(c.next() + " " + c.next().next().next());
        System.out.println(Color.valueOf("GREEN"));
        System.out.println(Color.values().length);
        System.out.println(c == Color.RED);
        System.out.println(c.equals(Color.BLUE));
        System.out.println(c.compareTo(Color.BLUE));
        System.out.println(describe(Color.RED) + describe(Color.GREEN) + describe(Color.BLUE));
        for (Color x : Color.values()) {
            System.out.print(x + " ");
        }
        System.out.println();
        for (Planet p : Planet.values()) {
            System.out.printf("%s %.2f%n", p, p.surfaceGravity());
        }
        System.out.println(Op.ADD.apply(3, 4) + " " + Op.MUL.apply(3, 4));
        System.out.println(Op.ADD + " " + Op.MUL + " " + Op.MUL.name() + " " + Op.MUL.symbol);
        System.out.println(Op.MUL.getClass() == Op.class);
        System.out.println(Op.MUL.getDeclaringClass() == Op.class);
        System.out.println(Op.ADD.getDeclaringClass().getSimpleName());
        System.out.println(Level.of(10) + " " + Level.of(3));
        Map<Color, String> names = new EnumMap<>(Color.class);
        names.put(Color.BLUE, "blue");
        names.put(Color.RED, "red");
        System.out.println(names);
        String s = switch (c) {
            case RED -> "r";
            case GREEN -> "g";
            case BLUE -> "b";
        };
        System.out.println(s);
        try {
            Color.valueOf("PURPLE");
        } catch (IllegalArgumentException e) {
            System.out.println(e.getMessage());
        }
        try {
            Color none = null;
            describe(none);
        } catch (NullPointerException e) {
            System.out.println(e.getMessage());
        }
        Object o = Color.GREEN;
        System.out.println(o instanceof Color);
        System.out.println(o instanceof Enum);
        System.out.println(((Enum<?>) o).name());
        System.out.println("color: " + Color.BLUE);
    }
}
