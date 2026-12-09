package cases.time_basic;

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

public class Main {
    public static void main(String[] args) {
        LocalDate d = LocalDate.of(2024, 2, 28);
        System.out.println(d + " " + d.plusDays(1) + " " + d.plusDays(2) + " " + d.plusMonths(12) + " " + d.plusYears(1) + " " + d.minusMonths(2) + " " + d.plusWeeks(1));
        System.out.println(d.getYear() + " " + d.getMonthValue() + " " + d.getMonth() + " " + d.getDayOfMonth() + " " + d.getDayOfWeek() + " " + d.getDayOfYear() + " " + d.isLeapYear() + " " + d.lengthOfMonth());
        LocalDate eom = LocalDate.of(2023, 1, 31);
        System.out.println(eom.plusMonths(1) + " " + eom.plusMonths(13) + " " + LocalDate.of(2024, Month.FEBRUARY, 29).plusYears(1) + " " + eom.withDayOfMonth(1) + " " + eom.withMonth(4));
        System.out.println(d.isBefore(eom) + " " + d.isAfter(eom) + " " + d.equals(LocalDate.parse("2024-02-28")) + " " + d.compareTo(eom) + " " + d.hashCode() + " " + d.toEpochDay() + " " + LocalDate.ofEpochDay(0) + " " + LocalDate.ofEpochDay(-1));
        System.out.println(ChronoUnit.DAYS.between(eom, d) + " " + ChronoUnit.MONTHS.between(eom, d) + " " + ChronoUnit.YEARS.between(eom, d) + " " + eom.until(d, ChronoUnit.WEEKS) + " " + Period.between(eom, d) + " " + Period.between(d, eom) + " " + Period.between(eom, d).getMonths());
        System.out.println(LocalDate.of(1, 1, 1) + " " + LocalDate.of(-5, 3, 4) + " " + LocalDate.of(12345, 6, 7) + " " + LocalDate.of(1970, 1, 1).getDayOfWeek() + " " + LocalDate.of(2000, 2, 29).plusYears(100));
        try {
            LocalDate.of(2023, 2, 29);
        } catch (java.time.DateTimeException e) {
            System.out.println(e.getMessage());
        }
        try {
            LocalDate.of(2023, 13, 1);
        } catch (java.time.DateTimeException e) {
            System.out.println(e.getMessage());
        }
        try {
            LocalDate.of(2023, 4, 31);
        } catch (java.time.DateTimeException e) {
            System.out.println(e.getMessage());
        }
        try {
            LocalDate.parse("2023-02-30");
        } catch (DateTimeParseException e) {
            System.out.println(e.getMessage());
        }
        try {
            LocalDate.parse("28/02/2024");
        } catch (DateTimeParseException e) {
            System.out.println(e.getMessage());
        }
        LocalDateTime dt = LocalDateTime.of(2024, 12, 31, 23, 59, 30);
        System.out.println(dt + " " + dt.plusSeconds(45) + " " + dt.plusMinutes(1) + " " + dt.plusHours(25) + " " + dt.minusDays(366) + " " + dt.toLocalDate() + " " + dt.toLocalTime() + " " + dt.getHour() + ":" + dt.getMinute());
        System.out.println(LocalDateTime.of(2024, 1, 1, 0, 0) + " " + LocalDateTime.of(2024, 1, 1, 10, 5, 0, 500_000_000) + " " + LocalDateTime.of(2024, 1, 1, 10, 5, 7, 123) + " " + LocalDateTime.parse("2024-03-10T08:15:30.250") + " " + d.atStartOfDay() + " " + d.atTime(9, 30));
        System.out.println(dt.isAfter(d.atStartOfDay()) + " " + dt.equals(LocalDateTime.parse("2024-12-31T23:59:30")) + " " + dt.hashCode() + " " + dt.truncatedTo(ChronoUnit.HOURS) + " " + ChronoUnit.HOURS.between(d.atStartOfDay(), dt) + " " + ChronoUnit.DAYS.between(d.atStartOfDay(), dt) + " " + dt.toEpochSecond(ZoneOffset.UTC));
        LocalTime t = LocalTime.of(9, 5);
        System.out.println(t + " " + t.plusMinutes(70) + " " + t.minusHours(10) + " " + LocalTime.of(23, 59, 59).plusSeconds(2) + " " + LocalTime.parse("10:15:30").getSecond() + " " + t.isBefore(LocalTime.NOON) + " " + LocalTime.MIDNIGHT + " " + LocalTime.of(1, 2, 3, 4000) + " " + t.hashCode());
        Instant i = Instant.ofEpochSecond(1_700_000_000L);
        System.out.println(i + " " + i.plusSeconds(3600) + " " + i.plusMillis(1500) + " " + i.toEpochMilli() + " " + Instant.ofEpochMilli(1234567890123L) + " " + Instant.EPOCH + " " + Instant.parse("2024-01-15T10:00:00Z").getEpochSecond() + " " + i.hashCode() + " " + Instant.ofEpochSecond(-1, 1));
        System.out.println(i.isBefore(i.plusNanos(1)) + " " + i.equals(Instant.ofEpochSecond(1_700_000_000L)) + " " + i.compareTo(Instant.EPOCH) + " " + Duration.between(Instant.EPOCH, i) + " " + i.plus(2, ChronoUnit.DAYS) + " " + i.truncatedTo(ChronoUnit.DAYS) + " " + ChronoUnit.MINUTES.between(Instant.EPOCH, i));
        Duration du = Duration.ofMinutes(125).plusSeconds(30).plusMillis(250);
        System.out.println(du + " " + du.toMinutes() + " " + du.getSeconds() + " " + du.toMillis() + " " + du.toHours() + " " + du.toMinutesPart() + " " + Duration.ofDays(2) + " " + Duration.ofSeconds(59) + " " + Duration.ZERO + " " + Duration.ofMillis(-1500) + " " + Duration.ofSeconds(-90) + " " + Duration.ofHours(1).multipliedBy(36));
        System.out.println(du.compareTo(Duration.ofHours(2)) + " " + du.equals(Duration.ofMillis(7530250)) + " " + du.hashCode() + " " + du.negated() + " " + du.isNegative() + " " + Duration.between(dt, dt.plusDays(1).plusHours(3)) + " " + Duration.ofNanos(1) + " " + Duration.ofSeconds(1, 500).getNano());
        DateTimeFormatter f = DateTimeFormatter.ofPattern("dd/MM/yyyy HH:mm:ss");
        System.out.println(dt.format(f) + " " + d.format(DateTimeFormatter.ofPattern("EEE, d MMM yyyy")) + " " + d.format(DateTimeFormatter.ISO_LOCAL_DATE) + " " + dt.format(DateTimeFormatter.ISO_LOCAL_DATE_TIME) + " " + t.format(DateTimeFormatter.ofPattern("h:mm a")) + " " + d.format(DateTimeFormatter.ofPattern("EEEE MMMM yy")) + " " + dt.format(DateTimeFormatter.ofPattern("yyyyMMdd'T'HHmmss.SSS")));
        System.out.println(LocalDate.parse("15/08/2023", DateTimeFormatter.ofPattern("dd/MM/yyyy")) + " " + LocalDateTime.parse("2023-08-15 07:45", DateTimeFormatter.ofPattern("yyyy-MM-dd HH:mm")) + " " + LocalTime.parse("0745", DateTimeFormatter.ofPattern("HHmm")));
        System.out.println(DayOfWeek.MONDAY.plus(8) + " " + DayOfWeek.SUNDAY.getValue() + " " + Month.DECEMBER.plus(2) + " " + Month.FEBRUARY.length(true) + " " + ChronoUnit.DAYS + " " + DayOfWeek.valueOf("FRIDAY").ordinal());
    }
}
