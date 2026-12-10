package cases.r2_fmt_formattable;

import java.util.Formattable;
import java.util.Formatter;

/** %s on a Formattable must call formatTo, not toString. */
public class Main {
    static class F implements Formattable {
        public void formatTo(Formatter fmt, int flags, int width, int precision) {
            fmt.format("FMT");
        }
        public String toString() { return "TS"; }
    }

    public static void main(String[] args) {
        System.out.println(String.format("%s", new F()));
        System.out.println(String.format("%S", new F()));
    }
}
