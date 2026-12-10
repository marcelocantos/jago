package cases.date_business;

import java.time.DayOfWeek;
import java.time.LocalDate;
import java.time.LocalDateTime;
import java.time.LocalTime;
import java.time.Period;
import java.time.temporal.ChronoUnit;
import java.util.ArrayList;
import java.util.List;

public class Main {
    static int age(LocalDate born, LocalDate on) {
        return Period.between(born, on).getYears();
    }

    static LocalDate addBusinessDays(LocalDate start, int days) {
        LocalDate d = start;
        int step = days < 0 ? -1 : 1;
        for (int left = Math.abs(days); left > 0;) {
            d = d.plusDays(step);
            if (d.getDayOfWeek() != DayOfWeek.SATURDAY && d.getDayOfWeek() != DayOfWeek.SUNDAY) {
                left--;
            }
        }
        return d;
    }

    static LocalDate lastDayOfMonth(LocalDate d) {
        return d.withDayOfMonth(d.lengthOfMonth());
    }

    static LocalDate nextWeekday(LocalDate from, DayOfWeek target) {
        int diff = target.getValue() - from.getDayOfWeek().getValue();
        return from.plusDays(diff <= 0 ? diff + 7 : diff);
    }

    static List<LocalDate> monthlySchedule(LocalDate first, int count) {
        List<LocalDate> out = new ArrayList<>();
        for (int i = 0; i < count; i++) {
            out.add(first.plusMonths(i));
        }
        return out;
    }

    static long workingMinutes(LocalDateTime from, LocalDateTime to) {
        long total = 0;
        LocalTime open = LocalTime.of(9, 0), close = LocalTime.of(17, 30);
        for (LocalDate day = from.toLocalDate(); !day.isAfter(to.toLocalDate()); day = day.plusDays(1)) {
            if (day.getDayOfWeek().getValue() >= 6) {
                continue;
            }
            LocalDateTime start = LocalDateTime.of(day, open), end = LocalDateTime.of(day, close);
            if (from.isAfter(start)) {
                start = from;
            }
            if (to.isBefore(end)) {
                end = to;
            }
            if (end.isAfter(start)) {
                total += ChronoUnit.MINUTES.between(start, end);
            }
        }
        return total;
    }

    public static void main(String[] args) {
        LocalDate today = LocalDate.of(2024, 2, 29);
        System.out.println(age(LocalDate.of(1990, 3, 1), today) + " " + age(LocalDate.of(1990, 2, 28), today) + " " + age(LocalDate.of(2000, 2, 29), LocalDate.of(2023, 2, 28)) + " " + age(LocalDate.of(2000, 2, 29), LocalDate.of(2023, 3, 1)) + " " + addBusinessDays(today, 1) + " " + addBusinessDays(today, 5) + " " + addBusinessDays(today, -3) + " " + addBusinessDays(LocalDate.of(2024, 12, 27), 3) + " " + lastDayOfMonth(today) + lastDayOfMonth(today.plusYears(1)) + " " + lastDayOfMonth(LocalDate.of(2024, 4, 10)) + " " + nextWeekday(today, DayOfWeek.THURSDAY) + " " + nextWeekday(today, DayOfWeek.MONDAY) + " " + today.getDayOfWeek());
        System.out.println(monthlySchedule(LocalDate.of(2024, 1, 31), 5) + " " + monthlySchedule(LocalDate.of(2023, 11, 30), 4) + " " + workingMinutes(LocalDateTime.of(2024, 3, 1, 16, 0), LocalDateTime.of(2024, 3, 5, 10, 15)) + " " + workingMinutes(LocalDateTime.of(2024, 3, 2, 8, 0), LocalDateTime.of(2024, 3, 3, 20, 0)) + " " + ChronoUnit.DAYS.between(today, LocalDate.of(2024, 12, 25)) + " " + today.until(LocalDate.of(2024, 12, 25)) + " " + today.plusDays(100).getDayOfYear() + " " + today.withDayOfYear(1).getDayOfWeek() + " " + today.isLeapYear() + today.plusYears(76).isLeapYear() + " " + LocalDate.of(2024, 1, 1).datesUntil(LocalDate.of(2024, 1, 4)).count());
        int quarter = (today.getMonthValue() - 1) / 3 + 1;
        LocalDate quarterStart = LocalDate.of(today.getYear(), (quarter - 1) * 3 + 1, 1);
        LocalDate fiscalEnd = quarterStart.plusMonths(3).minusDays(1);
        int weekdays = 0;
        for (LocalDate d = quarterStart; !d.isAfter(fiscalEnd); d = d.plusDays(1)) {
            if (d.getDayOfWeek().getValue() < 6) {
                weekdays++;
            }
        }
        System.out.println(quarter + " " + quarterStart + " " + fiscalEnd + " " + weekdays + " " + ChronoUnit.WEEKS.between(quarterStart, fiscalEnd) + " " + quarterStart.getDayOfWeek() + " " + fiscalEnd.getDayOfWeek().plus(1));
    }
}
