import java.io.*;
import java.math.*;
import java.nio.charset.StandardCharsets;
import java.time.*;
import java.util.*;

/**
 * Runs "format<TAB>arg<TAB>arg..." lines through String.format on the
 * JVM and prints the result or the exception. Arguments are typed:
 *   N null  I5 Integer  L5 Long  S5 Short  B5 Byte  D1.5 Double  F1.5 Float
 *   Dx:HEX Double.longBitsToDouble  Fx:HEX Float.intBitsToFloat
 *   BD1.50 BigDecimal  BI123 BigInteger  C:x Character  Cn65 Character(65)
 *   s:text String  Z:true Boolean  LD:2020-01-02  LDT:...  LT:...  ODT:...  ZDT:...  INS:...
 *   O:7 an object whose toString is Obj7 and hashCode 7
 * \UXXXX stands for a UTF-16 unit.
 */
public class P {
    static String esc(String s) {
        if (s == null) return "null";
        StringBuilder b = new StringBuilder("\"");
        for (int i = 0; i < s.length(); i++) {
            char c = s.charAt(i);
            if (c < 0x20 || c > 0x7e) b.append("\\u").append(Integer.toHexString(0x10000 | c).substring(1));
            else b.append(c);
        }
        return b.append('"').toString();
    }
    static String unesc(String s) {
        StringBuilder b = new StringBuilder();
        for (int i = 0; i < s.length(); i++) {
            char c = s.charAt(i);
            if (c == '\\' && i + 1 < s.length() && s.charAt(i + 1) == 'U') { b.append((char) Integer.parseInt(s.substring(i + 2, i + 6), 16)); i += 5; }
            else b.append(c);
        }
        return b.toString();
    }
    static class Obj {
        final int n; Obj(int n) { this.n = n; }
        public String toString() { return "Obj" + n; }
        public int hashCode() { return n; }
    }
    static Object arg(String a) {
        if (a.equals("N")) return null;
        if (a.startsWith("Dx:")) return Double.longBitsToDouble(Long.parseUnsignedLong(a.substring(3), 16));
        if (a.startsWith("Fx:")) return Float.intBitsToFloat((int) Long.parseUnsignedLong(a.substring(3), 16));
        if (a.startsWith("BD")) return new BigDecimal(a.substring(2));
        if (a.startsWith("BI")) return new BigInteger(a.substring(2));
        if (a.startsWith("LDT:")) return LocalDateTime.parse(a.substring(4));
        if (a.startsWith("LD:")) return LocalDate.parse(a.substring(3));
        if (a.startsWith("LT:")) return LocalTime.parse(a.substring(3));
        if (a.startsWith("ODT:")) return OffsetDateTime.parse(a.substring(4));
        if (a.startsWith("ZDT:")) return ZonedDateTime.parse(a.substring(4));
        if (a.startsWith("INS:")) return Instant.parse(a.substring(4));
        if (a.startsWith("s:")) return a.substring(2);
        if (a.startsWith("Z:")) return Boolean.valueOf(a.substring(2));
        if (a.startsWith("C:")) return Character.valueOf(a.charAt(2));
        if (a.startsWith("Cn")) return Character.valueOf((char) Integer.parseInt(a.substring(2)));
        if (a.startsWith("O:")) return new Obj(Integer.parseInt(a.substring(2)));
        char k = a.charAt(0);
        String v = a.substring(1);
        switch (k) {
            case 'I': return Integer.valueOf(v);
            case 'L': return Long.valueOf(v);
            case 'S': return Short.valueOf(v);
            case 'B': return Byte.valueOf(v);
            case 'D': return Double.valueOf(v);
            case 'F': return Float.valueOf(v);
        }
        throw new IllegalArgumentException(a);
    }
    public static void main(String[] a) throws Exception {
        BufferedReader r = new BufferedReader(new InputStreamReader(System.in, StandardCharsets.UTF_8));
        PrintStream out = new PrintStream(new FileOutputStream(FileDescriptor.out), false, "UTF-8");
        String line;
        while ((line = r.readLine()) != null) {
            if (line.isEmpty() || line.startsWith("#")) continue;
            String[] f = line.split("\t", -1);
            String fmt = unesc(f[0]);
            Object[] args = new Object[f.length - 1];
            for (int i = 1; i < f.length; i++) args[i - 1] = arg(unesc(f[i]));
            out.println("== " + esc(fmt) + " " + Arrays.toString(Arrays.copyOfRange(f, 1, f.length)));
            try {
                out.println("  -> " + esc(String.format(fmt, args)));
            } catch (Throwable t) {
                out.println("  !! " + t.getClass().getName() + ": " + esc(t.getMessage()));
            }
        }
        out.flush();
    }
}
