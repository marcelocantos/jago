package cases.time_iso_years;

import java.time.LocalDate;
import java.time.LocalDateTime;
import java.time.format.DateTimeFormatter;

/** ISO_LOCAL_DATE's year: four digits, or a sign and more; where it fails. */
public class Main {
    public static void main(String[] args) {
        String[] texts = {"2023-01-01", "0001-01-01", "0000-01-01", "-0001-01-01", "-0043-03-04", "+12345-01-01", "+1234-01-01",
                "12345-01-01", "123-01-01", "-123-01-01", "+123-01-01", "+999999999-12-31", "-999999999-01-01",
                "+1000000000-01-01", "-1000000000-01-01", "+9999999999-01-01", "+99999999999-01-01", "2023-1-01", "2023-01-1",
                "2023/01/01", "x", "", "-", "+", "2023-01-01x", "2023-01-01T10:00", " 2023-01-01", "2023-02-30", "2023-04-31",
                "2023-00-01", "2023-01-00", "2023-01-32", "２０２３-01-01"};
        for (String t : texts) {
            try {
                System.out.println("[" + t + "] -> " + LocalDate.parse(t) + " | " + LocalDate.parse(t, DateTimeFormatter.ISO_LOCAL_DATE));
            } catch (RuntimeException e) {
                System.out.println("[" + t + "] -> " + e.getClass().getSimpleName() + ": " + e.getMessage());
            }
        }
        for (String t : new String[]{"2023-01-01T10:15", "+12345-01-01T10:15:30.5", "12345-01-01T10:15", "2023-01-01 10:15", "2023-02-30T10:15"}) {
            try {
                System.out.println("[" + t + "] -> " + LocalDateTime.parse(t));
            } catch (RuntimeException e) {
                System.out.println("[" + t + "] -> " + e.getClass().getSimpleName() + ": " + e.getMessage());
            }
        }
    }
}
