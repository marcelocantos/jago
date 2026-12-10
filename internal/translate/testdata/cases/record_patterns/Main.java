package cases.record_patterns;

import java.util.ArrayList;
import java.util.List;
import java.util.Optional;

// Record deconstruction patterns (Java 21): nested to depth, generic
// records, guards, exhaustive switches over sealed hierarchies, null
// components and null selectors, an accessor that throws, qualified
// enum constants as labels.
public class Main {
    record Point(int x, int y) {}
    record Line(Point from, Point to) {}
    record Triangle(Point a, Point b, Point c) {}
    record Box<T>(T value) {}
    record Pair<A, B>(A first, B second) {}
    record Named(String name, Object payload) {}

    sealed interface Shape permits Circle, Rect, Group {}
    record Circle(Point centre, double radius) implements Shape {}
    record Rect(Point topLeft, Point bottomRight) implements Shape {}
    record Group(List<Shape> members, String label) implements Shape {}

    sealed interface Expr permits Num, Add, Mul, Neg {}
    record Num(int value) implements Expr {}
    record Add(Expr left, Expr right) implements Expr {}
    record Mul(Expr left, Expr right) implements Expr {}
    record Neg(Expr operand) implements Expr {}

    enum Suit implements Card { CLUBS, HEARTS }
    sealed interface Card permits Suit, Joker {}
    record Joker(int number) implements Card {}

    record Wrapper(String text) {
        // an explicit accessor that only reads
        public String text() {
            return text == null ? "<none>" : text;
        }
    }

    record Boom(int n) {
        public int n() {
            if (n < 0) {
                throw new IllegalStateException("negative " + n);
            }
            return n;
        }
    }

    static int eval(Expr e) {
        return switch (e) {
            case Num(int v) -> v;
            case Add(Num(int a), Num(int b)) -> a + b;
            case Add(Expr l, Expr r) -> eval(l) + eval(r);
            case Mul(Num(int a), Expr r) when a == 0 -> 0;
            case Mul(Expr l, Expr r) -> eval(l) * eval(r);
            case Neg(Neg(Expr inner)) -> eval(inner);
            case Neg(Expr inner) -> -eval(inner);
        };
    }

    static String show(Expr e) {
        return switch (e) {
            case Num n -> String.valueOf(n.value());
            case Add(var l, var r) -> "(" + show(l) + " + " + show(r) + ")";
            case Mul(var l, var r) -> show(l) + " * " + show(r);
            case Neg(var o) -> "-" + show(o);
        };
    }

    static String describe(Object o) {
        return switch (o) {
            case null -> "null";
            case Point(int x, int y) when x == y -> "diagonal point " + x;
            case Point(int x, int y) -> "point " + x + "," + y;
            case Line(Point(var x1, var y1), Point(var x2, var y2)) when x1 == x2 -> "vertical line at " + x1;
            case Line(Point from, Point(int x2, int y2)) -> "line from " + from + " to " + x2 + "," + y2;
            case Triangle(Point a, Point b, Point c) -> "triangle " + (a.x() + b.x() + c.x());
            case Box<?>(String s) -> "box of string " + s;
            case Box<?>(Integer i) when i > 10 -> "box of big int " + i;
            case Box<?>(Integer i) -> "box of int " + i;
            case Box<?>(Box<?>(var inner)) -> "box of box of " + inner;
            case Box<?>(var other) -> "box of " + other;
            case Pair<?, ?>(String a, String b) -> "strings " + a + b;
            case Pair<?, ?>(var a, Integer b) -> "pair with int " + b + " after " + a;
            case Pair<?, ?>(var a, var b) -> "pair " + a + " " + b;
            case String s -> "string " + s;
            default -> "other " + o;
        };
    }

    static double area(Shape s) {
        return switch (s) {
            case Circle(Point c, double r) -> 3 * r * r;
            case Rect(Point(int x1, int y1), Point(int x2, int y2)) -> Math.abs((x2 - x1) * (y2 - y1));
            case Group(List<Shape> members, String label) -> {
                double sum = 0;
                for (Shape m : members) {
                    sum += area(m);
                }
                yield sum;
            }
        };
    }

    static String card(Card c) {
        return switch (c) {
            case Suit.CLUBS -> "clubs";
            case Suit.HEARTS -> "hearts";
            case Joker(int n) -> "joker " + n;
        };
    }

    static String nulls(Object o) {
        // component patterns and null: an unconditional pattern matches a null component
        if (o instanceof Box<?>(var v)) {
            return "var:" + v;
        }
        return "no";
    }

    static String nullsTyped(Box<Object> b) {
        if (b instanceof Box<Object>(String s)) {
            return "string:" + s;
        }
        if (b instanceof Box<Object>(Object o)) {
            return "object:" + o;
        }
        return "no";
    }

    static String nullsExact(Box<String> b) {
        // String is unconditional for Box<String>'s component: null matches
        if (b instanceof Box<String>(String s)) {
            return "string:" + s;
        }
        return "no";
    }

    static void statementSwitch(Object o) {
        switch (o) {
            case Point(int x, int y) when x > 100 -> System.out.println("far " + x);
            case Point(int x, int y) -> System.out.println("near " + x + " " + y);
            case Named(String n, Point(var px, var py)) -> System.out.println(n + " at " + px + py);
            case Named(String n, Object p) -> System.out.println(n + " with " + p);
            default -> System.out.println("nothing");
        }
    }

    static void oldStyle(Object o) {
        switch (o) {
            case Point(int x, int y):
                System.out.println("old point " + x);
                break;
            case Box<?>(var v):
                System.out.println("old box " + v);
                break;
            default:
                System.out.println("old default");
        }
    }

    public static void main(String[] args) {
        Expr e = new Add(new Mul(new Num(3), new Num(4)), new Neg(new Neg(new Num(5))));
        System.out.println(show(e) + " = " + eval(e));
        System.out.println(eval(new Add(new Num(1), new Num(2))) + " " + eval(new Mul(new Num(0), new Num(99))) + " " + eval(new Neg(new Num(7))));

        Object[] things = {
            null, new Point(1, 1), new Point(1, 2),
            new Line(new Point(3, 0), new Point(3, 9)), new Line(new Point(0, 0), new Point(4, 5)),
            new Triangle(new Point(1, 0), new Point(2, 0), new Point(3, 0)),
            new Box<>("hi"), new Box<>(42), new Box<>(7), new Box<>(new Box<>(1.5)), new Box<>(null), new Box<>(new int[0].length),
            new Pair<>("a", "b"), new Pair<>(1, 2), new Pair<>("x", 3), new Pair<>(null, "y"),
            "str", 99, List.of(1)
        };
        for (Object t : things) {
            System.out.println(describe(t));
        }

        Shape g = new Group(List.of(new Circle(new Point(0, 0), 2), new Rect(new Point(0, 0), new Point(3, 4)), new Group(List.of(), "empty")), "g");
        System.out.println(area(g));

        System.out.println(card(Suit.CLUBS) + " " + card(Suit.HEARTS) + " " + card(new Joker(2)));

        System.out.println(nulls(new Box<>(null)) + " " + nulls(new Box<>("v")) + " " + nulls("not a box") + " " + nulls(null));
        System.out.println(nullsTyped(new Box<>(null)) + " " + nullsTyped(new Box<>("s")) + " " + nullsTyped(new Box<>(5)));
        System.out.println(nullsExact(new Box<>(null)) + " " + nullsExact(new Box<>("s")));

        statementSwitch(new Point(500, 1));
        statementSwitch(new Point(5, 1));
        statementSwitch(new Named("n", new Point(8, 9)));
        statementSwitch(new Named("m", "other"));
        statementSwitch("x");
        oldStyle(new Point(7, 8));
        oldStyle(new Box<>("b"));
        oldStyle("z");

        // the pattern's own variables in a condition chain
        Object o = new Line(new Point(1, 2), new Point(3, 4));
        if (o instanceof Line(Point(int a, int b), Point(int c, int d)) && a < c && b < d) {
            System.out.println("rising " + (a + b + c + d));
        }
        if (!(o instanceof Line(Point p, Point q))) {
            System.out.println("not a line");
        } else {
            System.out.println("line " + p + " " + q);
        }
        Object n = new Named("w", new Wrapper(null));
        if (n instanceof Named(String name, Wrapper(String text))) {
            System.out.println(name + " " + text);
        }
        Object w = new Wrapper("real");
        if (w instanceof Wrapper(var text)) {
            System.out.println(text);
        }

        // an accessor that throws: javac wraps it in MatchException
        try {
            Object b = new Boom(-3);
            if (b instanceof Boom(int v)) {
                System.out.println("matched " + v);
            }
        } catch (MatchException ex) {
            System.out.println("MatchException: " + ex.getMessage() + " / " + ex.getCause());
        }
        try {
            Object b = new Boom(-4);
            String r = switch (b) {
                case Boom(int v) when v > 0 -> "positive";
                default -> "none";
            };
            System.out.println(r);
        } catch (MatchException ex) {
            System.out.println("MatchException in switch: " + ex.getMessage());
        }
        Object fine = new Boom(2);
        if (fine instanceof Boom(int v)) {
            System.out.println("boom ok " + v);
        }

        // a pattern that fails on the first component never reads the second
        List<String> log = new ArrayList<>();
        record Noisy(Object a, Object b) {
            static List<String> log;
            public Object a() { log.add("a"); return a; }
            public Object b() { log.add("b"); return b; }
        }
        Noisy.log = log;
        Object nz = new Noisy("s", 1);
        if (nz instanceof Noisy(Integer i, Object j)) {
            log.add("matched");
        }
        if (nz instanceof Noisy(String i, Integer j)) {
            log.add("matched2");
        }
        System.out.println(log);

        Optional<Point> maybe = Optional.of(new Point(4, 5));
        System.out.println(maybe.map(pt -> pt instanceof Point(int x, int y) ? x * y : -1).orElse(0));
    }
}
