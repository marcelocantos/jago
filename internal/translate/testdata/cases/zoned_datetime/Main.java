package cases.zoned_datetime;

import java.time.Clock;
import java.time.DateTimeException;
import java.time.Duration;
import java.time.Instant;
import java.time.LocalDate;
import java.time.LocalDateTime;
import java.time.LocalTime;
import java.time.Period;
import java.time.ZoneId;
import java.time.ZoneOffset;
import java.time.ZonedDateTime;
import java.time.format.DateTimeFormatter;
import java.time.temporal.ChronoUnit;
import java.util.ArrayList;
import java.util.List;
import java.util.function.Supplier;

// Region time zones and ZonedDateTime: offsets before 1970 and far in
// the future, gaps and overlaps, the length of a day across a change,
// conversions between zones, and the exceptions of ZoneId.of.
public class Main {
    static String attempt(Supplier<Object> s) {
        try {
            return String.valueOf(s.get());
        } catch (RuntimeException e) {
            return e.getClass().getName() + ": " + e.getMessage();
        }
    }

    static ZonedDateTime z(String ldt, String zone) {
        return LocalDateTime.parse(ldt).atZone(ZoneId.of(zone));
    }

    public static void main(String[] args) {
        // the zone ids and their classes
        ZoneId paris = ZoneId.of("Europe/Paris");
        System.out.println(paris + " " + paris.getId() + " " + paris.getClass().getSimpleName() + " " + paris.equals(ZoneId.of("Europe/Paris")) + " " + (paris.hashCode() == "Europe/Paris".hashCode()) + " " + paris.equals(ZoneId.of("Europe/Berlin")));
        System.out.println(ZoneId.of("UTC") + " " + ZoneId.of("GMT").getClass().getSimpleName() + " " + ZoneId.of("Z").getClass().getSimpleName() + " " + ZoneId.of("+05:30") + " " + ZoneId.of("UTC+2") + " " + ZoneId.of("Etc/GMT+5") + " " + ZoneId.of("Etc/UTC"));
        System.out.println(attempt(() -> ZoneId.of("Europe/Nowhere")) + " | " + attempt(() -> ZoneId.of("europe/paris")) + " | " + attempt(() -> ZoneId.of("Europe/Par is")) + " | " + attempt(() -> ZoneId.of("")) + " | " + attempt(() -> ZoneId.of("X")) + " | " + attempt(() -> ZoneId.of("1abc")));

        // offsets in force: now, before 1970, far in the future
        String[] zones = {"Europe/Paris", "America/New_York", "Asia/Kolkata", "Asia/Kathmandu", "Australia/Lord_Howe", "Pacific/Chatham", "Europe/Dublin", "Africa/Casablanca", "America/St_Johns", "Pacific/Apia", "Asia/Tokyo"};
        Instant[] probes = {
            Instant.parse("1850-01-01T00:00:00Z"), Instant.parse("1900-06-15T12:00:00Z"), Instant.parse("1944-08-20T12:00:00Z"),
            Instant.parse("1969-12-31T23:59:59Z"), Instant.parse("1970-01-01T00:00:00Z"), Instant.parse("1985-07-01T12:00:00Z"),
            Instant.parse("2011-12-30T12:00:00Z"), Instant.parse("2024-01-15T12:00:00Z"), Instant.parse("2024-07-15T12:00:00Z"),
            Instant.parse("2037-12-31T23:59:59Z"), Instant.parse("2038-07-01T00:00:00Z"), Instant.parse("2100-03-28T12:00:00Z"),
            Instant.parse("2500-07-01T12:00:00Z"), Instant.parse("9999-07-01T12:00:00Z"),
        };
        for (String zone : zones) {
            StringBuilder b = new StringBuilder(zone + ":");
            for (Instant p : probes) {
                b.append(' ').append(p.atZone(ZoneId.of(zone)).getOffset());
            }
            System.out.println(b);
        }
        System.out.println(Instant.parse("1850-01-01T00:00:00Z").atZone(paris) + " " + Instant.parse("1891-03-14T23:50:39Z").atZone(paris) + " " + Instant.parse("1911-03-10T23:50:38Z").atZone(paris));

        // ZoneRules
        System.out.println(paris.getRules().getOffset(Instant.parse("2024-07-01T00:00:00Z")) + " " + paris.getRules().isFixedOffset() + " " + ZoneOffset.UTC.getRules().isFixedOffset() + " " + ZoneId.of("UTC").getRules().isFixedOffset());

        // gaps: the local time does not exist; it moves forward by the gap
        System.out.println(z("2024-03-31T02:30:00", "Europe/Paris") + " | " + z("2024-03-10T02:15:00", "America/New_York") + " | " + z("2024-10-06T02:15:00", "Australia/Lord_Howe") + " | " + z("2011-12-30T12:00:00", "Pacific/Apia") + " | " + z("2023-04-28T00:30:00", "Africa/Cairo"));
        // overlaps: the earlier offset, unless the previous one is kept
        System.out.println(z("2024-10-27T02:30:00", "Europe/Paris") + " | " + z("2024-11-03T01:30:00", "America/New_York") + " | " + z("2024-04-07T01:45:00", "Australia/Lord_Howe") + " | " + z("2024-10-27T01:30:00", "Europe/Dublin"));
        ZonedDateTime summer = z("2024-10-27T02:30:00", "Europe/Paris");
        System.out.println(summer.plusHours(1) + " " + summer.plusHours(2) + " " + summer.plusDays(1) + " " + summer.minusDays(1) + " " + summer.plusMinutes(60).minusMinutes(60) + " " + summer.plusHours(1).minusHours(1));
        ZonedDateTime winter = summer.plusHours(1);
        System.out.println(winter + " " + winter.withZoneSameLocal(ZoneId.of("Europe/Paris")) + " " + winter.toLocalDateTime().atZone(paris) + " " + winter.plusDays(7).minusDays(7) + " " + winter.getOffset());

        // the length of a day across a change
        ZonedDateTime springDay = z("2024-03-31T00:00:00", "Europe/Paris");
        ZonedDateTime autumnDay = z("2024-10-27T00:00:00", "Europe/Paris");
        System.out.println(Duration.between(springDay, springDay.plusDays(1)) + " " + Duration.between(autumnDay, autumnDay.plusDays(1)) + " " + ChronoUnit.HOURS.between(springDay, springDay.plusDays(1)) + " " + ChronoUnit.HOURS.between(autumnDay, autumnDay.plusDays(1)));
        System.out.println(springDay.plusDays(1) + " " + springDay.plus(1, ChronoUnit.DAYS) + " " + springDay.plus(24, ChronoUnit.HOURS) + " " + springDay.plus(Duration.ofDays(1)) + " " + springDay.plus(Period.ofDays(1)) + " " + springDay.plusMonths(1) + " " + springDay.plusWeeks(1));
        System.out.println(autumnDay.plusHours(3) + " " + autumnDay.plusHours(4) + " " + autumnDay.plusHours(25) + " " + autumnDay.plus(1, ChronoUnit.DAYS));

        // atStartOfDay where midnight is skipped, and where it is not
        System.out.println(LocalDate.parse("2023-04-28").atStartOfDay(ZoneId.of("Africa/Cairo")) + " " + LocalDate.parse("2024-03-31").atStartOfDay(paris) + " " + LocalDate.parse("2011-12-30").atStartOfDay(ZoneId.of("Pacific/Apia")) + " " + LocalDate.parse("2024-01-01").atStartOfDay(ZoneOffset.ofHours(3)));

        // conversions
        ZonedDateTime tokyo = ZonedDateTime.of(2024, 6, 1, 9, 30, 15, 123_000_000, ZoneId.of("Asia/Tokyo"));
        System.out.println(tokyo + " " + tokyo.withZoneSameInstant(paris) + " " + tokyo.withZoneSameInstant(ZoneId.of("America/Los_Angeles")) + " " + tokyo.withZoneSameLocal(paris) + " " + tokyo.withZoneSameInstant(ZoneOffset.UTC) + " " + tokyo.withZoneSameInstant(ZoneId.of("UTC")));
        System.out.println(tokyo.toInstant() + " " + tokyo.toEpochSecond() + " " + tokyo.toLocalDate() + " " + tokyo.toLocalTime() + " " + tokyo.toLocalDateTime() + " " + tokyo.toOffsetDateTime() + " " + tokyo.getYear() + tokyo.getMonthValue() + tokyo.getDayOfMonth() + tokyo.getDayOfWeek() + tokyo.getDayOfYear() + tokyo.getHour() + tokyo.getMinute() + tokyo.getSecond() + tokyo.getNano());
        System.out.println(ZonedDateTime.ofInstant(Instant.parse("2024-06-30T22:30:00Z"), ZoneId.of("Europe/Paris")) + " " + ZonedDateTime.of(LocalDate.parse("2024-02-29"), LocalTime.parse("23:59:59"), ZoneId.of("America/Sao_Paulo")) + " " + ZonedDateTime.of(LocalDateTime.parse("2024-02-29T23:59:59"), ZoneOffset.ofHours(-3)));
        System.out.println(Instant.parse("2024-07-01T10:00:00Z").atZone(ZoneId.of("Asia/Kolkata")).toLocalDateTime() + " " + LocalDateTime.ofInstant(Instant.parse("2024-07-01T10:00:00Z"), ZoneId.of("Asia/Kolkata")) + " " + java.time.OffsetDateTime.ofInstant(Instant.parse("2024-07-01T10:00:00Z"), ZoneId.of("Asia/Kolkata")));

        // comparison, equality, hashing, ordering
        ZonedDateTime a = z("2024-06-01T12:00:00", "Europe/Paris");
        ZonedDateTime b = a.withZoneSameInstant(ZoneId.of("America/New_York"));
        ZonedDateTime c = a.withZoneSameInstant(ZoneId.of("Europe/Paris"));
        System.out.println(a.equals(b) + " " + a.isEqual(b) + " " + a.isBefore(b) + " " + a.isAfter(b) + " " + a.compareTo(b) + " " + b.compareTo(a) + " " + a.equals(c) + " " + (a.hashCode() == c.hashCode()) + " " + a.compareTo(c) + " " + a.plusSeconds(1).isAfter(a));
        List<ZonedDateTime> sorted = new ArrayList<>(List.of(z("2024-06-01T12:00:00", "Asia/Tokyo"), z("2024-06-01T12:00:00", "Europe/Paris"), z("2024-06-01T12:00:00", "America/New_York"), z("2024-06-01T05:00:00", "America/New_York")));
        sorted.sort(null);
        System.out.println(sorted);
        System.out.println(a.hashCode() + " " + z("1850-01-01T00:00:00", "Europe/Paris").hashCode());

        // formatting with the local letters, truncation, with-methods
        DateTimeFormatter f = DateTimeFormatter.ofPattern("EEE d MMM yyyy HH:mm:ss");
        System.out.println(a.format(f) + " | " + tokyo.truncatedTo(ChronoUnit.HOURS) + " | " + tokyo.truncatedTo(ChronoUnit.DAYS) + " | " + tokyo.withHour(0).withMinute(0).withSecond(0).withNano(0) + " | " + tokyo.withMonth(5).withDayOfMonth(31).withMonth(2) + " | " + attempt(() -> tokyo.withDayOfMonth(31)) + " | " + tokyo.withYear(2000));
        System.out.println(z("2024-03-30T02:30:00", "Europe/Paris").withDayOfMonth(31) + " " + z("2024-03-30T02:30:00", "Europe/Paris").plusDays(1) + " " + z("2024-04-30T02:30:00", "Europe/Paris").minusMonths(1));

        // parsing
        System.out.println(ZonedDateTime.parse("2024-06-01T12:00:00+02:00[Europe/Paris]") + " " + ZonedDateTime.parse("2024-06-01T12:00:00Z") + " " + ZonedDateTime.parse("2024-06-01T12:00:00+05:30") + " " + ZonedDateTime.parse("2024-06-01T12:00:00+09:00[Europe/Paris]") + " " + ZonedDateTime.parse("2024-06-01T12:00:00Z[UTC]"));
        System.out.println(attempt(() -> ZonedDateTime.parse("2024-06-01T12:00:00")) + " | " + attempt(() -> ZonedDateTime.parse("2024-06-01T12:00:00+02:00[Europe/Nowhere]")) + " | " + attempt(() -> ZonedDateTime.parse("nonsense")));

        // clocks
        Clock fixed = Clock.fixed(Instant.parse("2024-03-31T00:30:00Z"), ZoneId.of("Europe/Paris"));
        System.out.println(fixed + " " + fixed.instant() + " " + fixed.millis() + " " + fixed.getZone() + " " + ZonedDateTime.now(fixed) + " " + LocalDate.now(fixed) + " " + LocalDateTime.now(fixed) + " " + Instant.now(fixed) + " " + fixed.withZone(ZoneId.of("Asia/Tokyo")));
        System.out.println(Clock.systemUTC() + " " + Clock.system(ZoneOffset.ofHours(2)) + " " + (Clock.systemUTC().millis() > 0) + " " + ZonedDateTime.now(ZoneId.of("Asia/Tokyo")).getZone() + " " + LocalDate.now(ZoneId.of("Pacific/Kiritimati")).isAfter(LocalDate.parse("2020-01-01")));
    }
}
