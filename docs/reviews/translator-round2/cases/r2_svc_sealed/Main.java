package cases.r2_svc_sealed;

/** Sealed interface, type-pattern switch, text block, enhanced instanceof. Record patterns are separate. */
public class Main {
    sealed interface Shape permits Circle, Rect {}
    record Circle(int r) implements Shape {}
    record Rect(int w, int h) implements Shape {}

    static String desc(Shape s) {
        return switch (s) {
            case Circle c -> "c" + c.r();
            case Rect r -> "r" + r.w() + "x" + r.h();
        };
    }

    static String text() {
        return """
                hello
                  world
                """;
    }

    public static void main(String[] args) {
        System.out.println(desc(new Circle(3)));
        System.out.println(desc(new Rect(2, 4)));
        Object o = "ab";
        if (o instanceof String s && s.length() == 2) {
            System.out.println("is " + s.toUpperCase());
        }
        System.out.print(text());
        System.out.println("end");
    }
}
