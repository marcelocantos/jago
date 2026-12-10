package cases.int_div_rem_edge;

public class Main {
    static int zeroInt() { return 0; }
    static long zeroLong() { return 0L; }
    static int negOneInt() { return -1; }
    static long negOneLong() { return -1L; }

    public static void main(String[] args) {
        // Division and remainder by zero
        try {
            int x = 10 / zeroInt();
            System.out.println("unreachable " + x);
        } catch (ArithmeticException e) {
            System.out.println("i/0: " + e.getClass().getName() + ": " + e.getMessage());
        }
        try {
            int x = 10 % zeroInt();
            System.out.println("unreachable " + x);
        } catch (ArithmeticException e) {
            System.out.println("i%0: " + e.getClass().getName() + ": " + e.getMessage());
        }
        try {
            long x = 10L / zeroLong();
            System.out.println("unreachable " + x);
        } catch (ArithmeticException e) {
            System.out.println("l/0: " + e.getClass().getName() + ": " + e.getMessage());
        }
        try {
            long x = 10L % zeroLong();
            System.out.println("unreachable " + x);
        } catch (ArithmeticException e) {
            System.out.println("l%0: " + e.getClass().getName() + ": " + e.getMessage());
        }
        // Literal zero divisor
        try {
            int x = 1 / 0;
            System.out.println(x);
        } catch (ArithmeticException e) {
            System.out.println("lit/0: " + e.getMessage());
        }

        // MIN_VALUE / -1 and MIN_VALUE % -1
        int imin = Integer.MIN_VALUE;
        int m1 = negOneInt();
        System.out.println("imin/-1: " + (imin / m1));
        System.out.println("imin%-1: " + (imin % m1));
        int ic = Integer.MIN_VALUE;
        ic /= m1;
        System.out.println("imin/=-1: " + ic);
        ic = Integer.MIN_VALUE;
        ic %= m1;
        System.out.println("imin%=-1: " + ic);

        long lmin = Long.MIN_VALUE;
        long lm1 = negOneLong();
        System.out.println("lmin/-1: " + (lmin / lm1));
        System.out.println("lmin%-1: " + (lmin % lm1));
        long lc = Long.MIN_VALUE;
        lc /= lm1;
        System.out.println("lmin/=-1: " + lc);
        lc = Long.MIN_VALUE;
        lc %= lm1;
        System.out.println("lmin%=-1: " + lc);

        // Signed division and remainder signs
        int[] nums = {7, -7, 0, 1, -1};
        int[] dens = {3, -3, 1, -1};
        for (int n : nums) {
            for (int d : dens) {
                System.out.println(n + "/" + d + "=" + (n / d) + " rem=" + (n % d));
            }
        }
    }
}
