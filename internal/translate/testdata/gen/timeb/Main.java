package gen.timeb;

import gen.common.Out;
import gen.common.Rng;
import java.time.DateTimeException;
import java.time.Duration;
import java.time.Instant;
import java.time.LocalDate;
import java.time.LocalDateTime;
import java.time.LocalTime;
import java.time.Month;
import java.time.Period;
import java.time.ZoneOffset;
import java.time.temporal.ChronoUnit;
import java.util.function.Supplier;

/**
 * java.time's core at its edges, which the time family reaches only by
 * chance: epoch days at the limits of the range and either side of them,
 * leap days and month ends, additions that cross a month, a year or the
 * range by one, amounts at the limits of an int and a long, every unit on
 * every type, until() in every unit with operands of opposite sign,
 * periods and durations near overflow and their normalisation, the raw
 * values of compareTo and hashCode, and the messages of every exception.
 *
 * Arguments: seed, number of operations.
 */
public class Main {
    static Rng rng;

    static final LocalDate[] dates = new LocalDate[5];
    static final LocalTime[] times = new LocalTime[5];
    static final LocalDateTime[] ldts = new LocalDateTime[5];
    static final Instant[] instants = new Instant[5];
    static final Duration[] durations = new Duration[5];
    static final Period[] periods = new Period[5];

    static void r(String what, Supplier<Object> s) {
        Out.op(what);
        try {
            Out.val(s.get());
        } catch (Throwable t) {
            Out.ex(t);
        }
    }

    static final long MIN_DAY = -365243219162L;
    static final long MAX_DAY = 365241780471L;
    static final long MIN_SEC = -31557014167219200L;
    static final long MAX_SEC = 31556889864403199L;

    /** Longs that sit on a limit or a power-of-ten boundary. */
    static long edgeLong() {
        int k = rng.nextInt(100);
        if (k < 25) {
            long[] e = {Long.MAX_VALUE, Long.MIN_VALUE, Long.MAX_VALUE - 1, Long.MIN_VALUE + 1, Integer.MAX_VALUE, Integer.MIN_VALUE,
                Integer.MAX_VALUE + 1L, Integer.MIN_VALUE - 1L, 0, 1, -1, 2, -2};
            return e[rng.nextInt(e.length)];
        }
        if (k < 45) {
            long[] bases = {MIN_DAY, MAX_DAY, MIN_SEC, MAX_SEC, 86_400L, 86_400_000L, 86_400_000_000L, 86_400_000_000_000L,
                Long.MAX_VALUE / 1000, Long.MAX_VALUE / 1_000_000, Long.MAX_VALUE / 1_000_000_000L, Long.MAX_VALUE / 86_400,
                Long.MAX_VALUE / 3600, Long.MAX_VALUE / 60, Long.MAX_VALUE / 7, Long.MAX_VALUE / 12, 999_999_999L, 1_000_000_000L};
            long b = bases[rng.nextInt(bases.length)];
            long d = rng.between(-2, 2);
            return rng.chance(50) ? b + d : -b + d;
        }
        if (k < 70) {
            return rng.between(-800, 800);
        }
        if (k < 85) {
            return rng.between(-4_000_000, 4_000_000);
        }
        return rng.nextLong() >> rng.between(1, 62);
    }

    static int edgeInt() {
        int k = rng.nextInt(100);
        if (k < 40) {
            int[] e = {Integer.MAX_VALUE, Integer.MIN_VALUE, Integer.MAX_VALUE - 1, Integer.MIN_VALUE + 1, 0, 1, -1, 1_000_000_000, -1_000_000_000,
                999_999_999, 1_000_000_001, 1_000_000, 12, 13, 28, 29, 30, 31, 32, 365, 366, 367};
            return e[rng.nextInt(e.length)];
        }
        return rng.between(-40, 400);
    }

    static ChronoUnit unit() {
        ChronoUnit[] all = ChronoUnit.values();
        return all[rng.nextInt(all.length)];
    }

    static ZoneOffset offset() {
        int k = rng.nextInt(100);
        if (k < 30) {
            return ZoneOffset.UTC;
        }
        if (k < 40) {
            return ZoneOffset.ofTotalSeconds(rng.chance(50) ? 64800 : -64800);
        }
        return ZoneOffset.ofTotalSeconds(rng.between(-64800, 64800));
    }

    static LocalDate newDate() {
        int k = rng.nextInt(100);
        if (k < 14) {
            return LocalDate.MIN.plusDays(rng.between(0, 40));
        }
        if (k < 28) {
            return LocalDate.MAX.minusDays(rng.between(0, 40));
        }
        if (k < 48) {
            int[] ys = {1900, 2000, 2100, 2024, 2023, 1600, 0, -1, -4, 4, 100, 400, 1582, 1970, 9999, 10000, -10000};
            int y = ys[rng.nextInt(ys.length)];
            int m = rng.chance(40) ? 2 : rng.between(1, 12);
            int last = Month.of(m).length((y % 4 == 0 && (y % 100 != 0 || y % 400 == 0)));
            return LocalDate.of(y, m, rng.chance(60) ? last : rng.between(Math.max(1, last - 3), last));
        }
        if (k < 62) {
            return LocalDate.ofEpochDay(rng.between(-800, 800));
        }
        if (k < 72) {
            return LocalDate.ofEpochDay(rng.chance(50) ? MIN_DAY + rng.between(0, 3) : MAX_DAY - rng.between(0, 3));
        }
        return LocalDate.ofEpochDay(rng.between(-800_000, 800_000) * 3L);
    }

    static LocalTime newTime() {
        int k = rng.nextInt(100);
        if (k < 30) {
            LocalTime[] e = {LocalTime.MIDNIGHT, LocalTime.NOON, LocalTime.MAX, LocalTime.MIN, LocalTime.MAX.minusNanos(5), LocalTime.of(23, 59, 59, 0)};
            return e[rng.nextInt(e.length)];
        }
        if (k < 60) {
            return LocalTime.ofSecondOfDay(rng.between(0, 86399)).withNano(rng.between(0, 999_999_999));
        }
        return LocalTime.of(rng.between(0, 23), rng.between(0, 59), rng.between(0, 59), rng.between(0, 999_999_999));
    }

    static Instant newInstant() {
        int k = rng.nextInt(100);
        if (k < 12) {
            return Instant.MIN.plusNanos(rng.between(0, 2));
        }
        if (k < 24) {
            return Instant.MAX.minusNanos(rng.between(0, 2));
        }
        if (k < 40) {
            return Instant.ofEpochSecond(rng.between(-3, 3), rng.chance(50) ? rng.between(-3, 3) : 999_999_999 - rng.between(0, 2));
        }
        if (k < 55) {
            return Instant.ofEpochSecond(betweenL(-3_000_000_000L, 3_000_000_000L), rng.between(0, 999_999_999));
        }
        if (k < 70) {
            return Instant.ofEpochSecond(rng.nextLong() % MAX_SEC, rng.between(0, 999_999_999));
        }
        return Instant.ofEpochSecond(rng.between(-1000, 1000) * 86400L, rng.chance(50) ? 0 : rng.between(0, 999_999_999));
    }

    static Duration newDuration() {
        int k = rng.nextInt(100);
        if (k < 14) {
            return Duration.ofSeconds(Long.MAX_VALUE, rng.chance(50) ? 999_999_999 : rng.between(0, 5));
        }
        if (k < 28) {
            return Duration.ofSeconds(Long.MIN_VALUE, rng.chance(50) ? 0 : rng.between(0, 5));
        }
        if (k < 45) {
            return Duration.ofSeconds(rng.between(-3, 3), betweenL(-2_000_000_000L, 2_000_000_000L));
        }
        if (k < 60) {
            return Duration.ofSeconds(rng.nextLong() >> rng.between(1, 40), rng.between(0, 999_999_999));
        }
        if (k < 75) {
            return Duration.ofNanos(edgeLong());
        }
        return Duration.ofMillis(edgeLong());
    }

    static Period newPeriod() {
        int k = rng.nextInt(100);
        if (k < 50) {
            return Period.of(rng.between(-30, 30), rng.between(-30, 30), rng.between(-400, 400));
        }
        return Period.of(edgeInt(), edgeInt(), edgeInt());
    }

    static void fill() {
        for (int i = 0; i < 5; i++) {
            dates[i] = newDate();
            times[i] = newTime();
            ldts[i] = LocalDateTime.of(newDate(), newTime());
            instants[i] = newInstant();
            durations[i] = newDuration();
            periods[i] = newPeriod();
        }
    }

    static long betweenL(long lo, long hi) {
        return lo + Math.floorMod(rng.nextLong(), hi - lo + 1);
    }

    /** f applied to every unit; an exception is part of the answer. */
    static String eachUnit(java.util.function.Function<ChronoUnit, Object> f) {
        StringBuilder b = new StringBuilder();
        for (ChronoUnit z : ChronoUnit.values()) {
            b.append(z).append('=');
            try {
                b.append(f.apply(z));
            } catch (DateTimeException | ArithmeticException ex) {
                b.append(ex.getClass().getSimpleName()).append(':').append(ex.getMessage());
            }
            b.append("; ");
        }
        return b.toString();
    }

    /** Each of fs, an exception being part of the answer. */
    @SafeVarargs
    static String all(java.util.concurrent.Callable<Object>... fs) {
        StringBuilder b = new StringBuilder();
        for (java.util.concurrent.Callable<Object> f : fs) {
            try {
                b.append(f.call());
            } catch (Exception ex) {
                b.append(ex.getClass().getSimpleName()).append(':').append(ex.getMessage());
            }
            b.append("; ");
        }
        return b.toString();
    }

    static int slot() {
        return rng.nextInt(5);
    }

    static void opDate() {
        LocalDate d = dates[rng.nextInt(5)];
        LocalDate e = dates[rng.nextInt(5)];
        long a = edgeLong();
        int i = edgeInt();
        ChronoUnit u = unit();
        int s = slot();
        switch (rng.nextInt(34)) {
            case 33: r(d + " minusX(Long.MIN_VALUE)", () -> all(() -> d.minusDays(Long.MIN_VALUE), () -> d.minusWeeks(Long.MIN_VALUE),
                () -> d.minusMonths(Long.MIN_VALUE), () -> d.minusYears(Long.MIN_VALUE), () -> d.minus(Long.MIN_VALUE, ChronoUnit.DAYS),
                () -> d.minus(Long.MIN_VALUE, ChronoUnit.MONTHS), () -> d.minus(Long.MIN_VALUE, ChronoUnit.DECADES))); break;
            case 30: r(d + ".plus(" + a + ", each unit)", () -> eachUnit(z -> d.plus(a, z))); break;
            case 31: r(d + ".minus(" + a + ", each unit)", () -> eachUnit(z -> d.minus(a, z))); break;
            case 32: r(d + ".until(" + e + ", each unit)", () -> eachUnit(z -> d.until(e, z))); break;
            case 0: r("LocalDate.ofEpochDay(" + a + ") -> " + s, () -> dates[s] = LocalDate.ofEpochDay(a)); break;
            case 1: {
                int y = rng.chance(60) ? rng.between(-10, 2100) : i;
                int m = rng.chance(85) ? rng.between(1, 12) : edgeInt();
                int dd = rng.chance(70) ? rng.between(26, 31) : edgeInt();
                r("LocalDate.of(" + y + ", " + m + ", " + dd + ") -> " + s, () -> dates[s] = LocalDate.of(y, m, dd));
                break;
            }
            case 2: {
                int y = rng.chance(80) ? rng.between(-4, 2100) : i;
                int dy = rng.chance(70) ? rng.between(364, 367) : edgeInt();
                r("LocalDate.ofYearDay(" + y + ", " + dy + ") -> " + s, () -> dates[s] = LocalDate.ofYearDay(y, dy));
                break;
            }
            case 3: r(d + ".plusDays(" + a + ") -> " + s, () -> dates[s] = d.plusDays(a)); break;
            case 4: r(d + ".minusDays(" + a + ") -> " + s, () -> dates[s] = d.minusDays(a)); break;
            case 5: r(d + ".plusWeeks(" + a + ") -> " + s, () -> dates[s] = d.plusWeeks(a)); break;
            case 6: r(d + ".minusWeeks(" + a + ") -> " + s, () -> dates[s] = d.minusWeeks(a)); break;
            case 7: r(d + ".plusMonths(" + a + ") -> " + s, () -> dates[s] = d.plusMonths(a)); break;
            case 8: r(d + ".minusMonths(" + a + ") -> " + s, () -> dates[s] = d.minusMonths(a)); break;
            case 9: r(d + ".plusYears(" + a + ") -> " + s, () -> dates[s] = d.plusYears(a)); break;
            case 10: r(d + ".minusYears(" + a + ") -> " + s, () -> dates[s] = d.minusYears(a)); break;
            case 11: r(d + ".plus(" + a + ", " + u + ") -> " + s, () -> dates[s] = d.plus(a, u)); break;
            case 12: r(d + ".minus(" + a + ", " + u + ") -> " + s, () -> dates[s] = d.minus(a, u)); break;
            case 13: r(d + ".until(" + e + ", " + u + ")", () -> d.until(e, u)); break;
            case 14: r(d + ".until(" + e + ")", () -> d.until(e)); break;
            case 15: r("Period.between(" + d + ", " + e + ")", () -> Period.between(d, e)); break;
            case 16: r(d + ".withDayOfMonth(" + i + ")", () -> d.withDayOfMonth(i)); break;
            case 17: {
                int m = rng.chance(80) ? rng.between(0, 13) : i;
                r(d + ".withMonth(" + m + ")", () -> d.withMonth(m));
                break;
            }
            case 18: {
                int y = rng.chance(60) ? rng.between(-5, 5) : i;
                r(d + ".withYear(" + y + ")", () -> d.withYear(y));
                break;
            }
            case 19: {
                int dy = rng.chance(70) ? rng.between(360, 367) : i;
                r(d + ".withDayOfYear(" + dy + ")", () -> d.withDayOfYear(dy));
                break;
            }
            case 20: r(d + ".compareTo(" + e + ") raw", () -> d.compareTo(e)); break;
            case 21: r(d + " fields", () -> d.getYear() + " " + d.getMonthValue() + " " + d.getDayOfMonth() + " " + d.getDayOfYear() + " " + d.getDayOfWeek() + " " + d.isLeapYear()
                + " " + d.lengthOfMonth() + " " + d.lengthOfYear() + " " + d.toEpochDay() + " " + d.hashCode()); break;
            case 22: {
                Period p = periods[rng.nextInt(5)];
                r(d + ".plus(" + p + ") -> " + s, () -> dates[s] = d.plus(p));
                break;
            }
            case 23: {
                Period p = periods[rng.nextInt(5)];
                r(d + ".minus(" + p + ") -> " + s, () -> dates[s] = d.minus(p));
                break;
            }
            case 24: {
                LocalDate to = rng.chance(70) ? d.plusDays(rng.between(-2, 3)) : e;
                r(d + ".datesUntil(" + to + ")", () -> {
                    long days = to.toEpochDay() - d.toEpochDay();
                    return days > 12 ? "long range of " + days : d.datesUntil(to).toList();
                });
                break;
            }
            case 25: r(d + ".atTime(" + i + ", 0)", () -> d.atTime(i, 0)); break;
            case 26: r(d + ".toString/equals", () -> d + " " + d.equals(e) + " " + d.isBefore(e) + " " + d.isAfter(e) + " " + d.isEqual(e)); break;
            case 27: {
                Duration du = durations[rng.nextInt(5)];
                r(d + ".plus(" + du + ")", () -> d.plus(du));
                break;
            }
            case 28: r("Duration.between(" + d + ", " + e + ")", () -> Duration.between(d, e)); break;
            default: r(d + " until each unit " + e, () -> {
                StringBuilder b = new StringBuilder();
                for (ChronoUnit x : ChronoUnit.values()) {
                    try {
                        b.append(d.until(e, x)).append(' ');
                    } catch (DateTimeException ex) {
                        b.append('!').append(' ');
                    }
                }
                return b;
            });
        }
    }

    static void opPeriod() {
        Period p = periods[rng.nextInt(5)];
        Period q = periods[rng.nextInt(5)];
        long a = edgeLong();
        int i = edgeInt();
        int s = slot();
        switch (rng.nextInt(17)) {
            case 16: r(p + " minusX(Long.MIN_VALUE)", () -> all(() -> p.minusYears(Long.MIN_VALUE), () -> p.minusMonths(Long.MIN_VALUE),
                () -> p.minusDays(Long.MIN_VALUE), () -> p.plusYears(Long.MAX_VALUE), () -> p.plusMonths(Long.MIN_VALUE))); break;
            case 0: r("Period.of(" + i + ", " + i + ", " + edgeInt() + ") -> " + s, () -> periods[s] = Period.of(i, i, i)); break;
            case 1: r(p + ".plusYears(" + a + ") -> " + s, () -> periods[s] = p.plusYears(a)); break;
            case 2: r(p + ".plusMonths(" + a + ") -> " + s, () -> periods[s] = p.plusMonths(a)); break;
            case 3: r(p + ".plusDays(" + a + ") -> " + s, () -> periods[s] = p.plusDays(a)); break;
            case 4: r(p + ".minusYears(" + a + ") -> " + s, () -> periods[s] = p.minusYears(a)); break;
            case 5: r(p + ".minusMonths(" + a + ") -> " + s, () -> periods[s] = p.minusMonths(a)); break;
            case 6: r(p + ".minusDays(" + a + ") -> " + s, () -> periods[s] = p.minusDays(a)); break;
            case 7: r(p + ".multipliedBy(" + i + ") -> " + s, () -> periods[s] = p.multipliedBy(i)); break;
            case 8: r(p + ".normalized() -> " + s, () -> periods[s] = p.normalized()); break;
            case 9: r("Period.ofWeeks(" + i + ")", () -> Period.ofWeeks(i)); break;
            case 10: r(p + " fields", () -> p.getYears() + " " + p.getMonths() + " " + p.getDays() + " " + p.toTotalMonths() + " " + p.isZero() + " " + p.isNegative() + " " + p.hashCode()
                + " " + p.equals(q) + " " + p.withYears(i) + " " + p.withMonths(i) + " " + p.withDays(i)); break;
            case 11: r("Period.ofX(" + i + ")", () -> Period.ofDays(i) + " " + Period.ofMonths(i) + " " + Period.ofYears(i)); break;
            case 12: r(LocalDate.of(2000, 1, 31) + ".plus(" + p + ")", () -> LocalDate.of(2000, 1, 31).plus(p)); break;
            case 13: r(p + ".normalized().toString", () -> p.normalized().toString()); break;
            case 14: r(p + ".multipliedBy(" + i + ").normalized()", () -> p.multipliedBy(i).normalized()); break;
            default: r(p + ".plusDays(" + i + ").plusMonths(" + i + ")", () -> p.plusDays(i).plusMonths(i));
        }
    }

    static void opTime() {
        LocalTime t = times[rng.nextInt(5)];
        LocalTime v = times[rng.nextInt(5)];
        long a = edgeLong();
        ChronoUnit u = unit();
        int s = slot();
        switch (rng.nextInt(18)) {
            case 17: r(t + " minusX(Long.MIN_VALUE)", () -> all(() -> t.minusHours(Long.MIN_VALUE), () -> t.minusMinutes(Long.MIN_VALUE),
                () -> t.minusSeconds(Long.MIN_VALUE), () -> t.minusNanos(Long.MIN_VALUE), () -> t.minus(Long.MIN_VALUE, ChronoUnit.HALF_DAYS),
                () -> t.minus(Long.MIN_VALUE, ChronoUnit.MICROS))); break;
            case 14: r(t + ".plus(" + a + ", each unit)", () -> eachUnit(z -> t.plus(a, z))); break;
            case 15: r(t + ".minus(" + a + ", each unit)", () -> eachUnit(z -> t.minus(a, z))); break;
            case 16: r(t + ".truncatedTo/until each unit " + v, () -> eachUnit(z -> t.truncatedTo(z) + " " + t.until(v, z))); break;
            case 0: r(t + ".plusHours(" + a + ") -> " + s, () -> times[s] = t.plusHours(a)); break;
            case 1: r(t + ".plusMinutes(" + a + ") -> " + s, () -> times[s] = t.plusMinutes(a)); break;
            case 2: r(t + ".plusSeconds(" + a + ") -> " + s, () -> times[s] = t.plusSeconds(a)); break;
            case 3: r(t + ".plusNanos(" + a + ") -> " + s, () -> times[s] = t.plusNanos(a)); break;
            case 4: r(t + ".minusHours(" + a + ")", () -> t.minusHours(a)); break;
            case 5: r(t + ".minusNanos(" + a + ")", () -> t.minusNanos(a)); break;
            case 6: r(t + ".plus(" + a + ", " + u + ") -> " + s, () -> times[s] = t.plus(a, u)); break;
            case 7: r(t + ".minus(" + a + ", " + u + ")", () -> t.minus(a, u)); break;
            case 8: r(t + ".until(" + v + ", " + u + ")", () -> t.until(v, u)); break;
            case 9: r(t + ".truncatedTo(" + u + ")", () -> t.truncatedTo(u)); break;
            case 10: r(t + ".compareTo(" + v + ") raw", () -> t.compareTo(v) + " " + t.hashCode() + " " + t.isBefore(v) + " " + t.isAfter(v)); break;
            case 11: r("LocalTime.ofSecondOfDay(" + a + ")", () -> LocalTime.ofSecondOfDay(a)); break;
            case 12: r(t + ".withNano(" + a + ")/withHour/withMinute/withSecond", () -> t.withNano((int) a) + " " + t.withHour((int) a)); break;
            default: r(t + " fields", () -> t.toSecondOfDay() + " " + t.toNanoOfDay() + " " + t.getHour() + " " + t.getMinute() + " " + t.getSecond() + " " + t.getNano());
        }
    }

    static void opLdt() {
        LocalDateTime x = ldts[rng.nextInt(5)];
        LocalDateTime y = ldts[rng.nextInt(5)];
        long a = edgeLong();
        int i = edgeInt();
        ChronoUnit u = unit();
        ZoneOffset off = offset();
        int s = slot();
        switch (rng.nextInt(31)) {
            case 30: r(x + " minusX(Long.MIN_VALUE)", () -> all(() -> x.minusDays(Long.MIN_VALUE), () -> x.minusWeeks(Long.MIN_VALUE),
                () -> x.minusMonths(Long.MIN_VALUE), () -> x.minusYears(Long.MIN_VALUE), () -> x.minusHours(Long.MIN_VALUE),
                () -> x.minusMinutes(Long.MIN_VALUE), () -> x.minusSeconds(Long.MIN_VALUE), () -> x.minusNanos(Long.MIN_VALUE),
                () -> x.minus(Long.MIN_VALUE, ChronoUnit.HALF_DAYS), () -> x.minus(Long.MIN_VALUE, ChronoUnit.MICROS))); break;
            case 27: r(x + ".plus(" + a + ", each unit)", () -> eachUnit(z -> x.plus(a, z))); break;
            case 28: r(x + ".minus(" + a + ", each unit)", () -> eachUnit(z -> x.minus(a, z))); break;
            case 29: r(x + ".truncatedTo each unit", () -> eachUnit(z -> x.truncatedTo(z))); break;
            case 0: r(x + ".plusDays(" + a + ") -> " + s, () -> ldts[s] = x.plusDays(a)); break;
            case 1: r(x + ".plusWeeks(" + a + ") -> " + s, () -> ldts[s] = x.plusWeeks(a)); break;
            case 2: r(x + ".plusMonths(" + a + ") -> " + s, () -> ldts[s] = x.plusMonths(a)); break;
            case 3: r(x + ".plusYears(" + a + ") -> " + s, () -> ldts[s] = x.plusYears(a)); break;
            case 4: r(x + ".plusHours(" + a + ") -> " + s, () -> ldts[s] = x.plusHours(a)); break;
            case 5: r(x + ".plusMinutes(" + a + ") -> " + s, () -> ldts[s] = x.plusMinutes(a)); break;
            case 6: r(x + ".plusSeconds(" + a + ") -> " + s, () -> ldts[s] = x.plusSeconds(a)); break;
            case 7: r(x + ".plusNanos(" + a + ") -> " + s, () -> ldts[s] = x.plusNanos(a)); break;
            case 8: r(x + ".minusHours(" + a + ") -> " + s, () -> ldts[s] = x.minusHours(a)); break;
            case 9: r(x + ".minusMinutes(" + a + ")", () -> x.minusMinutes(a)); break;
            case 10: r(x + ".minusSeconds(" + a + ")", () -> x.minusSeconds(a)); break;
            case 11: r(x + ".minusNanos(" + a + ")", () -> x.minusNanos(a)); break;
            case 12: r(x + ".minusDays(" + a + ")", () -> x.minusDays(a)); break;
            case 13: r(x + ".plus(" + a + ", " + u + ") -> " + s, () -> ldts[s] = x.plus(a, u)); break;
            case 14: r(x + ".minus(" + a + ", " + u + ")", () -> x.minus(a, u)); break;
            case 15: r(x + ".until(" + y + ", " + u + ")", () -> x.until(y, u)); break;
            case 16: r(x + ".truncatedTo(" + u + ")", () -> x.truncatedTo(u)); break;
            case 17: r(x + ".compareTo(" + y + ") raw", () -> x.compareTo(y) + " " + x.hashCode() + " " + x.isBefore(y) + " " + x.isAfter(y) + " " + x.equals(y)); break;
            case 18: r("LocalDateTime.ofEpochSecond(" + a + ", " + i + ", " + off + ")", () -> LocalDateTime.ofEpochSecond(a, i, off)); break;
            case 19: r(x + ".toEpochSecond(" + off + ")", () -> x.toEpochSecond(off)); break;
            case 20: r(x + ".toInstant(" + off + ")", () -> x.toInstant(off)); break;
            case 21: {
                Duration du = durations[rng.nextInt(5)];
                r(x + ".plus(" + du + ") -> " + s, () -> ldts[s] = x.plus(du));
                break;
            }
            case 22: {
                Duration du = durations[rng.nextInt(5)];
                r(x + ".minus(" + du + ")", () -> x.minus(du));
                break;
            }
            case 23: r(x + ".withHour(" + i + ")/Minute/Second/Nano", () -> x.withHour(i) + " " + x.withNano(i)); break;
            case 24: r(x + ".withDayOfMonth(" + i + ")/Month/Year", () -> x.withDayOfMonth(i) + " " + x.withYear(i)); break;
            case 25: r("LocalDateTime.of(" + i + ", 2, 29, " + i + ", 0)", () -> LocalDateTime.of(i, 2, 29, 0, 0)); break;
            default: r(x + " until each unit " + y, () -> {
                StringBuilder b = new StringBuilder();
                for (ChronoUnit z : ChronoUnit.values()) {
                    try {
                        b.append(x.until(y, z)).append(' ');
                    } catch (DateTimeException | ArithmeticException ex) {
                        b.append(ex.getClass().getSimpleName()).append(' ');
                    }
                }
                return b;
            });
        }
    }

    static void opInstant() {
        Instant x = instants[rng.nextInt(5)];
        Instant y = instants[rng.nextInt(5)];
        long a = edgeLong();
        long b = edgeLong();
        ChronoUnit u = unit();
        int s = slot();
        switch (rng.nextInt(32)) {
            case 30: r(x + " minusX(Long.MIN_VALUE)", () -> all(() -> x.minusSeconds(Long.MIN_VALUE), () -> x.minusMillis(Long.MIN_VALUE),
                () -> x.minusNanos(Long.MIN_VALUE), () -> x.minus(Long.MIN_VALUE, ChronoUnit.DAYS), () -> x.minus(Long.MIN_VALUE, ChronoUnit.MICROS))); break;
            case 31: {
                Duration du = rng.chance(50) ? Duration.ofSeconds(Long.MIN_VALUE, rng.between(0, 3)) : durations[rng.nextInt(5)];
                r(x + ".minus(" + du + ")/plus", () -> all(() -> x.minus(du), () -> x.plus(du)));
                break;
            }
            case 27: r(x + ".plus(" + a + ", each unit)", () -> eachUnit(z -> x.plus(a, z))); break;
            case 28: r(x + ".minus(" + a + ", each unit)", () -> eachUnit(z -> x.minus(a, z))); break;
            case 29: r(x + ".truncatedTo each unit", () -> eachUnit(z -> x.truncatedTo(z))); break;
            case 0: r("Instant.ofEpochSecond(" + a + ") -> " + s, () -> instants[s] = Instant.ofEpochSecond(a)); break;
            case 1: r("Instant.ofEpochSecond(" + a + ", " + b + ") -> " + s, () -> instants[s] = Instant.ofEpochSecond(a, b)); break;
            case 2: r("Instant.ofEpochMilli(" + a + ") -> " + s, () -> instants[s] = Instant.ofEpochMilli(a)); break;
            case 3: r(x + ".plusSeconds(" + a + ") -> " + s, () -> instants[s] = x.plusSeconds(a)); break;
            case 4: r(x + ".plusMillis(" + a + ") -> " + s, () -> instants[s] = x.plusMillis(a)); break;
            case 5: r(x + ".plusNanos(" + a + ") -> " + s, () -> instants[s] = x.plusNanos(a)); break;
            case 6: r(x + ".minusSeconds(" + a + ")", () -> x.minusSeconds(a)); break;
            case 7: r(x + ".minusMillis(" + a + ")", () -> x.minusMillis(a)); break;
            case 8: r(x + ".minusNanos(" + a + ")", () -> x.minusNanos(a)); break;
            case 9: r(x + ".plus(" + a + ", " + u + ") -> " + s, () -> instants[s] = x.plus(a, u)); break;
            case 10: r(x + ".minus(" + a + ", " + u + ")", () -> x.minus(a, u)); break;
            case 11: r(x + ".until(" + y + ", " + u + ")", () -> x.until(y, u)); break;
            case 12: r(x + ".toEpochMilli()", () -> x.toEpochMilli()); break;
            case 13: r(x + ".truncatedTo(" + u + ")", () -> x.truncatedTo(u)); break;
            case 14: r(x + ".compareTo(" + y + ") raw", () -> x.compareTo(y) + " " + x.hashCode() + " " + x.isBefore(y) + " " + x.isAfter(y) + " " + x.equals(y)); break;
            case 15: {
                Duration du = durations[rng.nextInt(5)];
                r(x + ".plus(" + du + ") -> " + s, () -> instants[s] = x.plus(du));
                break;
            }
            case 16: {
                Duration du = durations[rng.nextInt(5)];
                r(x + ".minus(" + du + ")", () -> x.minus(du));
                break;
            }
            case 17: r("Duration.between(" + x + ", " + y + ")", () -> Duration.between(x, y)); break;
            case 18: r(x + ".getEpochSecond/getNano", () -> x.getEpochSecond() + " " + x.getNano()); break;
            default: r(x + " until each unit " + y, () -> {
                StringBuilder sb = new StringBuilder();
                for (ChronoUnit z : ChronoUnit.values()) {
                    try {
                        sb.append(x.until(y, z)).append(' ');
                    } catch (DateTimeException | ArithmeticException ex) {
                        sb.append(ex.getClass().getSimpleName()).append(' ');
                    }
                }
                return sb;
            });
        }
    }

    static void opDuration() {
        Duration d = durations[rng.nextInt(5)];
        Duration e = durations[rng.nextInt(5)];
        long a = edgeLong();
        long b = edgeLong();
        ChronoUnit u = unit();
        int s = slot();
        switch (rng.nextInt(35)) {
            case 33: r(d + " minusX(Long.MIN_VALUE)", () -> all(() -> d.minusDays(Long.MIN_VALUE), () -> d.minusHours(Long.MIN_VALUE),
                () -> d.minusMinutes(Long.MIN_VALUE), () -> d.minusSeconds(Long.MIN_VALUE), () -> d.minusMillis(Long.MIN_VALUE),
                () -> d.minusNanos(Long.MIN_VALUE), () -> d.multipliedBy(Long.MIN_VALUE), () -> d.dividedBy(Long.MIN_VALUE),
                () -> d.dividedBy(-1), () -> d.multipliedBy(-1))); break;
            case 34: {
                Duration du = rng.chance(50) ? Duration.ofSeconds(Long.MIN_VALUE, rng.between(0, 3)) : durations[rng.nextInt(5)];
                r(d + ".minus(" + du + ")/plus/compare", () -> all(() -> d.minus(du), () -> d.plus(du), () -> d.compareTo(du), () -> du.negated(), () -> du.abs()));
                break;
            }
            case 30: r(d + ".plus(" + a + ", each unit)", () -> eachUnit(z -> d.plus(a, z))); break;
            case 31: r("Duration.of(" + a + ", each unit)", () -> eachUnit(z -> Duration.of(a, z))); break;
            case 32: r(d + ".plus(" + a + ", each unit) twice", () -> eachUnit(z -> d.plus(a, z).plus(a, z))); break;
            case 0: r("Duration.ofSeconds(" + a + ", " + b + ") -> " + s, () -> durations[s] = Duration.ofSeconds(a, b)); break;
            case 1: r("Duration.ofDays(" + a + ")", () -> Duration.ofDays(a)); break;
            case 2: r("Duration.ofHours(" + a + ")", () -> Duration.ofHours(a)); break;
            case 3: r("Duration.ofMinutes(" + a + ")", () -> Duration.ofMinutes(a)); break;
            case 4: r("Duration.ofMillis(" + a + ") -> " + s, () -> durations[s] = Duration.ofMillis(a)); break;
            case 5: r("Duration.ofNanos(" + a + ") -> " + s, () -> durations[s] = Duration.ofNanos(a)); break;
            case 6: r("Duration.of(" + a + ", " + u + ") -> " + s, () -> durations[s] = Duration.of(a, u)); break;
            case 7: r(d + ".plus(" + a + ", " + u + ") -> " + s, () -> durations[s] = d.plus(a, u)); break;
            case 8: r(d + ".plus(" + e + ") -> " + s, () -> durations[s] = d.plus(e)); break;
            case 9: r(d + ".minus(" + e + ") -> " + s, () -> durations[s] = d.minus(e)); break;
            case 10: r(d + ".plusDays(" + a + ")", () -> d.plusDays(a)); break;
            case 11: r(d + ".plusHours(" + a + ")", () -> d.plusHours(a)); break;
            case 12: r(d + ".plusMinutes(" + a + ")", () -> d.plusMinutes(a)); break;
            case 13: r(d + ".plusSeconds(" + a + ") -> " + s, () -> durations[s] = d.plusSeconds(a)); break;
            case 14: r(d + ".plusMillis(" + a + ")", () -> d.plusMillis(a)); break;
            case 15: r(d + ".plusNanos(" + a + ")", () -> d.plusNanos(a)); break;
            case 16: r(d + ".minusDays(" + a + ")", () -> d.minusDays(a)); break;
            case 17: r(d + ".minusSeconds(" + a + ")", () -> d.minusSeconds(a)); break;
            case 18: r(d + ".minusMillis(" + a + ")", () -> d.minusMillis(a)); break;
            case 19: r(d + ".minusNanos(" + a + ")", () -> d.minusNanos(a)); break;
            case 20: r(d + ".multipliedBy(" + a + ") -> " + s, () -> durations[s] = d.multipliedBy(a)); break;
            case 21: r(d + ".dividedBy(" + a + ") -> " + s, () -> durations[s] = d.dividedBy(a)); break;
            case 22: r(d + ".negated()/abs()", () -> d.negated() + " " + d.abs()); break;
            case 23: r(d + ".toDays/Hours/Minutes/Seconds", () -> d.toDays() + " " + d.toHours() + " " + d.toMinutes() + " " + d.toSeconds()); break;
            case 24: r(d + ".toMillis()", () -> d.toMillis()); break;
            case 25: r(d + ".toNanos()", () -> d.toNanos()); break;
            case 26: r(d + " parts", () -> d.toHoursPart() + " " + d.toMinutesPart() + " " + d.toSecondsPart() + " " + d.toMillisPart() + " " + d.getNano() + " " + d.isZero() + " " + d.isNegative()); break;
            case 27: r(d + ".compareTo(" + e + ") raw", () -> d.compareTo(e) + " " + d.hashCode() + " " + d.equals(e)); break;
            case 28: r(d + ".plus(" + d + " x " + e + ")", () -> d.plus(e).multipliedBy(3).dividedBy(2)); break;
            default: {
                LocalDateTime p = ldts[rng.nextInt(5)];
                LocalDateTime q = ldts[rng.nextInt(5)];
                r("Duration.between(" + p + ", " + q + ")", () -> Duration.between(p, q));
            }
        }
    }

    public static void main(String[] args) {
        long seed = Long.parseLong(args[0]);
        int ops = Integer.parseInt(args[1]);
        rng = new Rng(seed);
        fill();
        for (int n = 0; n < ops; n++) {
            if (n % 600 == 599) {
                fill();
            }
            switch (rng.nextInt(10)) {
                case 0:
                case 1:
                case 2: opDate(); break;
                case 3: opPeriod(); break;
                case 4: opTime(); break;
                case 5:
                case 6: opLdt(); break;
                case 7:
                case 8: opInstant(); break;
                default: opDuration();
            }
        }
        Out.flush();
    }
}
