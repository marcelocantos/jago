package cases.long_math;

public class Main {
    static long fact(int n) {
        return n <= 1 ? 1 : n * fact(n - 1);
    }

    public static void main(String[] args) {
        System.out.println(fact(20) + " " + fact(21) + " " + fact(25));
        long a = 0x7FFFFFFFFFFFFFFFL;
        long b = 0x8000000000000000L;
        System.out.println(a + " " + b + " " + (a + 1 == b) + " " + (b - 1 == a) + " " + (-b) + " " + Math.abs(b) + " " + (a * 2) + " " + (b / -1) + " " + (b % -1) + " " + (a >>> 60) + " " + (b >> 60) + " " + (b >>> 60) + " " + (1L << 63 == b));
        System.out.println(Long.toHexString(-1L) + " " + Long.toBinaryString(5L) + " " + Long.toString(255, 2) + " " + Long.parseLong("-9223372036854775808") + " " + Long.parseLong("7f", 16) + " " + Long.MAX_VALUE / 1000 + " " + Long.MIN_VALUE % 1000 + " " + Long.compare(1, 2) + " " + Long.signum(-5L) + " " + Long.bitCount(255L) + " " + Long.hashCode(1L << 32) + " " + Long.valueOf(42).hashCode());
        int i = (int) 3_000_000_000L;
        long widened = i;
        long mixed = Integer.MAX_VALUE + 1;
        long fixed = Integer.MAX_VALUE + 1L;
        long product = 100000 * 100000;
        long fixedProduct = 100000L * 100000;
        System.out.println(i + " " + widened + " " + mixed + " " + fixed + " " + product + " " + fixedProduct + " " + (int) fixedProduct + " " + (short) fixedProduct + " " + (byte) fixedProduct);
        for (String op : new String[] {"add", "sub", "mul", "int", "neg"}) {
            try {
                switch (op) {
                    case "add" -> System.out.println(Math.addExact(Long.MAX_VALUE, 1L));
                    case "sub" -> System.out.println(Math.subtractExact(Integer.MIN_VALUE, 1));
                    case "mul" -> System.out.println(Math.multiplyExact(1 << 20, 1 << 12));
                    case "int" -> System.out.println(Math.toIntExact(1L << 31));
                    default -> System.out.println(Math.multiplyExact(3_000_000_000L, 3L));
                }
            } catch (ArithmeticException e) {
                System.out.println(op + ": " + e.getMessage());
            }
        }
        long acc = 1;
        for (int k = 0; k < 70; k++) {
            acc = acc * 3 + k;
        }
        System.out.println(acc);
        int h = 17;
        for (char c : "hash me".toCharArray()) {
            h = 31 * h + c;
        }
        System.out.println(h + " " + (h >>> 16 ^ h) + " " + (h & 0xff) + " " + (h | 0xf0f0) + " " + (~h) + " " + (h << 5) + " " + (h >> 31) + " " + Integer.toHexString(h) + " " + Integer.bitCount(h) + " " + Integer.signum(h) + " " + Integer.toBinaryString(h & 0x3f));
        long l = 5;
        l += 3.7;
        l <<= 2;
        l ^= 0xFF;
        l >>= 1;
        int n = 10;
        n += 5L;
        n -= 2.9;
        System.out.println(l + " " + n + " " + (l > n) + " " + (l + n) + " " + (l * n / 7) + " " + (5 / 2 * 2.0) + " " + (5 / 2.0 * 2) + " " + (1 / 2 + 1 / 2.0));
        System.out.println(Integer.parseInt("+15") + Integer.parseInt("-0") + " " + Integer.valueOf(127).equals(127) + " " + Integer.MIN_VALUE / -1 + " " + Math.abs(Integer.MIN_VALUE) + " " + -Integer.MIN_VALUE + " " + Integer.MAX_VALUE * Integer.MAX_VALUE + " " + (Integer.MAX_VALUE + Integer.MAX_VALUE) + " " + (char) (Integer.MAX_VALUE) + (byte) Integer.MAX_VALUE);
    }
}
