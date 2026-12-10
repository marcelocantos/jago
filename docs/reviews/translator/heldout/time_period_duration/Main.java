package cases.time_period_duration;

import java.time.*;

public class Main {
    public static void main(String[] args) {
        // Period
        Period p1 = Period.of(1, 15, 40);
        System.out.println("p1=" + p1 + " norm=" + p1.normalized());
        Period p2 = Period.of(1, -15, 5);
        System.out.println("p2=" + p2 + " norm=" + p2.normalized() + " neg=" + p2.negated() + " mul2=" + p2.multipliedBy(2));
        Period pb1 = Period.between(LocalDate.of(2023, 1, 31), LocalDate.of(2023, 3, 1));
        Period pb2 = Period.between(LocalDate.of(2024, 3, 1), LocalDate.of(2024, 1, 31));
        System.out.println("between=" + pb1 + " rev=" + pb2 + " zero=" + Period.ZERO);

        // Duration: negative formatting traps (PT-1.5S, PT-0.5S, PT-1H-30M, etc.)
        Duration[] durs = {
            Duration.ZERO,
            Duration.ofMillis(1500),
            Duration.ofMillis(-1500),
            Duration.ofMillis(-500),
            Duration.ofSeconds(-1, 500_000_000), // -0.5s!
            Duration.ofSeconds(-2, 1_000_000),   // -1.999s!
            Duration.ofMinutes(-90),
            Duration.ofSeconds(3661, 123_000_000),
            Duration.ofNanos(-1),
            Duration.ofSeconds(-3661, 500_000_000)
        };
        for (Duration d : durs) {
            System.out.println("dur=" + d
                + " s=" + d.getSeconds() + " n=" + d.getNano()
                + " toS=" + d.toSeconds() + " toMs=" + d.toMillis()
                + " abs=" + d.abs() + " neg=" + d.negated());
        }
        Duration d1 = Duration.between(LocalTime.of(10, 30, 0), LocalTime.of(8, 15, 30));
        System.out.println("between=" + d1 + " div2=" + d1.dividedBy(2) + " mul3=" + d1.multipliedBy(3));
    }
}
