package cases.r2_fmt_flags;

/** Width, precision, grouping, hex of negatives, %b, %c, %n and %%. */
public class Main {
    public static void main(String[] args) {
        System.out.println(String.format("[%5d][%-5d][%05d]", 42, 42, 42));
        System.out.println(String.format("[%.3s][%8.3f][%+.2f]", "abcdef", 1.5, -2.0));
        System.out.println(String.format("%,d %,d", 1234567, -1234567));
        System.out.println(String.format("%x %X %x %x", -1, -1, Integer.valueOf(-2), Long.valueOf(-1)));
        System.out.println(String.format("%b %b %b %b %B", true, false, "x", (Object) null, true));
        System.out.println(String.format("%c %c", 'A', 66));
        System.out.print(String.format("a%nb%%c"));
        System.out.println("<");
        System.out.println(String.format("%x", new java.math.BigInteger("-255")));
        System.out.println(String.format("%c", 0x1F600));
    }
}
