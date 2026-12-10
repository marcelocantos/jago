package cases.math_fdlibm;

/**
 * The transcendental functions of Math and StrictMath. On the HotSpot
 * measured, Math gives StrictMath's (fdlibm's) bits for all of them but
 * sin and cos, which are intrinsics that can differ by one unit in the
 * last place; the case prints sin and cos of Math only as "within one
 * ulp of StrictMath's".
 */
public class Main {
    static long digest = 7;

    static void mix(double d) {
        digest = digest * 31 + Double.doubleToLongBits(d);
    }

    public static void main(String[] args) {
        double[] xs = {0.0, -0.0, 1.0, -1.0, 0.5, 2.0, 3.0, 10.0, 100.0, 0.1, 0.3, 1.5, 2.5, 7.0, 1e-5, 1e-10, 1e-300, 1e10, 1e22, 1e300,
                Math.PI, Math.PI / 2, Math.PI / 4, Math.E, 1.0000000000000002, 0.9999999999999999, 709.0, 710.0, -745.0, 12345.6789, 0.7853981633974483,
                Double.MIN_VALUE, Double.MAX_VALUE, Double.NaN, Double.POSITIVE_INFINITY, Double.NEGATIVE_INFINITY};
        for (double x : xs) {
            System.out.println(x + ": sin=" + StrictMath.sin(x) + " cos=" + StrictMath.cos(x) + " tan=" + Math.tan(x) + " asin=" + Math.asin(x) + " acos=" + Math.acos(x)
                    + " atan=" + Math.atan(x) + " sinh=" + Math.sinh(x) + " cosh=" + Math.cosh(x) + " tanh=" + Math.tanh(x) + " exp=" + Math.exp(x) + " log=" + Math.log(x)
                    + " log10=" + Math.log10(x) + " cbrt=" + Math.cbrt(x) + " expm1=" + Math.expm1(x) + " log1p=" + Math.log1p(x) + " sqrt=" + Math.sqrt(x));
            System.out.println("  sin within 1ulp: " + (Math.abs(Math.sin(x) - StrictMath.sin(x)) <= Math.ulp(StrictMath.sin(x)) || Double.isNaN(Math.sin(x)) && Double.isNaN(StrictMath.sin(x)))
                    + " cos: " + (Math.abs(Math.cos(x) - StrictMath.cos(x)) <= Math.ulp(StrictMath.cos(x)) || Double.isNaN(Math.cos(x)) && Double.isNaN(StrictMath.cos(x))));
        }
        double[] ys = {0.0, -0.0, 1.0, -1.0, 0.5, -0.5, 2.0, -2.0, 3.0, 10.0, -10.0, 0.1, 1e10, -1e10, 1e300, 1075.0, -1075.0, 1024.0, 2.5, -2.5,
                Double.NaN, Double.POSITIVE_INFINITY, Double.NEGATIVE_INFINITY};
        for (double x : new double[]{0.0, -0.0, 1.0, -1.0, 2.0, -2.0, 0.5, 10.0, 1.0001, 1.23456, Math.E, 1e-300, 1e300, 0.9999, -3.0, Double.NaN, Double.POSITIVE_INFINITY, Double.NEGATIVE_INFINITY}) {
            StringBuilder sb = new StringBuilder("x=" + x + ":");
            for (double y : ys) {
                sb.append(' ').append(Math.pow(x, y));
            }
            System.out.println(sb);
        }
        for (double y : new double[]{1.0, -1.0, 0.0, 3.0, 1e-300, 1e300, Double.NaN, Double.POSITIVE_INFINITY, -2.5}) {
            StringBuilder sb = new StringBuilder("y=" + y + ":");
            for (double x : new double[]{0.0, -0.0, 1.0, -1.0, 2.0, -2.0, 5.5, 1e300, Double.NaN, Double.POSITIVE_INFINITY, Double.NEGATIVE_INFINITY}) {
                sb.append(" atan2=").append(Math.atan2(y, x)).append(" hypot=").append(Math.hypot(y, x));
            }
            System.out.println(sb);
        }
        // Finance and geometry as services use them.
        System.out.println(Math.pow(1.0001, 10000) + " " + Math.pow(1.05, 30) + " " + Math.pow(1.07, 10) + " " + Math.pow(1.005, 360) + " " + Math.pow(0.9999, 10000));
        System.out.println(Math.pow(10, -3.5) + " " + Math.pow(Math.E, 2.5) + " " + Math.pow(1.23456, 7.89) + " " + Math.log10(0.1) + " " + Math.exp(1.0) + " " + Math.cbrt(27.0) + " " + Math.cbrt(2.0));
        System.out.println(Math.pow(2, 0.5) + " " + Math.pow(2, 10) + " " + Math.pow(-8, 1.0 / 3) + " " + Math.pow(10, 15) + " " + Math.pow(10, -15) + " " + Math.pow(7, 77));
        // A digest over many arguments.
        for (int i = -2000; i <= 2000; i++) {
            double x = i * 0.0173;
            mix(StrictMath.sin(x)); mix(StrictMath.cos(x)); mix(Math.tan(x)); mix(Math.atan(x)); mix(Math.exp(x / 10)); mix(Math.sinh(x / 10)); mix(Math.cosh(x / 10)); mix(Math.tanh(x));
            mix(Math.cbrt(x)); mix(Math.expm1(x / 10));
            if (x > 0) { mix(Math.log(x)); mix(Math.log10(x)); mix(Math.log1p(x)); mix(Math.pow(x, 1.3)); mix(Math.pow(1.0 + x / 1000, 12.0)); }
            if (Math.abs(x) <= 1) { mix(Math.asin(x)); mix(Math.acos(x)); }
            mix(Math.atan2(x, 3.7)); mix(Math.hypot(x, 2.9));
        }
        System.out.println("digest=" + digest);
    }
}
