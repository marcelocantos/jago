package cases.int_division;

public class Main {
    static String div(int a, int b) {
        try {
            return a / b + "r" + a % b;
        } catch (ArithmeticException e) {
            return "AE(" + e.getMessage() + ")";
        }
    }

    static String divL(long a, long b) {
        try {
            return a / b + "r" + a % b;
        } catch (ArithmeticException e) {
            return "AE(" + e.getMessage() + ")";
        }
    }

    public static void main(String[] args) {
        int[] xs = {7, -7, 0, Integer.MIN_VALUE, Integer.MAX_VALUE, 1};
        int[] ys = {2, -2, 0, -1, 3, Integer.MIN_VALUE};
        StringBuilder sb = new StringBuilder();
        for (int x : xs) {
            for (int y : ys) {
                sb.append(div(x, y)).append(' ');
            }
        }
        System.out.println(sb);
        System.out.println(divL(Long.MIN_VALUE, -1) + " " + divL(-9, 4) + " " + divL(9, -4) + " " + divL(1, 0) + " " + divL(Long.MAX_VALUE, 2) + " " + divL(5, Long.MIN_VALUE));
        System.out.println(7 / 2 + " " + -7 / 2 + " " + 7 % -2 + " " + -7 % -2 + " " + 7.0 / 2 + " " + 7 / 2.0 + " " + 7 / 2 * 2.0 + " " + 1 / 3 * 3 + " " + 1.0 / 3 * 3 + " " + 10 % 3.5 + " " + -10 % 3.5 + " " + 5 / 0.0 + " " + -5 / 0.0 + " " + 0 / 0.0 + " " + 5 % 0.0 + " " + (1 / 3f) + " " + (char) ('a' + 5 / 2) + " " + ('a' + 5) / 2 + " " + (byte) (200 / 3) + " " + (short) (70000 / 2) + " " + 1_000_000 * 3 / 3 + " " + 1_000_000 * 3000 / 3000 + " " + 1_000_000L * 3000 / 3000);
        int a = 17;
        a /= 3;
        a %= 4;
        a *= -7;
        a /= 2;
        long l = 1L << 40;
        l /= 3;
        l %= 1000;
        byte b = 100;
        b /= 3;
        b += 100;
        short s = 1000;
        s *= 100;
        char c = 'z';
        c /= 2;
        double d = 9;
        d /= 2;
        d %= 2;
        int i = 9;
        i /= 2.5;
        int j = 10;
        j *= 1.5;
        int k = 7;
        k -= 0.5;
        System.out.println(a + " " + l + " " + b + " " + s + " " + (int) c + " " + d + " " + i + " " + j + " " + k);
        try {
            int zero = 0;
            int x = 5;
            x /= zero;
            System.out.println(x);
        } catch (ArithmeticException e) {
            System.out.println("compound: " + e.getMessage());
        }
        try {
            long zero = 0;
            System.out.println(5L % zero);
        } catch (ArithmeticException e) {
            System.out.println("long rem: " + e.getMessage());
        }
        try {
            Integer boxed = 0;
            System.out.println(10 / boxed);
        } catch (ArithmeticException e) {
            System.out.println("boxed: " + e.getMessage());
        }
        System.out.println(Math.floorDiv(-7, 2) + " " + Math.floorMod(-7, 2) + " " + Math.floorDiv(7, -2) + " " + Math.floorMod(7, -2) + " " + Math.floorDiv(-7L, 2L) + " " + Math.floorMod(-7L, 2) + " " + Math.floorDiv(Integer.MIN_VALUE, -1) + " " + Math.ceilDiv(7, 2) + " " + Math.ceilDiv(-7, 2) + " " + Math.abs(-7 % 3) + " " + Integer.remainderUnsigned(-7, 3));
    }
}
