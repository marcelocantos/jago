package cases.fp_tostring_magnitudes;

public class Main {
    public static void main(String[] args) {
        double[] ds = {
            0.0, -0.0, Double.NaN, Double.POSITIVE_INFINITY, Double.NEGATIVE_INFINITY,
            Double.MIN_VALUE, Double.MIN_NORMAL, Double.MAX_VALUE, -Double.MAX_VALUE,
            1e-4, 9.999999999999999e-4, 1e-3, 0.001, 0.0009999,
            1e6, 9999999.0, 9999999.5, 9999999.999999999, 1e7, 1e7 - 1,
            0.1, 0.2, 0.1 + 0.2, 0.3, 1.0 / 3.0, 1.0 / 7.0, 1.0 / 49.0 * 49.0,
            1e23, 1e-23, 1.2345678901234567e100, -1.2345678901234567e-100,
            Math.PI, 1.0000000000000002, 1e-308, 5e-324
        };
        for (int i = 0; i < ds.length; i++) {
            System.out.println("D[" + i + "]=" + Double.toString(ds[i]));
        }

        float[] fs = {
            0.0f, -0.0f, Float.NaN, Float.POSITIVE_INFINITY, Float.NEGATIVE_INFINITY,
            Float.MIN_VALUE, Float.MIN_NORMAL, Float.MAX_VALUE, -Float.MAX_VALUE,
            1e-4f, 1e-3f, 0.0009999f, 9999999.0f, 1e7f,
            0.1f, 0.2f, 0.1f + 0.2f, 1.0f / 3.0f, 1e20f, 1e-20f
        };
        for (int i = 0; i < fs.length; i++) {
            System.out.println("F[" + i + "]=" + Float.toString(fs[i]));
        }
    }
}
