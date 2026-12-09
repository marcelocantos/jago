package stress;

public class Shapes {
    public sealed interface Shape permits Circle, Rect {}

    public record Circle(double r) implements Shape {}

    public record Rect(double w, double h) implements Shape {}

    public static double area(Shape s) {
        if (s instanceof Circle(double r)) {
            return Math.PI * r * r;
        }
        if (s instanceof Rect(var w, var h)) {
            return w * h;
        }
        return 0;
    }

    public static String kind(Shape s) {
        return switch (s) {
            case Circle(double r) when r > 1 -> "big";
            case Circle(double r) -> "small";
            case Rect(double w, double h) -> "rect:" + (w + h);
        };
    }

    public static int yieldSwitch(int x) {
        return switch (x) {
            case 1 -> 10;
            case 2 -> {
                int y = x * 2;
                yield y;
            }
            default -> 0;
        };
    }

    public static int stringSwitch(String s) {
        return switch (s) {
            case "a" -> 1;
            case "b" -> 2;
            default -> 0;
        };
    }
}
