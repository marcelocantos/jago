package cases.shifts_bits;

public class Main {
    public static void main(String[] args) {
        int i = 0x80000001;
        long l = 0x8000000000000001L;
        System.out.println((i << 1) + " " + (i >> 1) + " " + (i >>> 1) + " " + (i << 31) + " " + (i << 32) + " " + (i << 33) + " " + (i >> 35) + " " + (i >>> -1) + " " + (i << -31) + " " + (1 << 31) + " " + (1 << 32) + " " + (1L << 32) + " " + (1 << 63) + " " + (1L << 63) + " " + (1L << 64) + " " + (1L << 65));
        System.out.println((l << 1) + " " + (l >> 1) + " " + (l >>> 1) + " " + (l >> 63) + " " + (l >>> 63) + " " + (l >> 64) + " " + (l >>> 65) + " " + (l << -1) + " " + (-1L >>> 1) + " " + (-1 >>> 1) + " " + (-1 >> 31) + " " + (-1L >>> 32) + " " + ((int) (-1L >>> 32)));
        byte b = (byte) 0xF0;
        short s = (short) 0xF000;
        char c = 0xF000;
        System.out.println((b >> 2) + " " + (b >>> 2) + " " + (byte) (b >>> 2) + " " + (b << 2) + " " + (byte) (b << 2) + " " + (s >> 4) + " " + (s >>> 4) + " " + (short) (s >>> 4) + " " + (c >> 4) + " " + (c >>> 4) + " " + (c << 4) + " " + (char) (c << 4) + " " + (b & 0xFF) + " " + ((b & 0xFF) >>> 2) + " " + (s & 0xFFFF) + " " + (b | s) + " " + (b ^ c) + " " + (~b) + " " + (~c) + " " + (~s & 0xFF));
        b >>= 1;
        b >>>= 1;
        b <<= 3;
        s >>>= 20;
        c >>= 2;
        c <<= 1;
        int count = 33;
        long lc = 65;
        int shifted = 1 << count;
        long shiftedL = 1L << lc;
        int byLong = 1 << lc;
        int k = 5;
        k <<= 30;
        k >>= k;
        long m = -8;
        m >>>= 60;
        m <<= 62;
        System.out.println(b + " " + s + " " + (int) c + " " + shifted + " " + shiftedL + " " + byLong + " " + k + " " + m);
        int flags = 0;
        final int READ = 1, WRITE = 1 << 1, EXEC = 1 << 2;
        flags |= READ | EXEC;
        flags &= ~READ;
        flags ^= WRITE;
        boolean t = true, f = false;
        boolean x = t & f | t ^ f;
        x &= t;
        x |= f;
        x ^= t;
        System.out.println(flags + " " + ((flags & WRITE) != 0) + " " + ((flags & READ) != 0) + " " + Integer.toBinaryString(flags) + " " + x + " " + (t ^ t) + " " + (t & !f) + " " + (f | !t) + " " + (5 & 3) + " " + (5 | 3) + " " + (5 ^ 3) + " " + (~5) + " " + (-5 & 0xF) + " " + (0xFFL << 56 >>> 60) + " " + (0x0F0F & 0x00FF | 0xF000) + " " + (1 << 2 + 3) + " " + ((1 << 2) + 3) + " " + (8 >> 1 << 1 >>> 1) + " " + (-1 >>> 28 & 7));
        long packed = ((long) 0xCAFE << 32) | (0xBABEL << 16) | 0x42;
        int hi = (int) (packed >>> 32), mid = (int) (packed >>> 16) & 0xFFFF, lo = (int) packed & 0xFFFF;
        int rgb = 0xFF336699;
        System.out.println(Long.toHexString(packed) + " " + Integer.toHexString(hi) + " " + Integer.toHexString(mid) + " " + lo + " " + (rgb >>> 24) + " " + (rgb >> 24) + " " + ((rgb >> 16) & 0xFF) + " " + ((rgb >> 8) & 0xFF) + " " + (rgb & 0xFF) + " " + Integer.toHexString(rgb << 8 | rgb >>> 24) + " " + ((byte) rgb) + " " + ((short) rgb) + " " + ((char) rgb + 0) + " " + (rgb == (int) 4281558681L));
        int h = 0;
        for (int n = 0; n < 40; n++) {
            h = (h << 5) - h + n;
            h ^= h >>> 7;
        }
        long lh = 1125899906842597L;
        for (int n = 0; n < 20; n++) {
            lh = 31 * lh + n;
            lh ^= lh >>> 33;
            lh *= 0xff51afd7ed558ccdL;
        }
        System.out.println(h + " " + lh + " " + (h & (h - 1)) + " " + Integer.bitCount(h) + " " + Long.numberOfTrailingZeros(lh));
    }
}
