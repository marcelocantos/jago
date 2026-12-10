package cases.format_flags;

import java.math.BigDecimal;
import java.util.IllegalFormatException;

public class Main {
    static void bad(String fmt, Object... args) {
        try {
            System.out.println(String.format(fmt, args));
        } catch (IllegalFormatException e) {
            System.out.println(e.getClass().getSimpleName() + ": " + e.getMessage());
        }
    }

    public static void main(String[] args) {
        System.out.println(String.format("[%d][%5d][%-5d][%05d][%+d][%+d][% d][%,d][%(d][%x][%X][%#x][%o][%08.3f][%.0f][%10.2f][%-10.2f][%+.1f][%e][%.2E][%g]", 42, 42, 42, 42, 42, -42, 42, 1234567, -42, 255, 255, 255, 8, 3.14159, 2.5, 2.456, 2.456, 2.0, 12345.678, 0.000123, 0.0001234));
        System.out.println(String.format("[%s][%10s][%-10s][%.3s][%10.3s][%S][%c][%C][%b][%B][%n][%%][%h][%s][%s]", "str", "right", "left", "truncate", "both", "upper", 'c', 'c', true, null, "hi", null, new int[0].length).replace("\n", "\\n"));
        System.out.println(String.format("%2$s %1$s %2$s %<s %s %s", "a", "b") + " " + String.format("%1$d %1$x %1$o %1$c", 97) + " " + String.format("%s %s %s", 1, 2.5, 'c') + " " + String.format("%d %d %d %d", (byte) 1, (short) 2, 3L, new java.math.BigInteger("12345678901234567890")) + " " + String.format("%.2f %.2f %s", new BigDecimal("2.345"), 2.345f, new BigDecimal("1.10")) + " " + String.format("%,.2f|%,d|%,d", 1234567.891, -1234, 123) + " " + String.format("%b %b %b %b", "x", null, false, 0));
        System.out.println(String.format("%5s|%-5s|%5d|%-5d|%05d|%5.1f|%-7.2f|", "ab", "ab", -3, -3, -3, -1.25, 1.005) + String.format("%.3f %.3f %.1f %.1f %.0f %.0f %.0f", 1.0005, 2.0005, 0.25, 0.35, 0.5, 1.5, 2.5) + " " + String.format("%10.4e|%-12.2e|%g|%g|%.3g", 123456.789, -0.00012, 1e-5, 123456789.0, 0.000123456) + " " + String.format("%x %x %X %o", -1, 255L, -255L, -8) + " " + String.format("%08X %#o %#X", 48879, 8, 255) + " " + String.format("%s %s %s %s", Double.NaN, Double.POSITIVE_INFINITY, -0.0, Float.MIN_VALUE) + " " + String.format("%f %f %.1f", Double.NaN, Double.NEGATIVE_INFINITY, -0.04));
        bad("%d", "str");
        bad("%d", 1.5);
        bad("%f", 1);
        bad("%c", "str");
        bad("%s %s", "one");
        bad("%q", 1);
        bad("%", 1);
        bad("%-d", 1);
        bad("%+s", "x");
        bad("%.2d", 1);
        bad("%#d", 1);
        bad("%05s", "x");
        bad("%3$s", "a", "b");
        System.out.println("%d items".formatted(3) + " " + "%s=%s".formatted("k", "v") + " " + String.format("no args") + " " + String.format("%s", (Object) null) + " " + String.format("%10s|", (Object) null) + " " + String.format("%s %s", new Object[] {"x", "y"}) + " " + String.format("%d%%", 50) + " " + String.format("%3d|%-3d|%03d", 12345, 12345, 12345) + " " + String.format("Total: %,d bytes (%.1f%%)", 1536000, 12.345) + " " + String.valueOf(String.format("%tY", java.time.LocalDate.of(2024, 3, 9)).length()));
    }
}
