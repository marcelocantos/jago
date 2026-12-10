package cases.str_format_flags;

public class Main {
    public static void main(String[] args) {
        // Argument indices and relative <
        System.out.println(String.format("%2$s-%1$d-%<04d-%s-%s", 7, "hi", "next"));
        System.out.println(String.format("%3$s %1$s %s %<s %2$s", "A", "B", "C"));

        // Every conversion
        System.out.println("bool: " + String.format("%b %B %b %b %b", null, true, false, 0, ""));
        System.out.println("hexhash: " + String.format("%h %H %h", null, "abc", 42));
        System.out.println("str: [" + String.format("%10s", "hi") + "] [" + String.format("%-10s", "hi") + "] [" + String.format("%.2s", "hello") + "] [" + String.format("%5.2S", "hello") + "] [" + String.format("%s", (Object) null) + "]");
        System.out.println("char: " + String.format("%c %C %c", 'a', 'z', 0x1F600));
        System.out.println("int: " + String.format("%d %+d % d %05d %,d %(d", 42, 42, 42, 42, 1234567, -42));
        System.out.println("oct/hex: " + String.format("%o %#o %x %#x %X %#X %08x", 255, 255, 255, 255, 255, 255, -1));
        System.out.println("pct: " + String.format("100%% done"));

        // Exceptions on bad format
        try {
            String.format("%d", "not-a-number");
        } catch (Throwable t) {
            System.out.println("badconv: " + t.getClass().getSimpleName());
        }
        try {
            String.format("%s %s", "only-one");
        } catch (Throwable t) {
            System.out.println("missing: " + t.getClass().getSimpleName());
        }
        try {
            String.format("%0-5d", 1);
        } catch (Throwable t) {
            System.out.println("badflags: " + t.getClass().getSimpleName());
        }
    }
}
