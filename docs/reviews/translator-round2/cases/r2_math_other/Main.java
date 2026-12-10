package cases.r2_math_other;

/** Math functions other than sin/cos, including inputs round 1 saw diverge. */
public class Main {
    static String bits(double d) { return Long.toHexString(Double.doubleToRawLongBits(d)); }
    static void both(String name, double m, double s) {
        System.out.println(name + " M=" + bits(m) + " S=" + bits(s));
    }

    public static void main(String[] args) {
        both("pow10", Math.pow(10, -3.5), StrictMath.pow(10, -3.5));
        both("powE", Math.pow(Math.E, 2.5), StrictMath.pow(Math.E, 2.5));
        both("powf", Math.pow(1.23456, 7.89), StrictMath.pow(1.23456, 7.89));
        both("powi", Math.pow(1.0001, 10000), StrictMath.pow(1.0001, 10000));
        both("log10", Math.log10(0.1), StrictMath.log10(0.1));
        both("exp", Math.exp(1.0), StrictMath.exp(1.0));
        both("tan", Math.tan(1.0), StrictMath.tan(1.0));
        both("cbrt", Math.cbrt(-8.0), StrictMath.cbrt(-8.0));
        both("log", Math.log(0.5), StrictMath.log(0.5));
        both("asin", Math.asin(0.5), StrictMath.asin(0.5));
        both("acos", Math.acos(0.5), StrictMath.acos(0.5));
        both("atan2", Math.atan2(-0.0, -1.0), StrictMath.atan2(-0.0, -1.0));
        both("sinh", Math.sinh(1.0), StrictMath.sinh(1.0));
        both("hypot", Math.hypot(3, 4), StrictMath.hypot(3, 4));
        both("expm1", Math.expm1(1e-10), StrictMath.expm1(1e-10));
        both("log1p", Math.log1p(1e-10), StrictMath.log1p(1e-10));
        System.out.println("abs " + Math.abs(Integer.MIN_VALUE));
        System.out.println("floorDiv " + Math.floorDiv(-5, 2) + " " + Math.floorDiv(5, -2));
        System.out.println("addExact " + Math.addExact(2, 3));
        try {
            System.out.println(Math.addExact(Integer.MAX_VALUE, 1));
        } catch (Throwable t) {
            System.out.println("addExact " + t.getClass().getName());
        }
        try {
            System.out.println(Math.toIntExact(1L << 40));
        } catch (Throwable t) {
            System.out.println("toInt " + t.getClass().getName());
        }
    }
}
