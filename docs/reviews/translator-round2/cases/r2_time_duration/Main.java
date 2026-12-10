package cases.r2_time_duration;

import java.time.Duration;
import java.time.Instant;
import java.time.LocalDate;
import java.time.Period;
import java.time.temporal.ChronoUnit;

/** Duration and Period parsing, normalisation, Instant edges, ChronoUnit.between. */
public class Main {
    static String ex(Runnable r) {
        try { r.run(); return "ok"; }
        catch (Throwable t) {
            String m = t.getMessage();
            return t.getClass().getName() + ":" + (m == null ? "" : m);
        }
    }

    public static void main(String[] args) {
        System.out.println(Duration.parse("PT1H2M3.5S"));
        System.out.println(Duration.parse("PT-1S"));
        System.out.println(ex(() -> Duration.parse("P1D")));
        Period p = Period.parse("P1Y15M40D").normalized();
        System.out.println(p + " " + p.getYears() + " " + p.getMonths() + " " + p.getDays());
        System.out.println(Period.between(LocalDate.of(2020, 1, 31), LocalDate.of(2021, 3, 1)));
        Instant a = Instant.parse("2024-06-15T00:00:00Z");
        Instant b = a.plusSeconds(86400).plusNanos(1);
        System.out.println(b + " " + ChronoUnit.SECONDS.between(a, b) + " " + Duration.between(a, b));
        System.out.println(ex(() -> Instant.ofEpochSecond(Long.MAX_VALUE)));
        System.out.println("epoch " + Instant.EPOCH.minusSeconds(1));
        System.out.println(ex(() -> Instant.parse("999999999-01-01T00:00:00Z")));
        System.out.println(ChronoUnit.DAYS.between(LocalDate.of(2024, 2, 28), LocalDate.of(2024, 3, 1)));
        System.out.println(ChronoUnit.MONTHS.between(LocalDate.of(2020, 1, 31), LocalDate.of(2020, 2, 29)));
    }
}
