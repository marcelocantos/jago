package cases.time_more;

import java.time.DayOfWeek;
import java.time.Duration;
import java.time.Instant;
import java.time.LocalDate;
import java.time.LocalDateTime;
import java.time.LocalTime;
import java.time.Month;
import java.time.Period;
import java.time.ZoneOffset;
import java.time.format.DateTimeFormatter;
import java.time.format.DateTimeParseException;
import java.time.temporal.ChronoUnit;
import java.util.ArrayList;
import java.util.List;
import java.util.TreeMap;

public class Main {
    public static void main(String[] args) {
        LocalDate d = LocalDate.of(2024, 1, 31);
        System.out.println(d.plusMonths(1) + " " + d.plusMonths(13) + " " + d.minusMonths(2) + " " + d.plusYears(1) + " " + LocalDate.of(2024, 2, 29).plusYears(1) + " " + LocalDate.of(2024, 2, 29).minusYears(4) + " " + d.plusDays(366) + " " + d.minusDays(31) + " " + d.plusWeeks(52) + " " + d.withDayOfMonth(15) + " " + d.withMonth(2) + " " + d.withYear(2023) + " " + d.withDayOfYear(60) + " " + d.lengthOfMonth() + " " + d.lengthOfYear() + " " + d.isLeapYear() + " " + d.getDayOfWeek() + " " + d.getDayOfYear() + " " + d.getMonth() + " " + d.getMonthValue() + " " + d.getYear() + " " + d.getDayOfMonth() + " " + d.atStartOfDay() + " " + d.atTime(13, 5) + " " + d.toEpochDay() + " " + LocalDate.ofEpochDay(19000) + " " + LocalDate.ofYearDay(2023, 365) + " " + LocalDate.MIN.getYear() + " " + LocalDate.EPOCH);
        LocalDate e = LocalDate.of(2025, 3, 1);
        Period p = Period.between(d, e);
        System.out.println(p + " " + p.getYears() + p.getMonths() + p.getDays() + " " + p.toTotalMonths() + " " + d.until(e) + " " + d.until(e, ChronoUnit.DAYS) + " " + ChronoUnit.MONTHS.between(d, e) + " " + ChronoUnit.WEEKS.between(d, e) + " " + ChronoUnit.YEARS.between(e, d) + " " + d.isBefore(e) + d.isAfter(e) + d.isEqual(d) + " " + d.compareTo(e) + " " + d.equals(LocalDate.parse("2024-01-31")) + " " + d.hashCode() + " " + Period.of(1, 14, 40).normalized() + " " + Period.ofDays(45).plusMonths(1).multipliedBy(2) + " " + Period.parse("P1Y2M3D").getDays() + " " + Period.ZERO.isZero() + " " + d.plus(Period.ofMonths(1)) + " " + d.minus(1, ChronoUnit.DECADES) + " " + Period.ofWeeks(2) + " " + Period.between(e, d).isNegative());
        for (DayOfWeek day : new DayOfWeek[] {DayOfWeek.MONDAY, DayOfWeek.SUNDAY}) {
            System.out.print(day + " " + day.getValue() + " " + day.plus(1) + " " + day.minus(8) + " " + day.ordinal() + "; ");
        }
        System.out.println(Month.FEBRUARY.length(true) + " " + Month.FEBRUARY.maxLength() + " " + Month.DECEMBER.plus(2) + " " + Month.of(7) + " " + Month.JANUARY.minus(1).getValue() + " " + Month.valueOf("MAY").firstMonthOfQuarter() + " " + DayOfWeek.valueOf("FRIDAY").compareTo(DayOfWeek.MONDAY) + " " + DayOfWeek.from(d));

        LocalTime t = LocalTime.of(23, 59, 30);
        System.out.println(t.plusSeconds(45) + " " + t.plusMinutes(2) + " " + t.minusHours(25) + " " + t.withNano(5_000_000) + " " + t.truncatedTo(ChronoUnit.HOURS) + " " + t.toSecondOfDay() + " " + LocalTime.ofSecondOfDay(3661) + " " + LocalTime.MIDNIGHT + " " + LocalTime.NOON + " " + LocalTime.MAX + " " + LocalTime.parse("07:08") + " " + LocalTime.of(1, 2, 3, 4) + " " + LocalTime.of(1, 2, 3, 400_000_000) + " " + t.isAfter(LocalTime.NOON) + " " + t.getHour() + t.getMinute() + t.getSecond() + t.getNano() + " " + ChronoUnit.MINUTES.between(LocalTime.NOON, t) + " " + Duration.between(LocalTime.NOON, t));
        LocalDateTime dt = LocalDateTime.of(2024, 12, 31, 23, 59, 59, 999_000_000);
        System.out.println(dt + " " + dt.plusNanos(1_000_000) + " " + dt.plusSeconds(1).truncatedTo(ChronoUnit.SECONDS) + " " + dt.toLocalDate() + " " + dt.toLocalTime() + " " + dt.getDayOfWeek() + " " + dt.withHour(0).withMinute(0) + " " + dt.minusDays(366).plusHours(1) + " " + dt.toEpochSecond(ZoneOffset.UTC) + " " + dt.toInstant(ZoneOffset.ofHours(2)) + " " + LocalDateTime.ofEpochSecond(0, 0, ZoneOffset.UTC) + " " + LocalDateTime.parse("2024-02-29T12:00") + " " + dt.isAfter(LocalDateTime.parse("2024-12-31T23:59:59")) + " " + ChronoUnit.HOURS.between(LocalDateTime.parse("2024-01-01T00:00"), dt) + " " + Duration.between(LocalDateTime.parse("2024-12-31T00:00:00"), dt).toMinutes());

        Duration dur = Duration.ofSeconds(3725, 500_000_000);
        System.out.println(dur + " " + dur.toHours() + " " + dur.toMinutes() + " " + dur.getSeconds() + " " + dur.toMillis() + " " + dur.getNano() + " " + dur.toMinutesPart() + dur.toSecondsPart() + " " + dur.plusMinutes(60).minusSeconds(5) + " " + dur.multipliedBy(3) + " " + dur.dividedBy(2) + " " + dur.negated() + " " + dur.abs().compareTo(dur) + " " + Duration.ofMillis(1500) + " " + Duration.ofDays(2).toHours() + " " + Duration.ofHours(25) + " " + Duration.ZERO + " " + Duration.ofSeconds(-1, 500) + " " + Duration.parse("PT1H30M").getSeconds() + " " + Duration.ofMinutes(90).equals(Duration.ofHours(1).plusMinutes(30)) + " " + Duration.ofNanos(1) + " " + Duration.ofSeconds(59).isNegative() + Duration.ZERO.isZero() + " " + Duration.of(3, ChronoUnit.HALF_DAYS));
        Instant i = Instant.ofEpochSecond(1_700_000_000L, 123_456_789);
        System.out.println(i + " " + i.plusSeconds(86400) + " " + i.minusMillis(1) + " " + i.getEpochSecond() + " " + i.toEpochMilli() + " " + i.getNano() + " " + i.truncatedTo(ChronoUnit.SECONDS) + " " + Instant.EPOCH + " " + Instant.ofEpochMilli(-1) + " " + Instant.parse("2024-02-29T23:59:59.5Z").plus(1, ChronoUnit.DAYS) + " " + i.isAfter(Instant.EPOCH) + " " + Duration.between(Instant.EPOCH, i).toDays() + " " + i.compareTo(i.plusNanos(1)) + " " + i.atOffset(ZoneOffset.ofHours(-5)) + " " + Instant.ofEpochSecond(0).equals(Instant.EPOCH));

        DateTimeFormatter f = DateTimeFormatter.ofPattern("dd/MM/yyyy HH:mm:ss");
        DateTimeFormatter g = DateTimeFormatter.ofPattern("EEE, d MMM yyyy h:mm a");
        DateTimeFormatter h = DateTimeFormatter.ofPattern("yyyyMMdd'T'HHmmss.SSS");
        System.out.println(dt.format(f) + " | " + dt.format(g) + " | " + dt.format(h) + " | " + d.format(DateTimeFormatter.ISO_DATE) + " | " + d.format(DateTimeFormatter.ofPattern("EEEE d MMMM uuuu")) + " | " + d.format(DateTimeFormatter.BASIC_ISO_DATE) + " | " + dt.format(DateTimeFormatter.ISO_LOCAL_DATE_TIME) + " | " + t.format(DateTimeFormatter.ofPattern("HH:mm")) + " | " + LocalDate.parse("31/01/2024", DateTimeFormatter.ofPattern("dd/MM/yyyy")) + " | " + LocalDateTime.parse("2024-06-01 08:30", DateTimeFormatter.ofPattern("yyyy-MM-dd HH:mm")) + " | " + LocalTime.parse("9:05 PM", DateTimeFormatter.ofPattern("h:mm a")) + " | " + d.format(DateTimeFormatter.ofPattern("yy-M-d Q")));
        for (String bad : new String[] {"2024-02-30", "2024-13-01", "24-01-01", "2024-1-1", "", "2023-02-29"}) {
            try {
                System.out.print(LocalDate.parse(bad) + " ");
            } catch (DateTimeParseException ex) {
                System.out.println("[" + ex.getMessage() + "]");
            }
        }
        for (String op : new String[] {"of", "time", "withDay", "month"}) {
            try {
                switch (op) {
                    case "of" -> LocalDate.of(2023, 2, 29);
                    case "time" -> LocalTime.of(24, 0);
                    case "withDay" -> d.withMonth(4).withDayOfMonth(31);
                    default -> Month.of(13);
                }
            } catch (java.time.DateTimeException ex) {
                System.out.println(op + ": " + ex.getMessage());
            }
        }
        List<LocalDate> dates = new ArrayList<>(List.of(e, d, LocalDate.of(2024, 6, 15)));
        dates.sort(null);
        TreeMap<LocalDate, String> byDate = new TreeMap<>();
        for (LocalDate x : dates) {
            byDate.put(x, x.getDayOfWeek().toString().substring(0, 3));
        }
        System.out.println(dates + " " + byDate + " " + byDate.floorKey(LocalDate.of(2024, 12, 25)) + " " + dates.contains(LocalDate.of(2024, 1, 31)));
    }
}
