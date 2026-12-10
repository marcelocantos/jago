package cases.adv_switch_patterns;

// Pattern switches: dominance by order, guards evaluated left to right
// with their side effects, null handling, records deconstructed, sealed
// exhaustiveness and the MatchException-free default.
public class Main {
    sealed interface Shape permits Circle, Square, Rect {}
    record Circle(int r) implements Shape {}
    record Square(int s) implements Shape {}
    record Rect(int w, int h) implements Shape {}
    static int guards;
    static boolean g(boolean v) { guards++; return v; }

    static String describe(Object o) {
        return switch (o) {
            case null -> "null";
            case Circle c when g(c.r() > 10) -> "big circle";
            case Circle c -> "circle " + c.r();
            case Rect(int w, int h) when g(w == h) -> "square rect " + w;
            case Rect(var w, var h) -> "rect " + w + "x" + h;
            case Square s -> "square " + s.s();
            case Integer i when i > 5 -> "big int";
            case Integer i -> "int " + i;
            case String s -> "string " + s.length();
            default -> "other " + o.getClass().getSimpleName();
        };
    }

    static int area(Shape s) {
        return switch (s) {
            case Circle c -> 3 * c.r() * c.r();
            case Square q -> q.s() * q.s();
            case Rect r -> r.w() * r.h();
        };
    }

    public static void main(String[] args) {
        Object[] xs = {null, new Circle(11), new Circle(2), new Rect(3, 3), new Rect(2, 5), new Square(4), 9, 1, "abc", 2.5};
        for (Object x : xs) System.out.println(describe(x));
        System.out.println("guards " + guards);
        System.out.println(area(new Circle(2)) + area(new Square(3)) + area(new Rect(2, 3)));
        String s = null;
        try {
            switch (s) { case "a" -> System.out.println("a"); default -> System.out.println("d"); }
        } catch (NullPointerException e) { System.out.println("NPE switch"); }
    }
}
