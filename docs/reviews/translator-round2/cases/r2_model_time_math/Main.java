package cases.r2_model_time_math;

import java.math.BigDecimal;
import java.math.BigInteger;
import java.math.MathContext;
import java.math.RoundingMode;
import java.time.Duration;
import java.time.Instant;
import java.time.LocalDate;
import java.time.LocalDateTime;
import java.time.LocalTime;
import java.time.Month;
import java.time.OffsetDateTime;
import java.time.Period;
import java.time.ZoneOffset;
import java.time.temporal.ChronoUnit;

/** Model sample, time and math members round 1 did not call. */
public class Main {
    public static void main(String[] args) {
        System.out.println("feb " + Month.FEBRUARY.length(false) + " " + Month.FEBRUARY.length(true));
        System.out.println("plus " + LocalDate.of(2024, 2, 28).plusDays(1));
        System.out.println("until " + LocalDate.of(2020, 1, 31).until(LocalDate.of(2021, 3, 1)));
        System.out.println("time " + LocalTime.of(23, 50).plusMinutes(20));
        System.out.println("millis " + Duration.ofMinutes(2).toMillis());
        Instant i = Instant.parse("2024-01-01T00:00:00Z").plusSeconds(90);
        System.out.println("inst " + i);
        OffsetDateTime odt = OffsetDateTime.of(2024, 6, 15, 10, 0, 0, 0, ZoneOffset.ofHours(2));
        System.out.println("off " + odt.withOffsetSameInstant(ZoneOffset.UTC));
        System.out.println("per " + Period.ofMonths(14).normalized());
        System.out.println("weeks " + ChronoUnit.WEEKS.between(LocalDate.of(2024, 1, 1), LocalDate.of(2024, 1, 22)));
        System.out.println("ldt " + LocalDateTime.of(2024, 1, 1, 23, 30).plusMinutes(45));
        System.out.println("scale " + new BigDecimal("1.239").setScale(2, RoundingMode.HALF_UP));
        System.out.println("strip " + new BigDecimal("2.300").stripTrailingZeros());
        System.out.println("gcd " + BigInteger.valueOf(12).gcd(BigInteger.valueOf(18)));
        System.out.println("bd " + BigDecimal.valueOf(3L));
        System.out.println("floor " + RoundingMode.FLOOR);
        System.out.println("mc " + new MathContext(6).getPrecision());
        System.out.println("mul " + BigInteger.valueOf(-4).multiply(BigInteger.valueOf(5)));
        System.out.println("neg " + new BigDecimal("-1.20").negate());
    }
}
