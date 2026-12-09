package cases.patterns;

import java.util.List;

public class Main {
    sealed interface Shape permits Circle, Square, Rect {
    }

    record Circle(double r) implements Shape {
    }

    record Square(double side) implements Shape {
    }

    record Rect(double w, double h) implements Shape {
    }

    static double area(Shape s) {
        return switch (s) {
            case Circle c -> Math.PI * c.r() * c.r();
            case Square sq -> sq.side() * sq.side();
            case Rect r -> r.w() * r.h();
        };
    }

    static String describe(Object o) {
        if (o instanceof String s && !s.isEmpty()) {
            return "string of " + s.length();
        } else if (o instanceof Integer i) {
            return "int " + (i + 1);
        } else if (!(o instanceof List<?> list)) {
            return "other " + o;
        } else {
            return "list of " + list.size();
        }
    }

    static String sw(Object o) {
        return switch (o) {
            case null -> "null!";
            case String s when s.length() > 3 -> "long string " + s;
            case String s -> "short string " + s;
            case Integer i when i > 10 -> "big int";
            case Integer i -> "int " + i;
            case Circle c -> "circle " + c.r();
            default -> "something else";
        };
    }

    static int stmt(Object o) {
        int result = 0;
        switch (o) {
            case String s:
                result = s.length();
                break;
            case Integer i:
                result = i * 2;
                break;
            default:
                result = -1;
        }
        return result;
    }

    static String negated(Object o) {
        if (!(o instanceof String s)) {
            return "not a string";
        }
        return s.toUpperCase();
    }

    static int loop(Object o) {
        int n = 0;
        while (o instanceof Integer i && i > 0) {
            n += i;
            o = i - 1;
        }
        return n;
    }

    public static void main(String[] args) {
        System.out.println(area(new Circle(1)));
        System.out.println(area(new Square(2)));
        System.out.println(area(new Rect(2, 3)));
        System.out.println(describe("hey"));
        System.out.println(describe(""));
        System.out.println(describe(41));
        System.out.println(describe(List.of(1, 2)));
        System.out.println(describe(2.5));
        System.out.println(describe(null));
        System.out.println(sw(null));
        System.out.println(sw("hello"));
        System.out.println(sw("hi"));
        System.out.println(sw(50));
        System.out.println(sw(5));
        System.out.println(sw(new Circle(2)));
        System.out.println(sw(3.0));
        System.out.println(stmt("four") + " " + stmt(21) + " " + stmt(1.0));
        System.out.println(negated(5) + " " + negated("up"));
        System.out.println(loop(4) + " " + loop("x"));
        Object o = "pattern";
        boolean both = o instanceof String s && s.startsWith("pat");
        System.out.println(both);
        if (o instanceof CharSequence cs) {
            System.out.println(cs.length());
        }
        Object num = 7L;
        String r = num instanceof Long l ? "long " + l : "not long";
        System.out.println(r);
        try {
            Shape none = null;
            area(none);
        } catch (NullPointerException e) {
            System.out.println("NPE " + e.getMessage());
        }
    }
}
