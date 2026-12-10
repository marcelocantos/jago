package cases.conversions;

public class Main {
    public static void main(String[] args) {
        double[] ds = {0.0, -0.0, 0.5, -0.5, 0.99, 1.5, -1.5, 127.9, 128.0, -128.9, -129.0, 32767.5, 65535.9, 65536.0, 2147483647.0, 2147483648.0, -2147483649.0, 9.223372036854776E18, -9.3E18, 1e30, -1e30, Double.NaN, Double.POSITIVE_INFINITY, Double.NEGATIVE_INFINITY, Double.MIN_VALUE};
        for (double d : ds) {
            System.out.print((int) d + "," + (long) d + "," + (short) d + "," + (byte) d + "," + (int) (char) d + "," + (float) d + " ");
        }
        System.out.println();
        float[] fs = {0.5f, -1.9f, 1e10f, -1e10f, Float.NaN, Float.POSITIVE_INFINITY, 16777216f, 16777217f, 3.4e38f, 1e-45f};
        for (float f : fs) {
            System.out.print((int) f + "," + (long) f + "," + (double) f + "," + (byte) f + "," + (char) f + 0 + " ");
        }
        System.out.println();
        long[] ls = {0, -1, 127, 128, 255, 256, 32768, 65535, 65536, 2147483647L, 2147483648L, -2147483649L, 1L << 53, (1L << 53) + 1, Long.MAX_VALUE, Long.MIN_VALUE, 0x1_0000_0001L};
        for (long l : ls) {
            System.out.print((int) l + "," + (short) l + "," + (byte) l + "," + (int) (char) l + "," + (float) l + "," + (double) l + " ");
        }
        System.out.println();
        int[] is = {0, -1, 127, 128, -129, 255, 256, 65535, 65536, 16777217, Integer.MAX_VALUE, Integer.MIN_VALUE, 'A', 0x1F600};
        for (int i : is) {
            System.out.print((byte) i + "," + (short) i + "," + (int) (char) i + "," + (float) i + "," + (double) i + "," + (long) i + " ");
        }
        System.out.println();
        byte b = -1;
        short s = -1;
        char c = '￿';
        int fromByte = b, fromShort = s, fromChar = c;
        long wideB = b, wideC = c;
        float fb = b;
        double dc = c;
        char fromB = (char) b;
        short fromC = (short) c;
        byte fromS = (byte) s;
        System.out.println(fromByte + " " + fromShort + " " + fromChar + " " + wideB + " " + wideC + " " + fb + " " + dc + " " + (int) fromB + " " + fromC + " " + fromS + " " + (b == s) + " " + (b == c) + " " + (s == c) + " " + (c == 65535) + " " + ((char) b == c) + " " + (b + c) + " " + (b * s) + " " + (c + c) + " " + (char) (c + 1) + (int) (char) (c + 2));
        int i = 1_234_567_890;
        float f = i;
        long l = 9_007_199_254_740_993L;
        double d = l;
        float lf = l;
        System.out.println(f + " " + (int) f + " " + (i - (int) f) + " " + d + " " + (long) d + " " + (l - (long) d) + " " + lf + " " + (long) lf + " " + (double) f + " " + (float) 0.1 + " " + (double) 0.1f + " " + ((float) 0.1 == 0.1f) + " " + (0.1f == 0.1) + " " + ((double) (float) 1e40) + " " + (float) 1e-50 + " " + (float) Double.MAX_VALUE + " " + (int) 1e10f + " " + (long) 1e19f + " " + (int) -0.0f + " " + 1.0f / (int) -0.0f);
        short sum = (short) (s + 1);
        byte narrowed = (byte) (b * 2 + 300);
        char shifted = (char) (c >> 4);
        final int constant = 100;
        byte fromConstant = constant;
        char fromLiteral = 65;
        short viaConst = 'a' + 1;
        float mixed = 1 + 2L + 3.0f;
        double promoted = 1 + 2L + 3.0f + 4.0;
        long intTimesInt = 100_000 * 100_000;
        long longTimesInt = 100_000L * 100_000;
        double intDiv = 1 / 2 + 1 / 2.0 + 1f / 2;
        System.out.println(sum + " " + narrowed + " " + (int) shifted + " " + fromConstant + " " + fromLiteral + " " + viaConst + " " + mixed + " " + promoted + " " + intTimesInt + " " + longTimesInt + " " + intDiv + " " + ('a' + 'b') + " " + (char) ('a' + 'b') + " " + ('a' + 1.5) + " " + (1 + 'a' + "b") + " " + ("b" + 'a' + 1) + " " + (b + "") + (c + "").length());
        Object o = 42;
        Object lo = 42L;
        Object co = 'x';
        Object fo = 1.5f;
        long unboxedWiden = (Integer) o;
        double unboxedD = (Integer) o;
        int fromChar2 = (Character) co;
        double fromFloat = (Float) fo;
        Number num = (Number) lo;
        try {
            Long bad = (Long) o;
            System.out.println(bad);
        } catch (ClassCastException e) {
            System.out.println("Integer is not Long");
        }
        try {
            int bad = (Integer) lo;
            System.out.println(bad);
        } catch (ClassCastException e) {
            System.out.println("Long is not Integer");
        }
        System.out.println(unboxedWiden + " " + unboxedD + " " + fromChar2 + " " + fromFloat + " " + num.intValue() + " " + num.doubleValue() + " " + ((Number) co.hashCode()).byteValue() + " " + Integer.valueOf(300).byteValue() + " " + Double.valueOf(3.99).intValue() + " " + Double.valueOf(-3.99).longValue() + " " + Long.valueOf(1L << 40).intValue() + " " + Float.valueOf(1e10f).intValue() + " " + Integer.valueOf(-1).shortValue() + " " + Short.valueOf((short) 300).byteValue() + " " + Double.valueOf(Double.NaN).intValue() + " " + Byte.valueOf((byte) -1).doubleValue());
    }
}
