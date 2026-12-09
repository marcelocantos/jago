package cases.float_double;

public class Main {
    public static void main(String[] args) {
        double[] values = {0.0, -0.0, 1.0, 100.0, 1e7, 1.0E-3, 9.999999e6, 1.0E-4, 123456789.123, 0.1 + 0.2, 1.0 / 3, 2.0 / 3, 1e21, 1e-7, Double.MAX_VALUE, Double.MIN_VALUE, Double.NaN, Double.POSITIVE_INFINITY, -1.0 / 0, 4.35, 0.5, 5e-324, 1.7976931348623157E308, 100.0 / 3};
        for (double v : values) {
            System.out.print(v + " ");
        }
        System.out.println();
        float[] floats = {0.1f, 1.0f / 3, 16777217f, 3.4e38f, 1e-45f, 0.1f + 0.2f, 1e10f, 123456.789f, (float) 0.1, 33.333332f};
        for (float v : floats) {
            System.out.print(v + " ");
        }
        System.out.println();
        System.out.println((0.1 + 0.2 == 0.3) + " " + (0.1f + 0.2f == 0.3f) + " " + (float) 0.1 + " " + (double) 0.1f + " " + (0.1f == 0.1) + " " + (long) 1e19 + " " + (int) Float.NaN + " " + (int) 3.9999999999999999 + " " + (long) -0.9);
        System.out.println(Double.NaN == Double.NaN);
        double nan = 0.0 / 0.0;
        System.out.println((nan != nan) + " " + (nan < 1) + " " + (nan > 1) + " " + Double.isNaN(nan) + " " + Double.compare(nan, 1.0) + " " + Double.compare(0.0, -0.0) + " " + (0.0 == -0.0) + " " + Math.min(0.0, -0.0) + " " + Math.max(-0.0, 0.0) + " " + Math.max(nan, 1.0));
        System.out.println(Math.sqrt(2) + " " + Math.pow(2, 10) + " " + Math.pow(2, 0.5) + " " + Math.abs(-2.5) + " " + Math.floor(-2.5) + " " + Math.ceil(-2.5) + " " + Math.round(-2.5) + " " + Math.round(2.5) + " " + Math.round(2.4f) + " " + Math.rint(2.5) + " " + Math.rint(3.5) + " " + Math.signum(-3.0) + " " + Math.hypot(3, 4));
        System.out.println(Math.round(0.49999999999999994) + " " + Math.round(Long.MAX_VALUE + 0.0) + " " + Math.round(Double.NaN) + " " + Math.round(-0.5) + " " + Math.floorDiv(-7, 2) + " " + Math.floorMod(-7, 2) + " " + Math.floorMod(7, -2) + " " + (-7 / 2) + " " + (-7 % 2));
        double x = 1e308 * 10;
        double y = -1e308 * 10;
        System.out.println(x + " " + y + " " + (x + y) + " " + (x - x) + " " + 1 / x + " " + 0 * x + " " + Math.sqrt(-1) + " " + 5.0 % 0 + " " + 5 % 3.5 + " " + -5.5 % 2);
        float fsum = 0;
        for (int i = 0; i < 10; i++) {
            fsum += 0.1f;
        }
        double dsum = 0;
        for (int i = 0; i < 10; i++) {
            dsum += 0.1;
        }
        System.out.println(fsum + " " + dsum + " " + (fsum == 1.0f) + " " + (float) dsum + " " + (dsum * 3 + 0.3) + " " + (1.1 * 1.1 + 0.1) + " " + (float) (1.1f * 1.1f + 0.1f));
        long big = 9007199254740993L;
        double lost = big;
        float flost = big;
        int n = 16777217;
        float fn = n;
        System.out.println(lost + " " + (long) lost + " " + flost + " " + fn + " " + (int) fn + " " + (double) Long.MAX_VALUE + " " + (float) Integer.MAX_VALUE + " " + (int) 2147483648.0 + " " + (byte) 255.9 + " " + (short) -40000.5 + " " + (char) 65.7);
        System.out.println(Double.toString(1.0E10) + " " + Double.parseDouble("  1.5e2 ") + " " + Double.valueOf("0x1p3") + " " + Float.parseFloat("1.1") + " " + Double.parseDouble("1.1f") + " " + Double.hashCode(1.5) + " " + Double.doubleToLongBits(1.0) + " " + Float.floatToIntBits(1.0f) + " " + Double.longBitsToDouble(4614253070214989087L));
        double d = 10;
        d /= 4;
        d *= 3;
        d -= 0.5;
        d %= 3;
        d++;
        float f = 7;
        f /= 2;
        f += 0.25;
        System.out.println(d + " " + f + " " + (d > f) + " " + (float) d + " " + (d + f) + " " + (int) (d * f));
    }
}
