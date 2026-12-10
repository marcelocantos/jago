package cases.time_localdate_arith;

import java.time.*;

public class Main {
    public static void main(String[] args) {
        // Month-end clamping
        LocalDate jan31 = LocalDate.of(2023, 1, 31);
        System.out.println("jan31+1m=" + jan31.plusMonths(1) + " +2m=" + jan31.plusMonths(2) + " +3m=" + jan31.plusMonths(3));
        LocalDate jan31Leap = LocalDate.of(2024, 1, 31);
        System.out.println("jan31Leap+1m=" + jan31Leap.plusMonths(1));
        LocalDate mar31 = LocalDate.of(2023, 3, 31);
        System.out.println("mar31-1m=" + mar31.minusMonths(1));

        // Leap years
        LocalDate leapDay = LocalDate.of(2024, 2, 29);
        System.out.println("leap+1y=" + leapDay.plusYears(1) + " +4y=" + leapDay.plusYears(4) + " -1y=" + leapDay.minusYears(1));
        for (int y : new int[]{1900, 2000, 2023, 2024, 2100}) {
            LocalDate d = LocalDate.of(y, 1, 1);
            System.out.println("y=" + y + " leap=" + d.isLeapYear() + " lenY=" + d.lengthOfYear() + " feb=" + LocalDate.of(y, 2, 1).lengthOfMonth());
        }

        // Day of week, day of year, epochDay round-trip, year 0 and negative years
        LocalDate[] ds = {
            LocalDate.of(1970, 1, 1),
            LocalDate.of(1969, 12, 31),
            LocalDate.of(0, 1, 1),
            LocalDate.of(-44, 3, 15),
            LocalDate.of(2024, 12, 31)
        };
        for (LocalDate d : ds) {
            long ep = d.toEpochDay();
            System.out.println(d + " dow=" + d.getDayOfWeek() + " doy=" + d.getDayOfYear() + " ep=" + ep + " rt=" + LocalDate.ofEpochDay(ep));
        }
        System.out.println("withDay=" + LocalDate.of(2024, 5, 10).withDayOfMonth(28).plusWeeks(2).minusDays(3));
    }
}
