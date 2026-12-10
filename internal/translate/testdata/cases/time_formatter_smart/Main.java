package cases.time_formatter_smart;

import java.time.LocalDate;
import java.time.LocalDateTime;
import java.time.LocalTime;
import java.time.OffsetDateTime;
import java.time.ZoneOffset;
import java.time.format.DateTimeFormatter;

/** Pattern formatters resolve in SMART style; the ISO constants are STRICT. */
public class Main {
    static void date(String pattern, String text) {
        try {
            LocalDate d = LocalDate.parse(text, DateTimeFormatter.ofPattern(pattern));
            System.out.println(pattern + " | " + text + " -> " + d);
        } catch (RuntimeException e) {
            System.out.println(pattern + " | " + text + " -> " + e.getClass().getSimpleName() + ": " + e.getMessage());
        }
    }

    static void time(String pattern, String text) {
        try {
            LocalTime d = LocalTime.parse(text, DateTimeFormatter.ofPattern(pattern));
            System.out.println(pattern + " | " + text + " -> " + d);
        } catch (RuntimeException e) {
            System.out.println(pattern + " | " + text + " -> " + e.getClass().getSimpleName() + ": " + e.getMessage());
        }
    }

    static void dateTime(String pattern, String text) {
        try {
            LocalDateTime d = LocalDateTime.parse(text, DateTimeFormatter.ofPattern(pattern));
            System.out.println(pattern + " | " + text + " -> " + d);
        } catch (RuntimeException e) {
            System.out.println(pattern + " | " + text + " -> " + e.getClass().getSimpleName() + ": " + e.getMessage());
        }
    }

    public static void main(String[] args) {
        // Day of month past the end of the month: clamped.
        date("yyyy-MM-dd", "2023-02-29");
        date("yyyy-MM-dd", "2024-02-29");
        date("yyyy-MM-dd", "2023-02-30");
        date("yyyy-MM-dd", "2023-02-31");
        date("yyyy-MM-dd", "2023-04-31");
        date("yyyy-MM-dd", "2023-06-31");
        date("yyyy-MM-dd", "2023-09-31");
        date("yyyy-MM-dd", "2023-11-31");
        date("yyyy-MM-dd", "2023-01-31");
        date("yyyy-MM-dd", "1900-02-29");
        date("yyyy-MM-dd", "2000-02-29");
        date("yyyy-MM-dd", "2100-02-29");
        // Out of range fields are errors with the field's message.
        date("yyyy-MM-dd", "2023-02-32");
        date("yyyy-MM-dd", "2023-02-00");
        date("yyyy-MM-dd", "2023-13-01");
        date("yyyy-MM-dd", "2023-00-10");
        date("yyyy-MM-dd", "0000-01-01");
        date("yyyy-MM-dd", "9999-12-31");
        date("yyyy-MM-dd", "2023-1-05");
        date("yyyy-MM-dd", "2023-01-5");
        date("yyyy-M-d", "2023-1-5");
        date("yyyy-M-d", "2023-12-31");
        date("yyyy-M-d", "2023-2-29");
        date("yyyy-M-d", "2023-02-29x");
        date("yyyy-M-d", "");
        date("dd/MM/yyyy", "29/02/2023");
        date("dd/MM/yyyy", "31/04/2023");
        date("dd/MM/yyyy", "28/02/2023");
        date("MM/dd/yyyy", "02/29/2023");
        date("MM/dd/yy", "02/29/23");
        date("MM/dd/yy", "02/29/24");
        date("yyMMdd", "230229");
        date("yyyyMMdd", "20230229");
        date("yyyyMMdd", "20231301");
        date("uuuu-MM-dd", "2023-02-29");
        date("uuuu-MM-dd", "-0001-02-29");
        date("d MMM yyyy", "31 Apr 2023");
        date("d MMMM yyyy", "30 February 2023");
        date("d MMMM yyyy", "5 march 2023");
        date("EEE, d MMM yyyy", "Wed, 1 Mar 2023");
        date("EEEE d MMMM yyyy", "Wednesday 1 March 2023");
        date("yyyy-MM-dd", "2023-02-28T10:00");
        date("yyyy/MM/dd", "2023-02-28");
        date("yyyy-MM-dd", "20230-02-28");
        date("yyyy-MM-dd", "223-02-28");
        // The ISO constants are STRICT.
        for (String t : new String[]{"2023-02-29", "2023-02-28", "2023-13-01", "2023-2-28", "2024-02-29"}) {
            try {
                System.out.println("ISO " + t + " -> " + LocalDate.parse(t));
            } catch (RuntimeException e) {
                System.out.println("ISO " + t + " -> " + e.getClass().getSimpleName() + ": " + e.getMessage());
            }
            try {
                System.out.println("ISO_LOCAL_DATE " + t + " -> " + LocalDate.parse(t, DateTimeFormatter.ISO_LOCAL_DATE));
            } catch (RuntimeException e) {
                System.out.println("ISO_LOCAL_DATE " + t + " -> " + e.getClass().getSimpleName() + ": " + e.getMessage());
            }
        }
        // Times.
        time("HH:mm:ss", "23:59:59");
        time("HH:mm:ss", "24:00:00");
        time("HH:mm:ss", "24:00:01");
        time("HH:mm:ss", "25:00:00");
        time("HH:mm:ss", "12:60:00");
        time("HH:mm:ss", "12:00:60");
        time("HH:mm", "12:30");
        time("H:m", "1:2");
        time("hh:mm a", "12:30 PM");
        time("hh:mm a", "12:30 AM");
        time("hh:mm a", "00:30 AM");
        time("hh:mm a", "13:30 PM");
        time("hh:mm a", "01:30 pm");
        time("h:mm a", "1:30 PM");
        time("HH:mm:ss.SSS", "10:11:12.345");
        time("HH:mm:ss.SSS", "10:11:12.34");
        time("HH:mm:ss.SSSSSS", "10:11:12.123456");
        time("HH:mm:ss.n", "10:11:12.5");
        dateTime("yyyy-MM-dd HH:mm:ss", "2023-02-29 24:00:00");
        dateTime("yyyy-MM-dd HH:mm:ss", "2023-02-28 24:00:00");
        dateTime("yyyy-MM-dd HH:mm:ss", "2023-02-31 23:59:59");
        dateTime("yyyy-MM-dd'T'HH:mm", "2024-02-29T10:15");
        dateTime("yyyy-MM-dd'T'HH:mm", "2023-02-29T25:15");
        dateTime("dd.MM.yyyy HH:mm", "31.04.2023 08:05");
        // Parsing a date with a time pattern, and the reverse.
        date("HH:mm", "10:15");
        time("yyyy-MM-dd", "2023-02-28");
        dateTime("yyyy-MM-dd", "2023-02-28");
        dateTime("HH:mm", "10:15");
        // Formatting.
        LocalDateTime ldt = LocalDateTime.of(2024, 2, 29, 13, 5, 9, 123456789);
        for (String p : new String[]{"yyyy-MM-dd", "dd/MM/yy", "d MMM yyyy", "EEEE, d MMMM yyyy", "HH:mm:ss.SSS", "hh:mm a", "h:mm a", "yyyy-MM-dd'T'HH:mm:ss.SSSSSSSSS", "D", "Q", "QQQ", "QQQQ", "uuuu", "yy", "y", "yyyyy", "M/d/yy", "L", "LLL", "LLLL", "a", "n", "SSS", "K", "k"}) {
            try {
                System.out.println(p + " -> " + DateTimeFormatter.ofPattern(p).format(ldt));
            } catch (RuntimeException e) {
                System.out.println(p + " -> " + e.getClass().getSimpleName() + ": " + e.getMessage());
            }
        }
        OffsetDateTime odt = OffsetDateTime.of(2024, 6, 15, 10, 0, 0, 0, ZoneOffset.ofHours(2));
        System.out.println(DateTimeFormatter.ofPattern("yyyy-MM-dd HH:mm").format(odt));
        System.out.println(DateTimeFormatter.ISO_DATE.format(odt));
        System.out.println(DateTimeFormatter.ISO_DATE.format(LocalDate.of(2024, 6, 15)));
        System.out.println(DateTimeFormatter.ISO_LOCAL_DATE.format(odt));
        System.out.println(LocalDate.parse("2024-06-15+02:00", DateTimeFormatter.ISO_DATE));
        System.out.println(LocalDate.parse("2024-06-15", DateTimeFormatter.ISO_DATE));
        System.out.println(LocalDate.parse("2024-06-15Z", DateTimeFormatter.ISO_DATE));
        try {
            System.out.println(LocalDate.parse("2024-06-15+02:00", DateTimeFormatter.ISO_LOCAL_DATE));
        } catch (RuntimeException e) {
            System.out.println(e.getClass().getSimpleName() + ": " + e.getMessage());
        }
        try {
            System.out.println(DateTimeFormatter.ISO_LOCAL_TIME.format(LocalDate.of(2024, 1, 1)));
        } catch (RuntimeException e) {
            System.out.println(e.getClass().getSimpleName() + ": " + e.getMessage());
        }
        try {
            System.out.println(DateTimeFormatter.ofPattern("HH:mm").format(LocalDate.of(2024, 1, 1)));
        } catch (RuntimeException e) {
            System.out.println(e.getClass().getSimpleName() + ": " + e.getMessage());
        }
        try {
            System.out.println(DateTimeFormatter.ofPattern("yyyy").format(LocalTime.of(1, 2)));
        } catch (RuntimeException e) {
            System.out.println(e.getClass().getSimpleName() + ": " + e.getMessage());
        }
    }
}
