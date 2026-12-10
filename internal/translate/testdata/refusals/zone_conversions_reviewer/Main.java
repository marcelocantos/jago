package cases.zone_conversions_reviewer;

import java.time.*;
import java.time.temporal.ChronoUnit;

public class Main {
    public static void main(String[] args) {
        LocalDateTime ldt = LocalDateTime.of(2024, 6, 15, 12, 30, 45, 500_000_000);
        ZoneOffset plus530 = ZoneOffset.of("+05:30");
        ZoneOffset minus4 = ZoneOffset.ofHours(-4);
        OffsetDateTime odt = ldt.atOffset(plus530);
        Instant inst = odt.toInstant();
        System.out.println("odt=" + odt + " inst=" + inst + " epochSec=" + inst.getEpochSecond() + " nano=" + inst.getNano());
        System.out.println("sameInstant=" + odt.withOffsetSameInstant(minus4));
        System.out.println("sameLocal=" + odt.withOffsetSameLocal(minus4));
        System.out.println("ofInstant=" + OffsetDateTime.ofInstant(inst, ZoneOffset.UTC));
        System.out.println("ldtOfInstant=" + LocalDateTime.ofInstant(inst, plus530));

        // ChronoUnit.between
        LocalDate d1 = LocalDate.of(2020, 1, 31);
        LocalDate d2 = LocalDate.of(2024, 3, 1);
        System.out.println("between days=" + ChronoUnit.DAYS.between(d1, d2)
            + " months=" + ChronoUnit.MONTHS.between(d1, d2)
            + " years=" + ChronoUnit.YEARS.between(d1, d2));

        LocalDateTime t1 = LocalDateTime.of(2024, 1, 1, 10, 0, 0);
        LocalDateTime t2 = LocalDateTime.of(2024, 1, 2, 12, 30, 15);
        System.out.println("time between: H=" + ChronoUnit.HOURS.between(t1, t2)
            + " M=" + ChronoUnit.MINUTES.between(t1, t2)
            + " S=" + ChronoUnit.SECONDS.between(t1, t2)
            + " MS=" + ChronoUnit.MILLIS.between(t1, t2));

        // ZoneId fixed offsets vs region zone
        System.out.println("UTC=" + ZoneId.of("UTC") + " +05:30=" + ZoneId.of("+05:30") + " Z=" + ZoneId.of("Z"));
        try {
            ZoneId paris = ZoneId.of("Europe/Paris");
            System.out.println("paris=" + paris);
        } catch (Throwable t) {
            System.out.println("paris THREW " + t.getClass().getSimpleName() + ": " + t.getMessage());
        }
    }
}
