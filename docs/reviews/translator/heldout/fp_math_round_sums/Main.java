package cases.fp_math_round_sums;

public class Main {
    public static void main(String[] args) {
        double[] ds = {
            0.0, -0.0, 0.4, 0.5, 0.6, 1.5, 2.5,
            -0.4, -0.5, -0.6, -1.5, -2.5,
            0.49999999999999994, -0.5000000000000001,
            4503599627370495.5, // 2^52 - 0.5
            Double.NaN, Double.POSITIVE_INFINITY, Double.NEGATIVE_INFINITY,
            1e20, -1e20, (double) Long.MAX_VALUE, (double) Long.MIN_VALUE
        };
        for (int i = 0; i < ds.length; i++) {
            double d = ds[i];
            System.out.println("d[" + i + "]=" + d
                + " round=" + Math.round(d)
                + " rint=" + Math.rint(d)
                + " floor=" + Math.floor(d)
                + " ceil=" + Math.ceil(d));
        }

        float[] fs = {
            0.0f, -0.0f, 0.5f, -0.5f, 1.5f, -1.5f,
            0.49999997f, -0.50000006f,
            Float.NaN, Float.POSITIVE_INFINITY, Float.NEGATIVE_INFINITY,
            1e12f, -1e12f
        };
        for (int i = 0; i < fs.length; i++) {
            float f = fs[i];
            System.out.println("f[" + i + "]=" + f + " round=" + Math.round(f));
        }

        // Non-FMA multiplication + addition (Java does NOT fuse a*b+c)
        double a = 1.0 + Math.scalb(1.0, -52);
        double b = 1.0 + Math.scalb(1.0, -52);
        double c = -1.0 - Math.scalb(1.0, -51);
        double nonFma = a * b + c;
        System.out.println("nonFma=" + Double.doubleToLongBits(nonFma) + " " + nonFma);

        double x = 1.0 + 1e-16;
        double y = 1.0 - 1e-16;
        double z = -1.0;
        System.out.println("nonFma2=" + (x * y + z));

        // Strict sums
        double s = 0.0;
        for (int i = 1; i <= 1000; i++) {
            s += 1.0 / (i * i);
        }
        System.out.println("sum=" + s);
    }
}
