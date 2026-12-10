package cases.unnamed_patterns;

import java.util.ArrayList;
import java.util.List;

// Unnamed patterns and unnamed pattern variables (JEP 456, Java 22):
// `_` as a record component pattern, `var _`, `Type _` in a switch label
// and in instanceof, several in one scope, null components.
public class Main {
    record Point(int x, int y) {}
    record Line(Point from, Point to) {}
    record Pair<A, B>(A first, B second) {}

    sealed interface Shape permits Circle, Square, Tri {}
    record Circle(double r) implements Shape {}
    record Square(double s) implements Shape {}
    record Tri(double a, double b) implements Shape {}

    static String kind(Shape s) {
        return switch (s) {
            case Circle _ -> "round";
            case Square _, Tri _ -> "angular";
        };
    }

    static String firstOnly(Object o) {
        return switch (o) {
            case Point(int x, _) -> "x=" + x;
            case Pair<?, ?>(var a, _) -> "first=" + a;
            case Line(Point(_, var y1), _) -> "from.y=" + y1;
            default -> "other";
        };
    }

    static String secondOnly(Object o) {
        if (o instanceof Point(_, var y)) {
            return "y=" + y;
        }
        if (o instanceof Pair<?, ?>(_, String s)) {
            return "second string " + s;
        }
        return "no";
    }

    static String anyBoth(Object o) {
        return switch (o) {
            case Point(_, _) -> "a point";
            case Pair<?, ?>(_, _) -> "a pair";
            case Line(_, _) -> "a line";
            default -> "something";
        };
    }

    static String guarded(Object o) {
        return switch (o) {
            case Point(int x, _) when x > 10 -> "right";
            case Point(_, int y) when y > 10 -> "up";
            case Point(_, _) -> "origin side";
            default -> "elsewhere";
        };
    }

    static String nested(Object o) {
        return switch (o) {
            case Line(Point(var a, _), Point(_, var d)) -> "a=" + a + " d=" + d;
            case Pair<?, ?>(Pair<?, ?>(_, var inner), _) -> "inner=" + inner;
            default -> "none";
        };
    }

    public static void main(String[] args) {
        System.out.println(kind(new Circle(1)) + " " + kind(new Square(2)) + " " + kind(new Tri(1, 2)));
        System.out.println(firstOnly(new Point(3, 4)) + " " + firstOnly(new Pair<>("p", 1)) + " " + firstOnly(new Line(new Point(1, 2), new Point(3, 4))) + " " + firstOnly("s"));
        System.out.println(secondOnly(new Point(3, 4)) + " " + secondOnly(new Pair<>(1, "two")) + " " + secondOnly(new Pair<>(1, 2)) + " " + secondOnly(null));
        System.out.println(anyBoth(new Point(1, 1)) + ", " + anyBoth(new Pair<>(null, null)) + ", " + anyBoth(new Line(null, null)) + ", " + anyBoth("z"));
        System.out.println(guarded(new Point(11, 0)) + " " + guarded(new Point(0, 11)) + " " + guarded(new Point(1, 1)) + " " + guarded(5));
        System.out.println(nested(new Line(new Point(1, 2), new Point(3, 4))) + " " + nested(new Pair<>(new Pair<>("l", "r"), 9)) + " " + nested(new Pair<>(1, 2)));

        // a null component matches `_` and `var`, and a null record matches nothing
        Object withNulls = new Pair<>(null, null);
        System.out.println((withNulls instanceof Pair<?, ?>(_, _)) + " " + (withNulls instanceof Pair<?, ?>(var _, var _)) + " " + (withNulls instanceof Pair<?, ?>(String _, _)));
        Object nullPair = null;
        System.out.println(nullPair instanceof Pair<?, ?>(_, _));
        Line halfNull = new Line(null, new Point(1, 1));
        System.out.println((halfNull instanceof Line(_, Point(var px, _))) + " " + (halfNull instanceof Line(Point _, _)) + " " + (halfNull instanceof Line(_, Point _)));

        // several unnamed variables in one scope
        Object o = new Pair<>(new Point(1, 2), "s");
        if (o instanceof Pair<?, ?>(Point _, String _) && o instanceof Pair<?, ?>(Point(_, int y), _)) {
            System.out.println("both " + y);
        }
        List<Object> items = new ArrayList<>(List.of(new Circle(1), "text", 3, new Point(1, 2)));
        int circles = 0;
        for (Object item : items) {
            if (item instanceof Circle _) {
                circles++;
            } else if (item instanceof String _) {
                circles += 10;
            } else if (item instanceof Integer _) {
                circles += 100;
            }
        }
        System.out.println(circles);
        // an unnamed variable among named ones in a lambda over patterns
        items.forEach(item -> {
            if (item instanceof Point(var x, _)) {
                System.out.println("point x " + x);
            }
        });
    }
}
