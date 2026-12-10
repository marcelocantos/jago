package cases.time_formatter_parse;

import java.time.*;
import java.time.format.*;

public class Main {
    public static void main(String[] args) {
        LocalDateTime ldt = LocalDateTime.of(2024, 2, 29, 14, 5, 9, 123_000_000);
        OffsetDateTime odt = ldt.atOffset(ZoneOffset.ofHoursMinutes(5, 30));

        System.out.println("ISO_LOCAL_DATE=" + DateTimeFormatter.ISO_LOCAL_DATE.format(ldt));
        System.out.println("ISO_LOCAL_DATE_TIME=" + DateTimeFormatter.ISO_LOCAL_DATE_TIME.format(ldt));
        System.out.println("ISO_OFFSET_DATE_TIME=" + DateTimeFormatter.ISO_OFFSET_DATE_TIME.format(odt));
        System.out.println("BASIC_ISO_DATE=" + DateTimeFormatter.BASIC_ISO_DATE.format(ldt));

        DateTimeFormatter f1 = DateTimeFormatter.ofPattern("dd/MM/yyyy HH:mm:ss.SSS");
        String s1 = ldt.format(f1);
        System.out.println("pat1=" + s1 + " parsed=" + LocalDateTime.parse(s1, f1));

        DateTimeFormatter f2 = DateTimeFormatter.ofPattern("yyyy-MM-dd'T'HH:mm:ssXXX");
        String s2 = odt.format(f2);
        System.out.println("pat2=" + s2 + " parsed=" + OffsetDateTime.parse(s2, f2));

        DateTimeFormatter f3 = DateTimeFormatter.ofPattern("EEE, MMM d, yyyy hh:mm a");
        System.out.println("pat3=" + ldt.format(f3));

        // Parsing invalid inputs and DateTimeParseException messages
        String[] badDates = {"not-a-date", "2023-02-29", "2023-13-01", "2023-04-31"};
        for (String b : badDates) {
            try {
                LocalDate ld = LocalDate.parse(b);
                System.out.println("parsed(" + b + ")=" + ld);
            } catch (DateTimeParseException e) {
                System.out.println("bad(" + b + "): " + e.getClass().getSimpleName() + " idx=" + e.getErrorIndex() + " msg=" + e.getMessage());
            }
        }
        // Pattern parse of 2023-02-29 (SMART resolver clamps to 2023-02-28!)
        DateTimeFormatter df = DateTimeFormatter.ofPattern("yyyy-MM-dd");
        System.out.println("smart 2023-02-29=" + LocalDate.parse("2023-02-29", df));
    }
}
