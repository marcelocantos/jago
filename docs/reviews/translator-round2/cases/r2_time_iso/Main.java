package cases.r2_time_iso;

import java.time.LocalDate;
import java.time.OffsetDateTime;
import java.time.ZoneOffset;
import java.time.format.DateTimeFormatter;

/** ISO_DATE and BASIC_ISO_DATE keep the offset. */
public class Main {
    static String ex(Runnable r) {
        try { r.run(); return "ok"; }
        catch (Throwable t) {
            String m = t.getMessage();
            return t.getClass().getName() + ":" + (m == null ? "" : m);
        }
    }

    public static void main(String[] args) {
        OffsetDateTime odt = OffsetDateTime.of(2024, 6, 15, 10, 30, 0, 0, ZoneOffset.ofHours(2));
        System.out.println("date " + DateTimeFormatter.ISO_DATE.format(odt));
        System.out.println("basic " + DateTimeFormatter.BASIC_ISO_DATE.format(odt));
        System.out.println("local " + ex(() -> DateTimeFormatter.ISO_LOCAL_DATE.format(odt)));
        System.out.println("parse " + LocalDate.parse("2024-06-15+02:00", DateTimeFormatter.ISO_DATE));
        System.out.println("parseZ " + LocalDate.parse("20240615Z", DateTimeFormatter.BASIC_ISO_DATE));
        OffsetDateTime back = OffsetDateTime.parse("2024-06-15T10:30:00+02:00");
        System.out.println("odt " + back + " " + back.getOffset());
    }
}
