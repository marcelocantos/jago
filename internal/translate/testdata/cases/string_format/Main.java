package cases.string_format;

public class Main {
    public static void main(String[] args) {
        System.out.println(String.format("%d items", 3));
        System.out.println(String.format("%5d|%-5d|%05d", 42, 42, 42));
        System.out.println(String.format("%,d", 1234567));
        System.out.println(String.format("%x %X %o", 255, 255, 8));
        System.out.println(String.format("%.2f", 3.14159));
        System.out.println(String.format("%.2f", 1.005));
        System.out.println(String.format("%.0f", 0.5));
        System.out.println(String.format("%.0f", 1.5));
        System.out.println(String.format("%10.3f|", 2.5));
        System.out.println(String.format("%-10s|%10s|", "left", "right"));
        System.out.println(String.format("%s %s %s", "a", null, 1.0));
        System.out.println(String.format("%b %b %c", true, null, 'x'));
        System.out.println(String.format("%e", 12345.678));
        System.out.println(String.format("%.3e", 0.00012345));
        System.out.println(String.format("%08.2f", -3.5));
        System.out.println(String.format("%+d %+d", 5, -5));
        System.out.println(String.format("%2$s %1$s", "world", "hello"));
        System.out.println(String.format("%%|%n").length());
        System.out.println(String.format("%s", new int[0].length));
        System.out.println(String.format("%d%%", 50));
        System.out.println(String.format("%.1f", 0.25));
        System.out.println(String.format("%.1f", 0.35));
        System.out.println(String.format("%,.2f", 1234567.891));
        System.out.println(String.format("%10s|", "héllo"));
        System.out.println(String.format("%S", "shout"));
        System.out.println(String.format("%d", 123456789012L));
        System.out.println(String.format("%x", -1));
        System.out.println(String.format("%x", -1L));
        System.out.println("%s=%d".formatted("k", 7));
        long id = 7;
        String name = "Ann";
        System.out.printf("User %d: %s%n", id, name);
        System.out.println(String.format("%.3f", 2.0 / 3));
        System.out.println(String.format("%5.1f%%", 12.345));
        try {
            String.format("%d", "x");
        } catch (java.util.IllegalFormatException e) {
            System.out.println(e.getClass().getName() + ": " + e.getMessage());
        }
        try {
            String.format("%s %s", "only");
        } catch (java.util.IllegalFormatException e) {
            System.out.println(e.getClass().getName() + ": " + e.getMessage());
        }
    }
}
