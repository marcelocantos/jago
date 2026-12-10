package cases.int_math_radix;

public class Main {
    public static void main(String[] args) {
        // Math.floorMod and floorDiv
        int[][] ipairs = {
            {7, 3}, {-7, 3}, {7, -3}, {-7, -3},
            {0, 3}, {0, -3}, {Integer.MIN_VALUE, -1}, {Integer.MIN_VALUE, 3}, {Integer.MAX_VALUE, -3}
        };
        for (int[] p : ipairs) {
            System.out.println("if(" + p[0] + "," + p[1] + ") div=" + Math.floorDiv(p[0], p[1]) + " mod=" + Math.floorMod(p[0], p[1]));
        }
        try {
            Math.floorMod(5, 0);
        } catch (ArithmeticException e) {
            System.out.println("floorMod/0: " + e.getMessage());
        }
        long[][] lpairs = {
            {7L, 3L}, {-7L, 3L}, {7L, -3L}, {-7L, -3L},
            {Long.MIN_VALUE, -1L}, {Long.MIN_VALUE, 7L}
        };
        for (long[] p : lpairs) {
            System.out.println("lf(" + p[0] + "," + p[1] + ") div=" + Math.floorDiv(p[0], p[1]) + " mod=" + Math.floorMod(p[0], p[1]));
        }

        // Binary / Hex / Octal strings of negatives
        int[] ivs = {0, 1, -1, -42, Integer.MIN_VALUE, Integer.MAX_VALUE};
        for (int v : ivs) {
            System.out.println("i=" + v
                + " bin=" + Integer.toBinaryString(v)
                + " hex=" + Integer.toHexString(v)
                + " oct=" + Integer.toOctalString(v)
                + " nlz=" + Integer.numberOfLeadingZeros(v)
                + " ntz=" + Integer.numberOfTrailingZeros(v)
                + " bc=" + Integer.bitCount(v)
                + " rotL5=" + Integer.rotateLeft(v, 5));
        }
        long[] lvs = {0L, 1L, -1L, -42L, Long.MIN_VALUE, Long.MAX_VALUE};
        for (long v : lvs) {
            System.out.println("l=" + v
                + " bin=" + Long.toBinaryString(v)
                + " hex=" + Long.toHexString(v)
                + " oct=" + Long.toOctalString(v)
                + " nlz=" + Long.numberOfLeadingZeros(v)
                + " bc=" + Long.bitCount(v));
        }
        System.out.println("udiv: " + Integer.divideUnsigned(-1, 2) + " " + Integer.remainderUnsigned(-1, 3));
        System.out.println("ludiv: " + Long.divideUnsigned(-1L, 2L) + " " + Long.remainderUnsigned(-1L, 3L));
    }
}
