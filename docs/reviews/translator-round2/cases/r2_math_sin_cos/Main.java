package cases.r2_math_sin_cos;

/** Bits of Math.sin/cos beside StrictMath, on values an application would pass. */
public class Main {
    static String bits(double d) { return Long.toHexString(Double.doubleToRawLongBits(d)); }
    static void row(String name, double x) {
        double m = name.equals("sin") ? Math.sin(x) : Math.cos(x);
        double s = name.equals("sin") ? StrictMath.sin(x) : StrictMath.cos(x);
        System.out.println(name + " " + bits(x) + " M=" + bits(m) + " S=" + bits(s));
    }

    public static void main(String[] args) {
        double[] xs = {0.0, -0.0, 0.5, 1.0, -1.0, Math.PI, 1e-10, 1e10, 2.5, -3.25,
                Double.MIN_VALUE, Double.MAX_VALUE, Double.NaN, Double.POSITIVE_INFINITY, Double.NEGATIVE_INFINITY};
        for (double x : xs) {
            row("sin", x);
            row("cos", x);
        }
    }
}
