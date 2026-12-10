package cases.int_shifts_mixing;

public class Main {
    public static void main(String[] args) {
        int[] shifts = {-65, -64, -33, -32, -1, 0, 1, 31, 32, 33, 63, 64, 65, Integer.MIN_VALUE};
        int iv = 0x80000001;
        long lv = 0x8000000000000001L;
        for (int s : shifts) {
            System.out.println("i s=" + s + " <<=" + (iv << s) + " >>=" + (iv >> s) + " >>>=" + (iv >>> s));
            System.out.println("l s=" + s + " <<=" + (lv << s) + " >>=" + (lv >> s) + " >>>=" + (lv >>> s));
        }

        // int shifted by long, long shifted by int/byte/char
        long lshift = 33L;
        System.out.println("i<<l33: " + (1 << lshift) + " " + (iv >>> lshift));
        long lshiftNeg = -1L;
        System.out.println("i<<l-1: " + (1 << lshiftNeg) + " " + (iv >>> lshiftNeg));
        byte b = -1;
        short sh = -1;
        char c = 0x8000;
        System.out.println("b>>>1: " + (b >>> 1) + " sh>>>1: " + (sh >>> 1) + " c>>>1: " + (c >>> 1));
        System.out.println("b>>1: " + (b >> 1) + " sh>>1: " + (sh >> 1) + " c>>1: " + (c >> 1));
        System.out.println("c<<16: " + (c << 16) + " (char)(c<<1): " + (int)(char)(c << 1));

        // Constant shifts
        System.out.println("const: " + (-1 >>> 1) + " " + (-1L >>> 1) + " " + (-1 >>> -1) + " " + (1 << 32) + " " + (1L << 64));

        // Mixing int/long/char arithmetic
        char ch = 'A';
        int r1 = ch + 1;
        long r2 = ch + 10000000000L;
        char r3 = (char) (ch + 25);
        System.out.println("mix: " + r1 + " " + r2 + " " + r3);
        int big = 2000000000;
        long sum = big + big; // overflows in int BEFORE widening to long!
        long sumL = (long) big + big;
        System.out.println("overflow_before_widen: " + sum + " vs " + sumL);
    }
}
