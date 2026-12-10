package cases.r2_time_smart;

import java.time.LocalDate;
import java.time.format.DateTimeFormatter;

/** ofPattern is SMART; ISO_LOCAL_DATE is STRICT. */
public class Main {
    static String ex(Runnable r) {
        try { r.run(); return "ok"; }
        catch (Throwable t) {
            String m = t.getMessage();
            return t.getClass().getName() + ":" + (m == null ? "" : m);
        }
    }

    public static void main(String[] args) {
        DateTimeFormatter f = DateTimeFormatter.ofPattern("yyyy-MM-dd");
        System.out.println("feb " + LocalDate.parse("2023-02-29", f));
        System.out.println("apr " + LocalDate.parse("2024-04-31", f));
        System.out.println("leap " + LocalDate.parse("2024-02-29", f));
        System.out.println("ok " + LocalDate.parse("2024-06-15", f));
        System.out.println("iso " + ex(() -> LocalDate.parse("2023-02-29")));
        System.out.println("bad " + ex(() -> LocalDate.parse("2024-13-01", f)));
    }
}
