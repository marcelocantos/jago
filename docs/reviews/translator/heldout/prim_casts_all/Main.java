package cases.prim_casts_all;

public class Main {
    static void showDouble(String label, double d) {
        System.out.println(label
            + " -> b=" + (byte) d
            + " s=" + (short) d
            + " c=" + (int) (char) d
            + " i=" + (int) d
            + " l=" + (long) d
            + " f=" + (float) d);
    }

    static void showFloat(String label, float f) {
        System.out.println(label
            + " -> b=" + (byte) f
            + " s=" + (short) f
            + " c=" + (int) (char) f
            + " i=" + (int) f
            + " l=" + (long) f
            + " d=" + (double) f);
    }

    public static void main(String[] args) {
        double[] ds = {
            0.0, -0.0, 1.9, -1.9, 127.9, 128.0, -128.0, -129.0,
            32767.0, 32768.0, 65535.0, 65536.0,
            2147483647.0, 2147483648.0, -2147483648.0, -2147483649.0,
            1e20, -1e20, Double.MAX_VALUE, -Double.MAX_VALUE,
            Double.NaN, Double.POSITIVE_INFINITY, Double.NEGATIVE_INFINITY
        };
        for (int i = 0; i < ds.length; i++) {
            showDouble("d[" + i + "]=" + ds[i], ds[i]);
        }

        float[] fs = {
            0.0f, -0.0f, 1.9f, -1.9f, 2147483648.0f, -2147483648.0f,
            1e20f, -1e20f, Float.MAX_VALUE, Float.NaN, Float.POSITIVE_INFINITY, Float.NEGATIVE_INFINITY
        };
        for (int i = 0; i < fs.length; i++) {
            showFloat("f[" + i + "]=" + fs[i], fs[i]);
        }

        // Integer narrowing and sign/zero extension pairs
        byte[] bs = {-128, -1, 0, 1, 127};
        for (byte b : bs) {
            System.out.println("byte " + b + " -> s=" + (short) b + " c=" + (int)(char) b + " i=" + (int) b + " l=" + (long) b + " f=" + (float) b + " d=" + (double) b);
        }
        char[] cs = {0, 127, 128, 32767, 32768, 65535};
        for (char c : cs) {
            System.out.println("char " + (int) c + " -> b=" + (byte) c + " s=" + (short) c + " i=" + (int) c + " l=" + (long) c);
        }
        long[] ls = {Long.MIN_VALUE, -1L, 0L, 65536L, Integer.MAX_VALUE + 1L, Long.MAX_VALUE};
        for (long l : ls) {
            System.out.println("long " + l + " -> b=" + (byte) l + " s=" + (short) l + " c=" + (int)(char) l + " i=" + (int) l + " f=" + (float) l + " d=" + (double) l);
        }
    }
}
