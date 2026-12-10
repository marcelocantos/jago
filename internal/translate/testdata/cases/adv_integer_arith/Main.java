package cases.adv_integer_arith;

// Integer arithmetic corners: overflow wraps, MIN_VALUE / -1, remainder
// signs, shifts masked to the type's width, char and byte promotion,
// narrowing of double to int and long with NaN and infinities.
public class Main {
    public static void main(String[] args) {
        int max = Integer.MAX_VALUE, min = Integer.MIN_VALUE;
        System.out.println((max + 1) + " " + (min / -1) + " " + (min % -1) + " " + Math.abs(min));
        System.out.println((-7 / 2) + " " + (-7 % 2) + " " + (7 % -2) + " " + Math.floorMod(-7, 2) + " " + Math.floorDiv(-7, 2));
        System.out.println((1 << 33) + " " + (1L << 65) + " " + (-1 >>> 28) + " " + (-1 >> 28) + " " + ((byte) -1 >>> 4));
        byte b = (byte) 200;
        short s = (short) 70000;
        char c = (char) -1;
        System.out.println(b + " " + s + " " + (int) c + " " + (b & 0xff));
        System.out.println((int) Double.NaN + " " + (int) 1e20 + " " + (long) -1e30 + " " + (int) -0.9 + " " + (char) 65.9);
        System.out.println(0.1 + 0.2 + " " + (float) 0.1 + " " + 1.0 / 0 + " " + -1.0 / 0 + " " + 0.0 / 0 + " " + (0.0 == -0.0) + " " + Double.compare(0.0, -0.0));
        long l = Long.MIN_VALUE;
        System.out.println((l - 1) + " " + Long.MIN_VALUE / -1 + " " + Math.negateExact(5));
        try { Math.addExact(max, 1); } catch (ArithmeticException e) { System.out.println(e.getMessage()); }
        int x = 5;
        x = x++ * 2 + x--;
        System.out.println(x);
    }
}
