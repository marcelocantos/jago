package gen.time;

import gen.common.Out;
import gen.common.Rng;
import java.time.Clock;
import java.time.DateTimeException;
import java.time.DayOfWeek;
import java.time.Duration;
import java.time.Instant;
import java.time.LocalDate;
import java.time.LocalDateTime;
import java.time.LocalTime;
import java.time.Month;
import java.time.OffsetDateTime;
import java.time.Period;
import java.time.ZoneId;
import java.time.ZoneOffset;
import java.time.ZonedDateTime;
import java.time.format.DateTimeFormatter;
import java.time.temporal.ChronoField;
import java.time.temporal.ChronoUnit;
import java.time.temporal.UnsupportedTemporalTypeException;
import java.time.zone.ZoneRulesException;
import java.util.function.Supplier;

/**
 * java.time: dates, times, date-times, instants, offsets and zones,
 * durations and periods, made from random and extreme values, moved by
 * random and overflowing amounts in every unit, compared, converted,
 * read field by field, printed and parsed, and formatted and parsed
 * through DateTimeFormatter patterns built from the letters the runtime
 * implements. Each operation prints its result or the exception.
 *
 * Arguments: seed, number of operations.
 */
public class Main {
    static Rng rng;

    static final LocalDate[] dates = new LocalDate[4];
    static final LocalTime[] times = new LocalTime[4];
    static final LocalDateTime[] ldts = new LocalDateTime[4];
    static final Instant[] instants = new Instant[4];
    static final Duration[] durations = new Duration[4];
    static final Period[] periods = new Period[4];
    static final OffsetDateTime[] odts = new OffsetDateTime[4];
    static final ZonedDateTime[] zdts = new ZonedDateTime[4];

    static final String[] ZONE_IDS = {"UTC", "Z", "GMT", "+05:30", "-08:00", "UTC+01:00", "GMT-03:00",
        "Asia/Tokyo", "Europe/Paris", "America/New_York", "Australia/Sydney", "Europe/London", "Asia/Kolkata"};
    static final String[] BAD_ZONE_IDS = {"Mars/Base", "+25:00", "", "UTC+", "+5", "GMT+1:5", "Europe/Pariss"};
    static final String PATTERN_LETTERS = "uyDMLdQqEahKkHmsSn";
    static final String[] LITERALS = {"-", ":", " ", "/", ".", ",", "'T'", "''", "'at'"};

    static void r(String what, Supplier<Object> s) {
        Out.op(what);
        try {
            Out.val(s.get());
        } catch (Throwable t) {
            Out.ex(t);
        }
    }

    static int year() {
        int k = rng.nextInt(100);
        if (k < 75) {
            return rng.between(1900, 2100);
        }
        if (k < 85) {
            return rng.between(-3000, 3000);
        }
        if (k < 92) {
            return rng.chance(50) ? rng.between(999_999_990, 999_999_999) : rng.between(-999_999_999, -999_999_990);
        }
        return rng.between(-5, 5);
    }

    static long amount() {
        int k = rng.nextInt(100);
        if (k < 55) {
            return rng.between(-400, 400);
        }
        if (k < 75) {
            return rng.between(-5_000_000, 5_000_000);
        }
        if (k < 85) {
            return rng.nextLong() >> rng.between(1, 62);
        }
        long[] edge = {Long.MAX_VALUE, Long.MIN_VALUE, Long.MAX_VALUE / 1000, Long.MIN_VALUE / 1000, 365_000_000_000L, -365_000_000_000L,
            Integer.MAX_VALUE, Integer.MIN_VALUE, 86_400_000_000_000L, 0, 1, -1};
        return edge[rng.nextInt(edge.length)];
    }

    static int smallInt() {
        int k = rng.nextInt(100);
        if (k < 85) {
            return rng.between(-3, 70);
        }
        int[] edge = {Integer.MAX_VALUE, Integer.MIN_VALUE, 366, 367, 999_999_999, 1_000_000_000, -1};
        return edge[rng.nextInt(edge.length)];
    }

    static LocalDate newDate() {
        int y = year();
        int k = rng.nextInt(100);
        if (k < 90) {
            int m = rng.between(1, 12);
            return LocalDate.of(y, m, rng.between(1, Month.of(m).length(y % 4 == 0 && (y % 100 != 0 || y % 400 == 0))));
        }
        return rng.chance(50) ? LocalDate.MIN : LocalDate.MAX;
    }

    static LocalTime newTime() {
        int k = rng.nextInt(100);
        if (k < 80) {
            return LocalTime.of(rng.between(0, 23), rng.between(0, 59), rng.between(0, 59), rng.chance(50) ? rng.between(0, 999_999_999) : rng.between(0, 999) * 1_000_000);
        }
        LocalTime[] edge = {LocalTime.MIDNIGHT, LocalTime.NOON, LocalTime.MAX, LocalTime.MIN};
        return edge[rng.nextInt(edge.length)];
    }

    static ZoneOffset newOffset() {
        int k = rng.nextInt(100);
        if (k < 60) {
            return ZoneOffset.ofHours(rng.between(-18, 18));
        }
        if (k < 85) {
            int h = rng.between(-17, 17);
            int m = rng.between(0, 59);
            return ZoneOffset.ofHoursMinutes(h, h < 0 ? -m : m);
        }
        return ZoneOffset.ofTotalSeconds(rng.between(-64800, 64800));
    }

    static ZoneId newZone() {
        if (rng.chance(30)) {
            return newOffset();
        }
        return ZoneId.of(ZONE_IDS[rng.nextInt(ZONE_IDS.length)]);
    }

    static Instant newInstant() {
        int k = rng.nextInt(100);
        if (k < 70) {
            return Instant.ofEpochSecond(rng.between(-2_000_000_000, 2_000_000_000) * 2L, rng.between(0, 999_999_999));
        }
        if (k < 85) {
            return Instant.ofEpochMilli(rng.nextLong() >> rng.between(10, 30));
        }
        Instant[] edge = {Instant.EPOCH, Instant.MAX, Instant.MIN};
        return edge[rng.nextInt(edge.length)];
    }

    static Duration newDuration() {
        int k = rng.nextInt(100);
        if (k < 50) {
            return Duration.ofSeconds(rng.between(-1_000_000, 1_000_000), rng.between(-2_000_000_000, 2_000_000_000));
        }
        if (k < 70) {
            return Duration.ofMillis(rng.nextLong() >> rng.between(20, 50));
        }
        if (k < 80) {
            return Duration.ofNanos(rng.nextLong() >> rng.between(0, 40));
        }
        if (k < 90) {
            return Duration.ofMinutes(rng.between(-100_000, 100_000));
        }
        return rng.chance(50) ? Duration.ZERO : Duration.ofSeconds(Long.MAX_VALUE, 999_999_999);
    }

    static Period newPeriod() {
        if (rng.chance(80)) {
            return Period.of(rng.between(-30, 30), rng.between(-30, 30), rng.between(-400, 400));
        }
        return Period.of(smallInt(), smallInt(), smallInt());
    }

    static ChronoUnit unit() {
        ChronoUnit[] all = ChronoUnit.values();
        return all[rng.nextInt(all.length)];
    }

    static ChronoField field() {
        ChronoField[] all = ChronoField.values();
        return all[rng.nextInt(all.length)];
    }

    static LocalDateTime newLdt() {
        return LocalDateTime.of(newDate(), newTime());
    }

    static <T> T pick(T[] pool) {
        return pool[rng.nextInt(pool.length)];
    }

    static int slot() {
        return rng.nextInt(4);
    }

    static DateTimeFormatter newFormatter() {
        int k = rng.nextInt(100);
        if (k < 15) {
            DateTimeFormatter[] iso = {DateTimeFormatter.ISO_LOCAL_DATE, DateTimeFormatter.ISO_LOCAL_TIME,
                DateTimeFormatter.ISO_LOCAL_DATE_TIME, DateTimeFormatter.ISO_DATE, DateTimeFormatter.BASIC_ISO_DATE};
            return iso[rng.nextInt(iso.length)];
        }
        return DateTimeFormatter.ofPattern(pattern());
    }

    static String pattern() {
        StringBuilder b = new StringBuilder();
        int n = rng.between(1, 5);
        for (int i = 0; i < n; i++) {
            if (i > 0 && rng.chance(70)) {
                b.append(LITERALS[rng.nextInt(LITERALS.length)]);
            }
            char c = PATTERN_LETTERS.charAt(rng.nextInt(PATTERN_LETTERS.length()));
            int count = rng.chance(85) ? rng.between(1, 4) : rng.between(5, 10);
            for (int j = 0; j < count; j++) {
                b.append(c);
            }
        }
        if (rng.chance(3)) {
            b.append(rng.chance(50) ? "'open" : "#");
        }
        return b.toString();
    }

    static Object temporal() {
        switch (rng.nextInt(6)) {
            case 0: return dates[rng.nextInt(4)];
            case 1: return times[rng.nextInt(4)];
            case 2: return ldts[rng.nextInt(4)];
            case 3: return instants[rng.nextInt(4)];
            case 4: return odts[rng.nextInt(4)];
            default: return zdts[rng.nextInt(4)];
        }
    }

    static void opDate() {
        LocalDate d = dates[rng.nextInt(4)];
        LocalDate e = dates[rng.nextInt(4)];
        long a = amount();
        int i = smallInt();
        ChronoUnit u = unit();
        ChronoField f = field();
        int s = slot();
        switch (rng.nextInt(46)) {
            case 0: {
                int y = rng.chance(95) ? year() : smallInt(), m = rng.chance(90) ? rng.between(1, 12) : smallInt(), dd = rng.chance(90) ? rng.between(1, 31) : smallInt();
                r("LocalDate.of(" + y + ", " + m + ", " + dd + ") -> " + s, () -> dates[s] = LocalDate.of(y, m, dd));
                break;
            }
            case 1: {
                int y = year();
                Month m = Month.of(rng.between(1, 12));
                int dd = rng.between(0, 32);
                r("LocalDate.of(" + y + ", " + m + ", " + dd + ") -> " + s, () -> dates[s] = LocalDate.of(y, m, dd));
                break;
            }
            case 2: {
                long ed = rng.chance(80) ? rng.between(-1_000_000, 1_000_000) : a;
                r("LocalDate.ofEpochDay(" + ed + ") -> " + s, () -> dates[s] = LocalDate.ofEpochDay(ed));
                break;
            }
            case 3: {
                int y = year();
                int dy = rng.chance(85) ? rng.between(1, 366) : smallInt();
                r("LocalDate.ofYearDay(" + y + ", " + dy + ") -> " + s, () -> dates[s] = LocalDate.ofYearDay(y, dy));
                break;
            }
            case 4: {
                String t = mutate(d.toString());
                r("LocalDate.parse(\"" + t + "\") -> " + s, () -> dates[s] = LocalDate.parse(t));
                break;
            }
            case 5: r(d + ".atStartOfDay()", () -> d.atStartOfDay()); break;
            case 6: {
                ZoneId z = newZone();
                r(d + ".atStartOfDay(" + z + ")", () -> d.atStartOfDay(z));
                break;
            }
            case 7: {
                int h = rng.chance(90) ? rng.between(0, 23) : smallInt(), m = rng.chance(90) ? rng.between(0, 59) : smallInt();
                r(d + ".atTime(" + h + ", " + m + ")", () -> d.atTime(h, m));
                break;
            }
            case 8: {
                int h = rng.between(0, 23), m = rng.between(0, 59), sec = rng.chance(90) ? rng.between(0, 59) : smallInt();
                r(d + ".atTime(" + h + ", " + m + ", " + sec + ")", () -> d.atTime(h, m, sec));
                break;
            }
            case 9: {
                LocalTime t = times[rng.nextInt(4)];
                r(d + ".atTime(" + t + ") -> ldt " + s, () -> ldts[s] = d.atTime(t));
                break;
            }
            case 10: r(d + ".compareTo(" + e + ")", () -> Integer.signum(d.compareTo(e))); break;
            case 11: {
                LocalDate to = d.getYear() > -999_999_000 && d.getYear() < 999_999_000 && rng.chance(80) ? d.plusDays(rng.between(-3, 6)) : e;
                r(d + ".datesUntil(" + to + ") (first 4, count if short)", () -> {
                    long days = to.toEpochDay() - d.toEpochDay();
                    if (days > 20) {
                        return "long range of " + days;
                    }
                    return d.datesUntil(to).toList();
                });
                break;
            }
            case 12: r(d + ".equals(" + e + ")", () -> d.equals(e)); break;
            case 13: r(d + ".get(" + f + ")", () -> d.get(f)); break;
            case 14: r(d + ".getLong(" + f + ")", () -> d.getLong(f)); break;
            case 15: r(d + " fields", () -> d.getYear() + " " + d.getMonthValue() + " " + d.getMonth() + " " + d.getDayOfMonth() + " " + d.getDayOfYear() + " " + d.getDayOfWeek() + " " + d.isLeapYear() + " " + d.lengthOfMonth() + " " + d.lengthOfYear() + " " + d.toEpochDay() + " " + d.hashCode()); break;
            case 16: r(d + ".isAfter/isBefore/isEqual(" + e + ")", () -> d.isAfter(e) + " " + d.isBefore(e) + " " + d.isEqual(e)); break;
            case 17: r(d + ".minus(" + a + ", " + u + ") -> " + s, () -> dates[s] = d.minus(a, u)); break;
            case 18: r(d + ".plus(" + a + ", " + u + ") -> " + s, () -> dates[s] = d.plus(a, u)); break;
            case 19: {
                Period p = periods[rng.nextInt(4)];
                r(d + ".plus(" + p + ") -> " + s, () -> dates[s] = d.plus(p));
                break;
            }
            case 20: {
                Period p = periods[rng.nextInt(4)];
                r(d + ".minus(" + p + ") -> " + s, () -> dates[s] = d.minus(p));
                break;
            }
            case 21: {
                Duration du = durations[rng.nextInt(4)];
                r(d + ".plus(" + du + ")", () -> d.plus(du));
                break;
            }
            case 22: r(d + ".plusDays(" + a + ") -> " + s, () -> dates[s] = d.plusDays(a)); break;
            case 23: r(d + ".minusDays(" + a + ") -> " + s, () -> dates[s] = d.minusDays(a)); break;
            case 24: r(d + ".plusWeeks(" + a + ") -> " + s, () -> dates[s] = d.plusWeeks(a)); break;
            case 25: r(d + ".minusWeeks(" + a + ") -> " + s, () -> dates[s] = d.minusWeeks(a)); break;
            case 26: r(d + ".plusMonths(" + a + ") -> " + s, () -> dates[s] = d.plusMonths(a)); break;
            case 27: r(d + ".minusMonths(" + a + ") -> " + s, () -> dates[s] = d.minusMonths(a)); break;
            case 28: r(d + ".plusYears(" + a + ") -> " + s, () -> dates[s] = d.plusYears(a)); break;
            case 29: r(d + ".minusYears(" + a + ") -> " + s, () -> dates[s] = d.minusYears(a)); break;
            case 30: r(d + ".until(" + e + ")", () -> d.until(e)); break;
            case 31: r(d + ".until(" + e + ", " + u + ")", () -> d.until(e, u)); break;
            case 32: {
                Object t = temporal();
                r(d + ".until(" + t + ", " + u + ")", () -> d.until((java.time.temporal.Temporal) t, u));
                break;
            }
            case 33: r(d + ".withDayOfMonth(" + i + ")", () -> d.withDayOfMonth(i)); break;
            case 34: r(d + ".withDayOfYear(" + i + ")", () -> d.withDayOfYear(i)); break;
            case 35: r(d + ".withMonth(" + i + ")", () -> d.withMonth(i)); break;
            case 36: {
                int y = rng.chance(80) ? year() : i;
                r(d + ".withYear(" + y + ") -> " + s, () -> dates[s] = d.withYear(y));
                break;
            }
            case 37: {
                Clock c = Clock.fixed(instants[rng.nextInt(4)], newZone());
                r("LocalDate.now(" + c + ")", () -> LocalDate.now(c));
                break;
            }
            case 38: {
                ZoneId z = newZone();
                r("LocalDate.now(" + z + ") is after 2026-01-01", () -> LocalDate.now(z).isAfter(LocalDate.of(2026, 1, 1)));
                break;
            }
            case 39: r("LocalDate.EPOCH/MIN/MAX", () -> LocalDate.EPOCH + " " + LocalDate.MIN + " " + LocalDate.MAX); break;
            case 40: r(d + ".toString()", () -> d.toString()); break;
            case 41: r(d + ".format(fmt)", () -> fmtCheck(d)); break;
            case 42: r(d + ".until(" + e + ") normalized", () -> d.until(e).normalized()); break;
            case 43: r("Period.between(" + d + ", " + e + ") -> " + s, () -> periods[s] = Period.between(d, e)); break;
            case 44: r("ChronoUnit." + u + ".between(" + d + ", " + e + ")", () -> u.between(d, e)); break;
            default: r("DayOfWeek.from(" + d + ")", () -> DayOfWeek.from(d)); break;
        }
    }

    static String mutate(String t) {
        int k = rng.nextInt(100);
        if (k < 70 || t.isEmpty()) {
            return t;
        }
        int p = rng.nextInt(t.length());
        if (k < 80) {
            return t.substring(0, p);
        }
        if (k < 90) {
            return t.substring(0, p) + "9" + t.substring(Math.min(t.length(), p + 1));
        }
        return t.substring(0, p) + "x" + t.substring(p);
    }

    /**
     * The fields of a java.time.format.Parsed in a message, sorted: the
     * JDK prints them in the order of a HashMap keyed by ChronoField,
     * which follows identity hashes (named in the README's known
     * differences).
     */
    static String sortParsedFields(String s) {
        int i = s.indexOf('{');
        int j = i < 0 ? -1 : s.indexOf('}', i);
        if (j < 0) {
            return s;
        }
        String[] parts = s.substring(i + 1, j).split(", ");
        java.util.Arrays.sort(parts);
        return s.substring(0, i + 1) + String.join(", ", parts) + s.substring(j);
    }

    /** Formats t with a random formatter and parses the text back. */
    static String fmtCheck(Object t) {
        DateTimeFormatter f;
        String p = "";
        try {
            f = newFormatter();
            p = f.toString();
        } catch (IllegalArgumentException x) {
            return "ofPattern: " + x;
        }
        String text;
        if (t instanceof LocalDate) {
            text = ((LocalDate) t).format(f);
        } else if (t instanceof LocalTime) {
            text = ((LocalTime) t).format(f);
        } else if (t instanceof LocalDateTime) {
            text = ((LocalDateTime) t).format(f);
        } else if (t instanceof ZonedDateTime) {
            text = ((ZonedDateTime) t).format(f);
        } else if (t instanceof OffsetDateTime) {
            text = ((OffsetDateTime) t).format(f);
        } else {
            text = f.format((java.time.temporal.TemporalAccessor) t);
        }
        String m = mutate(text);
        String back;
        try {
            int which = rng.nextInt(3);
            back = which == 0 ? LocalDate.parse(m, f).toString()
                : which == 1 ? LocalTime.parse(m, f).toString()
                : LocalDateTime.parse(m, f).toString();
        } catch (Exception x) {
            back = sortParsedFields(x.toString());
        }
        return "[" + p + "] " + text + " | parse " + m + " -> " + back;
    }

    static void opTime() {
        LocalTime t = times[rng.nextInt(4)];
        LocalTime o = times[rng.nextInt(4)];
        long a = amount();
        int i = smallInt();
        ChronoUnit u = unit();
        ChronoField f = field();
        int s = slot();
        switch (rng.nextInt(28)) {
            case 0: {
                int h = rng.chance(90) ? rng.between(0, 23) : smallInt(), m = rng.chance(90) ? rng.between(0, 59) : smallInt();
                r("LocalTime.of(" + h + ", " + m + ") -> " + s, () -> times[s] = LocalTime.of(h, m));
                break;
            }
            case 1: {
                int h = rng.between(0, 23), m = rng.between(0, 59), sec = rng.chance(90) ? rng.between(0, 59) : smallInt();
                r("LocalTime.of(" + h + ", " + m + ", " + sec + ") -> " + s, () -> times[s] = LocalTime.of(h, m, sec));
                break;
            }
            case 2: {
                int h = rng.between(0, 23), m = rng.between(0, 59), sec = rng.between(0, 59), n = rng.chance(90) ? rng.between(0, 999_999_999) : smallInt();
                r("LocalTime.of(" + h + ", " + m + ", " + sec + ", " + n + ") -> " + s, () -> times[s] = LocalTime.of(h, m, sec, n));
                break;
            }
            case 3: {
                long sd = rng.chance(85) ? rng.between(-10, 86_410) : a;
                r("LocalTime.ofSecondOfDay(" + sd + ") -> " + s, () -> times[s] = LocalTime.ofSecondOfDay(sd));
                break;
            }
            case 4: {
                String x = mutate(t.toString());
                r("LocalTime.parse(\"" + x + "\") -> " + s, () -> times[s] = LocalTime.parse(x));
                break;
            }
            case 5: r(t + ".compareTo(" + o + ")", () -> Integer.signum(t.compareTo(o))); break;
            case 6: r(t + ".equals(" + o + ")", () -> t.equals(o) + " " + t.isAfter(o) + " " + t.isBefore(o)); break;
            case 7: r(t + ".get(" + f + ")", () -> t.get(f)); break;
            case 8: r(t + ".getLong(" + f + ")", () -> t.getLong(f)); break;
            case 9: r(t + " fields", () -> t.getHour() + " " + t.getMinute() + " " + t.getSecond() + " " + t.getNano() + " " + t.toSecondOfDay() + " " + t.toNanoOfDay() + " " + t.hashCode()); break;
            case 10: r(t + ".plusHours(" + a + ") -> " + s, () -> times[s] = t.plusHours(a)); break;
            case 11: r(t + ".minusHours(" + a + ") -> " + s, () -> times[s] = t.minusHours(a)); break;
            case 12: r(t + ".plusMinutes(" + a + ") -> " + s, () -> times[s] = t.plusMinutes(a)); break;
            case 13: r(t + ".minusMinutes(" + a + ") -> " + s, () -> times[s] = t.minusMinutes(a)); break;
            case 14: r(t + ".plusSeconds(" + a + ") -> " + s, () -> times[s] = t.plusSeconds(a)); break;
            case 15: r(t + ".minusSeconds(" + a + ") -> " + s, () -> times[s] = t.minusSeconds(a)); break;
            case 16: r(t + ".plusNanos(" + a + ") -> " + s, () -> times[s] = t.plusNanos(a)); break;
            case 17: r(t + ".truncatedTo(" + u + ")", () -> t.truncatedTo(u)); break;
            case 18: r(t + ".withHour(" + i + ")", () -> t.withHour(i)); break;
            case 19: r(t + ".withMinute(" + i + ")", () -> t.withMinute(i)); break;
            case 20: r(t + ".withSecond(" + i + ")", () -> t.withSecond(i)); break;
            case 21: {
                int n = rng.chance(80) ? rng.between(0, 999_999_999) : i;
                r(t + ".withNano(" + n + ") -> " + s, () -> times[s] = t.withNano(n));
                break;
            }
            case 22: r("LocalTime.MIN/MAX/MIDNIGHT/NOON", () -> LocalTime.MIN + " " + LocalTime.MAX + " " + LocalTime.MIDNIGHT + " " + LocalTime.NOON); break;
            case 23: r(t + ".toString()", () -> t.toString()); break;
            case 24: r(t + ".format(fmt)", () -> fmtCheck(t)); break;
            case 25: r("ChronoUnit." + u + ".between(" + t + ", " + o + ")", () -> u.between(t, o)); break;
            case 26: {
                String x = mutate(t.toString());
                r("LocalTime.parse(\"" + x + "\", ISO_LOCAL_TIME)", () -> LocalTime.parse(x, DateTimeFormatter.ISO_LOCAL_TIME));
                break;
            }
            default: {
                LocalDate d = dates[rng.nextInt(4)];
                r("LocalDateTime.of(" + d + ", " + t + ") -> " + s, () -> ldts[s] = LocalDateTime.of(d, t));
            }
        }
    }

    static void opLdt() {
        LocalDateTime d = ldts[rng.nextInt(4)];
        LocalDateTime e = ldts[rng.nextInt(4)];
        long a = amount();
        int i = smallInt();
        ChronoUnit u = unit();
        ChronoField f = field();
        int s = slot();
        ZoneOffset off = newOffset();
        switch (rng.nextInt(46)) {
            case 0: {
                int y = year(), mo = rng.between(1, 12), dd = rng.chance(90) ? rng.between(1, 28) : smallInt(), h = rng.between(0, 23), mi = rng.between(0, 59);
                r("LocalDateTime.of(" + y + ", " + mo + ", " + dd + ", " + h + ", " + mi + ") -> " + s, () -> ldts[s] = LocalDateTime.of(y, mo, dd, h, mi));
                break;
            }
            case 1: {
                int y = year(), mo = rng.between(1, 12), dd = rng.between(1, 28), h = rng.between(0, 23), mi = rng.between(0, 59), sec = rng.chance(90) ? rng.between(0, 59) : smallInt();
                r("LocalDateTime.of(" + y + ", " + mo + ", " + dd + ", " + h + ", " + mi + ", " + sec + ") -> " + s, () -> ldts[s] = LocalDateTime.of(y, mo, dd, h, mi, sec));
                break;
            }
            case 2: {
                int y = year(), mo = rng.between(1, 12), dd = rng.between(1, 28), h = rng.between(0, 23), mi = rng.between(0, 59), sec = rng.between(0, 59), n = rng.chance(90) ? rng.between(0, 999_999_999) : smallInt();
                r("LocalDateTime.of(" + y + ", " + mo + ", " + dd + ", " + h + ", " + mi + ", " + sec + ", " + n + ") -> " + s, () -> ldts[s] = LocalDateTime.of(y, mo, dd, h, mi, sec, n));
                break;
            }
            case 3: {
                long es = rng.chance(80) ? rng.nextLong() >> rng.between(25, 40) : a;
                int n = rng.chance(90) ? rng.between(0, 999_999_999) : smallInt();
                r("LocalDateTime.ofEpochSecond(" + es + ", " + n + ", " + off + ") -> " + s, () -> ldts[s] = LocalDateTime.ofEpochSecond(es, n, off));
                break;
            }
            case 4: {
                Instant in = instants[rng.nextInt(4)];
                ZoneId z = newZone();
                r("LocalDateTime.ofInstant(" + in + ", " + z + ") -> " + s, () -> ldts[s] = LocalDateTime.ofInstant(in, z));
                break;
            }
            case 5: {
                String x = mutate(d.toString());
                r("LocalDateTime.parse(\"" + x + "\") -> " + s, () -> ldts[s] = LocalDateTime.parse(x));
                break;
            }
            case 6: {
                String x = mutate(d.toString());
                r("LocalDateTime.parse(\"" + x + "\", ISO_LOCAL_DATE_TIME)", () -> LocalDateTime.parse(x, DateTimeFormatter.ISO_LOCAL_DATE_TIME));
                break;
            }
            case 7: r(d + ".atOffset(" + off + ") -> odt " + s, () -> odts[s] = d.atOffset(off)); break;
            case 8: {
                ZoneId z = newZone();
                r(d + ".atZone(" + z + ") -> zdt " + s, () -> zdts[s] = d.atZone(z));
                break;
            }
            case 9: r(d + ".compareTo(" + e + ")", () -> Integer.signum(d.compareTo(e))); break;
            case 10: r(d + ".equals(" + e + ")", () -> d.equals(e) + " " + d.isAfter(e) + " " + d.isBefore(e) + " " + d.isEqual(e)); break;
            case 11: r(d + ".get(" + f + ")", () -> d.get(f)); break;
            case 12: r(d + ".getLong(" + f + ")", () -> d.getLong(f)); break;
            case 13: r(d + " fields", () -> d.getYear() + " " + d.getMonthValue() + " " + d.getMonth() + " " + d.getDayOfMonth() + " " + d.getDayOfYear() + " " + d.getDayOfWeek() + " " + d.getHour() + " " + d.getMinute() + " " + d.getSecond() + " " + d.getNano() + " " + d.toLocalDate() + " " + d.toLocalTime() + " " + d.hashCode()); break;
            case 14: r(d + ".minus(" + a + ", " + u + ") -> " + s, () -> ldts[s] = d.minus(a, u)); break;
            case 15: r(d + ".plus(" + a + ", " + u + ") -> " + s, () -> ldts[s] = d.plus(a, u)); break;
            case 16: r(d + ".plusDays(" + a + ") -> " + s, () -> ldts[s] = d.plusDays(a)); break;
            case 17: r(d + ".minusDays(" + a + ") -> " + s, () -> ldts[s] = d.minusDays(a)); break;
            case 18: r(d + ".plusHours(" + a + ") -> " + s, () -> ldts[s] = d.plusHours(a)); break;
            case 19: r(d + ".minusHours(" + a + ") -> " + s, () -> ldts[s] = d.minusHours(a)); break;
            case 20: r(d + ".plusMinutes(" + a + ") -> " + s, () -> ldts[s] = d.plusMinutes(a)); break;
            case 21: r(d + ".minusMinutes(" + a + ") -> " + s, () -> ldts[s] = d.minusMinutes(a)); break;
            case 22: r(d + ".plusSeconds(" + a + ") -> " + s, () -> ldts[s] = d.plusSeconds(a)); break;
            case 23: r(d + ".minusSeconds(" + a + ") -> " + s, () -> ldts[s] = d.minusSeconds(a)); break;
            case 24: r(d + ".plusNanos(" + a + ") -> " + s, () -> ldts[s] = d.plusNanos(a)); break;
            case 25: r(d + ".plusWeeks(" + a + ") -> " + s, () -> ldts[s] = d.plusWeeks(a)); break;
            case 26: r(d + ".minusWeeks(" + a + ") -> " + s, () -> ldts[s] = d.minusWeeks(a)); break;
            case 27: r(d + ".plusMonths(" + a + ") -> " + s, () -> ldts[s] = d.plusMonths(a)); break;
            case 28: r(d + ".minusMonths(" + a + ") -> " + s, () -> ldts[s] = d.minusMonths(a)); break;
            case 29: r(d + ".plusYears(" + a + ") -> " + s, () -> ldts[s] = d.plusYears(a)); break;
            case 30: r(d + ".minusYears(" + a + ") -> " + s, () -> ldts[s] = d.minusYears(a)); break;
            case 31: r(d + ".toEpochSecond(" + off + ")", () -> d.toEpochSecond(off)); break;
            case 32: r(d + ".toInstant(" + off + ") -> instant " + s, () -> instants[s] = d.toInstant(off)); break;
            case 33: r(d + ".truncatedTo(" + u + ")", () -> d.truncatedTo(u)); break;
            case 34: r(d + ".until(" + e + ", " + u + ")", () -> d.until(e, u)); break;
            case 35: r(d + ".withDayOfMonth(" + i + ")", () -> d.withDayOfMonth(i)); break;
            case 36: r(d + ".withHour(" + i + ")", () -> d.withHour(i)); break;
            case 37: r(d + ".withMinute(" + i + ")", () -> d.withMinute(i)); break;
            case 38: r(d + ".withMonth(" + i + ")", () -> d.withMonth(i)); break;
            case 39: r(d + ".withNano(" + i + ")", () -> d.withNano(i)); break;
            case 40: r(d + ".withSecond(" + i + ")", () -> d.withSecond(i)); break;
            case 41: {
                int y = rng.chance(80) ? year() : i;
                r(d + ".withYear(" + y + ") -> " + s, () -> ldts[s] = d.withYear(y));
                break;
            }
            case 42: {
                Clock c = Clock.fixed(instants[rng.nextInt(4)], newZone());
                r("LocalDateTime.now(" + c + ")", () -> LocalDateTime.now(c));
                break;
            }
            case 43: r(d + ".format(fmt)", () -> fmtCheck(d)); break;
            case 44: r("ChronoUnit." + u + ".between(" + d + ", " + e + ")", () -> u.between(d, e)); break;
            default: r(d + ".toString()", () -> d.toString()); break;
        }
    }

    static void opInstant() {
        Instant t = instants[rng.nextInt(4)];
        Instant o = instants[rng.nextInt(4)];
        long a = amount();
        ChronoUnit u = unit();
        int s = slot();
        switch (rng.nextInt(26)) {
            case 0: {
                long sec = rng.chance(80) ? rng.nextLong() >> rng.between(25, 40) : a;
                r("Instant.ofEpochSecond(" + sec + ") -> " + s, () -> instants[s] = Instant.ofEpochSecond(sec));
                break;
            }
            case 1: {
                long sec = rng.chance(80) ? rng.nextLong() >> rng.between(25, 40) : a;
                long n = rng.chance(70) ? rng.between(0, 999_999_999) : amount();
                r("Instant.ofEpochSecond(" + sec + ", " + n + ") -> " + s, () -> instants[s] = Instant.ofEpochSecond(sec, n));
                break;
            }
            case 2: r("Instant.ofEpochMilli(" + a + ") -> " + s, () -> instants[s] = Instant.ofEpochMilli(a)); break;
            case 3: {
                String x = mutate(t.toString());
                r("Instant.parse(\"" + x + "\") -> " + s, () -> instants[s] = Instant.parse(x));
                break;
            }
            case 4: {
                ZoneOffset off = newOffset();
                r(t + ".atOffset(" + off + ") -> odt " + s, () -> odts[s] = t.atOffset(off));
                break;
            }
            case 5: {
                ZoneId z = newZone();
                r(t + ".atZone(" + z + ") -> zdt " + s, () -> zdts[s] = t.atZone(z));
                break;
            }
            case 6: r(t + ".compareTo(" + o + ")", () -> Integer.signum(t.compareTo(o)) + " " + t.equals(o) + " " + t.isAfter(o) + " " + t.isBefore(o)); break;
            case 7: r(t + " fields", () -> t.getEpochSecond() + " " + t.getNano() + " " + t.hashCode()); break;
            case 8: r(t + ".toEpochMilli()", () -> t.toEpochMilli()); break;
            case 9: r(t + ".minus(" + a + ", " + u + ") -> " + s, () -> instants[s] = t.minus(a, u)); break;
            case 10: r(t + ".plus(" + a + ", " + u + ") -> " + s, () -> instants[s] = t.plus(a, u)); break;
            case 11: {
                Duration d = durations[rng.nextInt(4)];
                r(t + ".plus(" + d + ") -> " + s, () -> instants[s] = t.plus(d));
                break;
            }
            case 12: {
                Duration d = durations[rng.nextInt(4)];
                r(t + ".minus(" + d + ") -> " + s, () -> instants[s] = t.minus(d));
                break;
            }
            case 13: r(t + ".plusMillis(" + a + ") -> " + s, () -> instants[s] = t.plusMillis(a)); break;
            case 14: r(t + ".minusMillis(" + a + ") -> " + s, () -> instants[s] = t.minusMillis(a)); break;
            case 15: r(t + ".plusSeconds(" + a + ") -> " + s, () -> instants[s] = t.plusSeconds(a)); break;
            case 16: r(t + ".minusSeconds(" + a + ") -> " + s, () -> instants[s] = t.minusSeconds(a)); break;
            case 17: r(t + ".plusNanos(" + a + ") -> " + s, () -> instants[s] = t.plusNanos(a)); break;
            case 18: r(t + ".truncatedTo(" + u + ")", () -> t.truncatedTo(u)); break;
            case 19: {
                Clock c = Clock.fixed(t, newZone());
                r("Instant.now(" + c + ")", () -> Instant.now(c));
                break;
            }
            case 20: r("Instant.EPOCH/MIN/MAX", () -> Instant.EPOCH + " " + Instant.MIN + " " + Instant.MAX); break;
            case 21: r("Duration.between(" + t + ", " + o + ") -> duration " + s, () -> durations[s] = Duration.between(t, o)); break;
            case 22: r("ChronoUnit." + u + ".between(" + t + ", " + o + ")", () -> u.between(t, o)); break;
            case 23: r(t + ".toString()", () -> t.toString()); break;
            case 24: {
                Period p = periods[rng.nextInt(4)];
                r(t + ".plus(" + p + ")", () -> t.plus(p));
                break;
            }
            default: r(t + ".format(fmt)", () -> fmtCheck(t)); break;
        }
    }

    static void opDuration() {
        Duration d = durations[rng.nextInt(4)];
        Duration e = durations[rng.nextInt(4)];
        long a = amount();
        ChronoUnit u = unit();
        int s = slot();
        switch (rng.nextInt(34)) {
            case 0: r("Duration.ofDays(" + a + ") -> " + s, () -> durations[s] = Duration.ofDays(a)); break;
            case 1: r("Duration.ofHours(" + a + ") -> " + s, () -> durations[s] = Duration.ofHours(a)); break;
            case 2: r("Duration.ofMinutes(" + a + ") -> " + s, () -> durations[s] = Duration.ofMinutes(a)); break;
            case 3: r("Duration.ofSeconds(" + a + ") -> " + s, () -> durations[s] = Duration.ofSeconds(a)); break;
            case 4: {
                long n = amount();
                r("Duration.ofSeconds(" + a + ", " + n + ") -> " + s, () -> durations[s] = Duration.ofSeconds(a, n));
                break;
            }
            case 5: r("Duration.ofMillis(" + a + ") -> " + s, () -> durations[s] = Duration.ofMillis(a)); break;
            case 6: r("Duration.ofNanos(" + a + ") -> " + s, () -> durations[s] = Duration.ofNanos(a)); break;
            case 7: r("Duration.of(" + a + ", " + u + ") -> " + s, () -> durations[s] = Duration.of(a, u)); break;
            case 8: {
                String x = mutate(d.toString());
                r("Duration.parse(\"" + x + "\") -> " + s, () -> durations[s] = Duration.parse(x));
                break;
            }
            case 9: {
                String[] texts = {"PT1H", "P2D", "PT-0.5S", "-PT1M30S", "P1DT2H3M4.5S", "PT", "P1Y", "PT1.1234567891S", "pt10m", "PT+3S", "P-1DT-2H", "PT0.S", "PT9223372036854775807S", "PT9223372036854775808S", "P106751991167301D", "PT1,5S"};
                String x = texts[rng.nextInt(texts.length)];
                r("Duration.parse(\"" + x + "\")", () -> Duration.parse(x));
                break;
            }
            case 10: r(d + ".abs()", () -> d.abs()); break;
            case 11: r(d + ".negated() -> " + s, () -> durations[s] = d.negated()); break;
            case 12: r(d + ".compareTo(" + e + ")", () -> Integer.signum(d.compareTo(e)) + " " + d.equals(e)); break;
            case 13: {
                long k = rng.chance(80) ? rng.between(-10, 10) : a;
                r(d + ".dividedBy(" + k + ")", () -> d.dividedBy(k));
                break;
            }
            case 14: {
                long k = rng.chance(80) ? rng.between(-10, 10) : a;
                r(d + ".multipliedBy(" + k + ") -> " + s, () -> durations[s] = d.multipliedBy(k));
                break;
            }
            case 15: r(d + " fields", () -> d.getSeconds() + " " + d.getNano() + " " + d.isNegative() + " " + d.isZero() + " " + d.hashCode()); break;
            case 16: r(d + ".plus(" + e + ") -> " + s, () -> durations[s] = d.plus(e)); break;
            case 17: r(d + ".minus(" + e + ") -> " + s, () -> durations[s] = d.minus(e)); break;
            case 18: r(d + ".plusDays(" + a + ")", () -> d.plusDays(a)); break;
            case 19: r(d + ".minusDays(" + a + ")", () -> d.minusDays(a)); break;
            case 20: r(d + ".plusHours(" + a + ")", () -> d.plusHours(a)); break;
            case 21: r(d + ".minusHours(" + a + ")", () -> d.minusHours(a)); break;
            case 22: r(d + ".plusMinutes(" + a + ")", () -> d.plusMinutes(a)); break;
            case 23: r(d + ".minusMinutes(" + a + ")", () -> d.minusMinutes(a)); break;
            case 24: r(d + ".plusSeconds(" + a + ")", () -> d.plusSeconds(a)); break;
            case 25: r(d + ".minusSeconds(" + a + ")", () -> d.minusSeconds(a)); break;
            case 26: r(d + ".plusMillis(" + a + ")", () -> d.plusMillis(a)); break;
            case 27: r(d + ".minusMillis(" + a + ")", () -> d.minusMillis(a)); break;
            case 28: r(d + ".plusNanos(" + a + ")", () -> d.plusNanos(a)); break;
            case 29: r(d + " to", () -> d.toDays() + " " + d.toHours() + " " + d.toMinutes() + " " + d.toSeconds()); break;
            case 30: r(d + ".toMillis()", () -> d.toMillis()); break;
            case 31: r(d + ".toNanos()", () -> d.toNanos()); break;
            case 32: r(d + " parts", () -> d.toHoursPart() + " " + d.toMinutesPart() + " " + d.toSecondsPart() + " " + d.toMillisPart()); break;
            default: r(d + ".toString() / ZERO", () -> d.toString() + " " + Duration.ZERO); break;
        }
    }

    static void opPeriod() {
        Period p = periods[rng.nextInt(4)];
        Period q = periods[rng.nextInt(4)];
        long a = rng.chance(80) ? rng.between(-500, 500) : amount();
        int i = smallInt();
        int s = slot();
        switch (rng.nextInt(24)) {
            case 0: {
                int y = smallInt(), m = smallInt(), d = smallInt();
                r("Period.of(" + y + ", " + m + ", " + d + ") -> " + s, () -> periods[s] = Period.of(y, m, d));
                break;
            }
            case 1: r("Period.ofDays(" + i + ")", () -> Period.ofDays(i)); break;
            case 2: r("Period.ofMonths(" + i + ")", () -> Period.ofMonths(i)); break;
            case 3: r("Period.ofWeeks(" + i + ")", () -> Period.ofWeeks(i)); break;
            case 4: r("Period.ofYears(" + i + ")", () -> Period.ofYears(i)); break;
            case 5: {
                String x = mutate(p.toString());
                r("Period.parse(\"" + x + "\") -> " + s, () -> periods[s] = Period.parse(x));
                break;
            }
            case 6: {
                String[] texts = {"P1Y2M3D", "P-1Y", "-P1Y2M", "P2W", "P1W1D", "p3d", "P", "PT1H", "P+1D", "P2147483648D", "P1Y-2M+3D", "P0D"};
                String x = texts[rng.nextInt(texts.length)];
                r("Period.parse(\"" + x + "\")", () -> Period.parse(x));
                break;
            }
            case 7: r(p + ".equals(" + q + ")", () -> p.equals(q) + " " + p.hashCode()); break;
            case 8: r(p + " fields", () -> p.getYears() + " " + p.getMonths() + " " + p.getDays() + " " + p.isNegative() + " " + p.isZero() + " " + p.toTotalMonths()); break;
            case 9: r(p + ".multipliedBy(" + i + ") -> " + s, () -> periods[s] = p.multipliedBy(i)); break;
            case 10: r(p + ".normalized() -> " + s, () -> periods[s] = p.normalized()); break;
            case 11: r(p + ".plusDays(" + a + ")", () -> p.plusDays(a)); break;
            case 12: r(p + ".minusDays(" + a + ")", () -> p.minusDays(a)); break;
            case 13: r(p + ".plusMonths(" + a + ")", () -> p.plusMonths(a)); break;
            case 14: r(p + ".minusMonths(" + a + ")", () -> p.minusMonths(a)); break;
            case 15: r(p + ".plusYears(" + a + ")", () -> p.plusYears(a)); break;
            case 16: r(p + ".minusYears(" + a + ")", () -> p.minusYears(a)); break;
            case 17: r(p + ".withDays(" + i + ")", () -> p.withDays(i)); break;
            case 18: r(p + ".withMonths(" + i + ")", () -> p.withMonths(i)); break;
            case 19: r(p + ".withYears(" + i + ")", () -> p.withYears(i)); break;
            case 20: r(p + ".toString() / ZERO", () -> p.toString() + " " + Period.ZERO); break;
            case 21: {
                ZonedDateTime z = zdts[rng.nextInt(4)];
                r(z + ".plus(" + p + ")", () -> z.plus(p));
                break;
            }
            case 22: {
                ZonedDateTime z = zdts[rng.nextInt(4)];
                r(z + ".minus(" + p + ")", () -> z.minus(p));
                break;
            }
            default: {
                Instant t = instants[rng.nextInt(4)];
                r(t + ".minus(" + p + ")", () -> t.minus(p));
            }
        }
    }

    static void opOffset() {
        OffsetDateTime d = odts[rng.nextInt(4)];
        OffsetDateTime e = odts[rng.nextInt(4)];
        long a = amount();
        ChronoUnit u = unit();
        int s = slot();
        ZoneOffset off = newOffset();
        switch (rng.nextInt(36)) {
            case 0: {
                int y = year(), mo = rng.between(1, 12), dd = rng.chance(90) ? rng.between(1, 28) : smallInt(), h = rng.between(0, 23), mi = rng.between(0, 59), sec = rng.between(0, 59), n = rng.between(0, 999_999_999);
                r("OffsetDateTime.of(" + y + ", " + mo + ", " + dd + ", " + h + ", " + mi + ", " + sec + ", " + n + ", " + off + ") -> " + s, () -> odts[s] = OffsetDateTime.of(y, mo, dd, h, mi, sec, n, off));
                break;
            }
            case 1: {
                LocalDateTime l = ldts[rng.nextInt(4)];
                r("OffsetDateTime.of(" + l + ", " + off + ") -> " + s, () -> odts[s] = OffsetDateTime.of(l, off));
                break;
            }
            case 2: {
                Instant in = instants[rng.nextInt(4)];
                ZoneId z = newZone();
                r("OffsetDateTime.ofInstant(" + in + ", " + z + ") -> " + s, () -> odts[s] = OffsetDateTime.ofInstant(in, z));
                break;
            }
            case 3: {
                String x = mutate(d.toString());
                r("OffsetDateTime.parse(\"" + x + "\") -> " + s, () -> odts[s] = OffsetDateTime.parse(x));
                break;
            }
            case 4: r(d + ".compareTo(" + e + ")", () -> Integer.signum(d.compareTo(e)) + " " + d.equals(e) + " " + d.isAfter(e) + " " + d.isBefore(e) + " " + d.isEqual(e)); break;
            case 5: r(d + " fields", () -> d.getYear() + " " + d.getMonthValue() + " " + d.getMonth() + " " + d.getDayOfMonth() + " " + d.getDayOfWeek() + " " + d.getHour() + " " + d.getMinute() + " " + d.getSecond() + " " + d.getNano() + " " + d.getOffset() + " " + d.hashCode()); break;
            case 6: r(d + " to", () -> d.toEpochSecond() + " " + d.toInstant() + " " + d.toLocalDate() + " " + d.toLocalTime() + " " + d.toLocalDateTime()); break;
            case 7: r(d + ".minus(" + a + ", " + u + ") -> " + s, () -> odts[s] = d.minus(a, u)); break;
            case 8: r(d + ".plus(" + a + ", " + u + ") -> " + s, () -> odts[s] = d.plus(a, u)); break;
            case 9: r(d + ".plusDays(" + a + ")", () -> d.plusDays(a)); break;
            case 10: r(d + ".minusDays(" + a + ")", () -> d.minusDays(a)); break;
            case 11: r(d + ".plusHours(" + a + ")", () -> d.plusHours(a)); break;
            case 12: r(d + ".minusHours(" + a + ")", () -> d.minusHours(a)); break;
            case 13: r(d + ".plusMinutes(" + a + ")", () -> d.plusMinutes(a)); break;
            case 14: r(d + ".minusMinutes(" + a + ")", () -> d.minusMinutes(a)); break;
            case 15: r(d + ".plusSeconds(" + a + ")", () -> d.plusSeconds(a)); break;
            case 16: r(d + ".minusSeconds(" + a + ")", () -> d.minusSeconds(a)); break;
            case 17: r(d + ".plusWeeks(" + a + ")", () -> d.plusWeeks(a)); break;
            case 18: r(d + ".plusMonths(" + a + ")", () -> d.plusMonths(a)); break;
            case 19: r(d + ".plusYears(" + a + ")", () -> d.plusYears(a)); break;
            case 20: r(d + ".truncatedTo(" + u + ")", () -> d.truncatedTo(u)); break;
            case 21: r(d + ".withOffsetSameInstant(" + off + ") -> " + s, () -> odts[s] = d.withOffsetSameInstant(off)); break;
            case 22: r(d + ".withOffsetSameLocal(" + off + ") -> " + s, () -> odts[s] = d.withOffsetSameLocal(off)); break;
            case 23: r(d + ".format(fmt)", () -> fmtCheck(d)); break;
            case 24: r(d + ".toString()", () -> d.toString()); break;
            case 25: r("ChronoUnit." + u + ".between(" + d + ", " + e + ")", () -> u.between(d, e)); break;
            case 26: {
                ZoneOffset o2 = newOffset();
                r(off + " vs " + o2, () -> off.equals(o2) + " " + off.hashCode() + " " + off.getId() + " " + off.getTotalSeconds() + " " + off + " " + ZoneOffset.UTC);
                break;
            }
            case 27: {
                String[] ids = {"Z", "+5", "+05", "-05:30", "+0530", "+05:30:15", "+18:00", "+19", "05:00", "+5:30", "-00:00", "+01:02:03"};
                String x = ids[rng.nextInt(ids.length)];
                r("ZoneOffset.of(\"" + x + "\")", () -> ZoneOffset.of(x));
                break;
            }
            case 28: {
                int h = rng.between(-20, 20);
                r("ZoneOffset.ofHours(" + h + ")", () -> ZoneOffset.ofHours(h));
                break;
            }
            case 29: {
                int h = rng.between(-19, 19), m = rng.between(-61, 61);
                r("ZoneOffset.ofHoursMinutes(" + h + ", " + m + ")", () -> ZoneOffset.ofHoursMinutes(h, m));
                break;
            }
            case 30: {
                int sec = rng.chance(80) ? rng.between(-70000, 70000) : smallInt();
                r("ZoneOffset.ofTotalSeconds(" + sec + ")", () -> ZoneOffset.ofTotalSeconds(sec));
                break;
            }
            case 31: r(d + ".minusDays(" + a + ") -> " + s, () -> odts[s] = d.minusDays(a)); break;
            case 32: r(d + ".minusHours(" + a + ") -> " + s, () -> odts[s] = d.minusHours(a)); break;
            case 33: r(d + ".plusMinutes(" + a + ") -> " + s, () -> odts[s] = d.plusMinutes(a)); break;
            case 34: r(d + ".plusSeconds(" + a + ") -> " + s, () -> odts[s] = d.plusSeconds(a)); break;
            default: r(d + ".plusDays(" + a + ") -> " + s, () -> odts[s] = d.plusDays(a)); break;
        }
    }

    static void opZoned() {
        ZonedDateTime d = zdts[rng.nextInt(4)];
        ZonedDateTime e = zdts[rng.nextInt(4)];
        long a = rng.chance(70) ? rng.between(-2000, 2000) : amount();
        int i = smallInt();
        ChronoUnit u = unit();
        int s = slot();
        ZoneId z = newZone();
        switch (rng.nextInt(48)) {
            case 0: {
                int y = rng.between(1900, 2100), mo = rng.between(1, 12), dd = rng.chance(90) ? rng.between(1, 28) : smallInt(), h = rng.between(0, 23), mi = rng.between(0, 59), sec = rng.between(0, 59), n = rng.between(0, 999_999_999);
                r("ZonedDateTime.of(" + y + ", " + mo + ", " + dd + ", " + h + ", " + mi + ", " + sec + ", " + n + ", " + z + ") -> " + s, () -> zdts[s] = ZonedDateTime.of(y, mo, dd, h, mi, sec, n, z));
                break;
            }
            case 1: {
                LocalDate ld = dates[rng.nextInt(4)];
                LocalTime lt = times[rng.nextInt(4)];
                r("ZonedDateTime.of(" + ld + ", " + lt + ", " + z + ") -> " + s, () -> zdts[s] = ZonedDateTime.of(ld, lt, z));
                break;
            }
            case 2: {
                LocalDateTime l = ldts[rng.nextInt(4)];
                r("ZonedDateTime.of(" + l + ", " + z + ") -> " + s, () -> zdts[s] = ZonedDateTime.of(l, z));
                break;
            }
            case 3: {
                Instant in = instants[rng.nextInt(4)];
                r("ZonedDateTime.ofInstant(" + in + ", " + z + ") -> " + s, () -> zdts[s] = ZonedDateTime.ofInstant(in, z));
                break;
            }
            case 4: {
                String x = mutate(d.toString());
                r("ZonedDateTime.parse(\"" + x + "\") -> " + s, () -> zdts[s] = ZonedDateTime.parse(x));
                break;
            }
            case 5: r(d + ".compareTo(" + e + ")", () -> Integer.signum(d.compareTo(e)) + " " + d.equals(e) + " " + d.isAfter(e) + " " + d.isBefore(e) + " " + d.isEqual(e)); break;
            case 6: r(d + " fields", () -> d.getYear() + " " + d.getMonthValue() + " " + d.getMonth() + " " + d.getDayOfMonth() + " " + d.getDayOfYear() + " " + d.getDayOfWeek() + " " + d.getHour() + " " + d.getMinute() + " " + d.getSecond() + " " + d.getNano() + " " + d.getOffset() + " " + d.getZone() + " " + d.hashCode()); break;
            case 7: r(d + " to", () -> d.toEpochSecond() + " " + d.toInstant() + " " + d.toLocalDate() + " " + d.toLocalTime() + " " + d.toLocalDateTime() + " " + d.toOffsetDateTime()); break;
            case 8: r(d + ".minus(" + a + ", " + u + ") -> " + s, () -> zdts[s] = d.minus(a, u)); break;
            case 9: r(d + ".plus(" + a + ", " + u + ") -> " + s, () -> zdts[s] = d.plus(a, u)); break;
            case 10: {
                Duration du = durations[rng.nextInt(4)];
                r(d + ".plus(" + du + ")", () -> d.plus(du));
                break;
            }
            case 11: {
                Duration du = durations[rng.nextInt(4)];
                r(d + ".minus(" + du + ")", () -> d.minus(du));
                break;
            }
            case 12: r(d + ".plusDays(" + a + ") -> " + s, () -> zdts[s] = d.plusDays(a)); break;
            case 13: r(d + ".minusDays(" + a + ")", () -> d.minusDays(a)); break;
            case 14: r(d + ".plusHours(" + a + ") -> " + s, () -> zdts[s] = d.plusHours(a)); break;
            case 15: r(d + ".minusHours(" + a + ")", () -> d.minusHours(a)); break;
            case 16: r(d + ".plusMinutes(" + a + ")", () -> d.plusMinutes(a)); break;
            case 17: r(d + ".minusMinutes(" + a + ")", () -> d.minusMinutes(a)); break;
            case 18: r(d + ".plusSeconds(" + a + ")", () -> d.plusSeconds(a)); break;
            case 19: r(d + ".minusSeconds(" + a + ")", () -> d.minusSeconds(a)); break;
            case 20: r(d + ".plusNanos(" + a + ")", () -> d.plusNanos(a)); break;
            case 21: r(d + ".minusNanos(" + a + ")", () -> d.minusNanos(a)); break;
            case 22: r(d + ".plusWeeks(" + a + ")", () -> d.plusWeeks(a)); break;
            case 23: r(d + ".minusWeeks(" + a + ")", () -> d.minusWeeks(a)); break;
            case 24: r(d + ".plusMonths(" + a + ") -> " + s, () -> zdts[s] = d.plusMonths(a)); break;
            case 25: r(d + ".minusMonths(" + a + ")", () -> d.minusMonths(a)); break;
            case 26: r(d + ".plusYears(" + a + ")", () -> d.plusYears(a)); break;
            case 27: r(d + ".minusYears(" + a + ")", () -> d.minusYears(a)); break;
            case 28: r(d + ".truncatedTo(" + u + ")", () -> d.truncatedTo(u)); break;
            case 29: r(d + ".withDayOfMonth(" + i + ")", () -> d.withDayOfMonth(i)); break;
            case 30: r(d + ".withHour(" + i + ")", () -> d.withHour(i)); break;
            case 31: r(d + ".withMinute(" + i + ")", () -> d.withMinute(i)); break;
            case 32: r(d + ".withMonth(" + i + ")", () -> d.withMonth(i)); break;
            case 33: r(d + ".withNano(" + i + ")", () -> d.withNano(i)); break;
            case 34: r(d + ".withSecond(" + i + ")", () -> d.withSecond(i)); break;
            case 35: {
                int y = rng.chance(80) ? rng.between(1900, 2100) : i;
                r(d + ".withYear(" + y + ")", () -> d.withYear(y));
                break;
            }
            case 36: r(d + ".withZoneSameInstant(" + z + ") -> " + s, () -> zdts[s] = d.withZoneSameInstant(z)); break;
            case 37: r(d + ".withZoneSameLocal(" + z + ") -> " + s, () -> zdts[s] = d.withZoneSameLocal(z)); break;
            case 38: {
                Clock c = Clock.fixed(instants[rng.nextInt(4)], z);
                r("ZonedDateTime.now(" + c + ")", () -> ZonedDateTime.now(c));
                break;
            }
            case 39: r("ZonedDateTime.now(" + z + ") zone and year", () -> ZonedDateTime.now(z).getZone() + " " + (ZonedDateTime.now(z).getYear() >= 2026)); break;
            case 40: r(d + ".format(fmt)", () -> fmtCheck(d)); break;
            case 41: r(d + ".toString()", () -> d.toString()); break;
            case 42: r("ChronoUnit." + u + ".between(" + d + ", " + e + ")", () -> u.between(d, e)); break;
            case 43: {
                String id = rng.chance(70) ? ZONE_IDS[rng.nextInt(ZONE_IDS.length)] : BAD_ZONE_IDS[rng.nextInt(BAD_ZONE_IDS.length)];
                r("ZoneId.of(\"" + id + "\")", () -> {
                    ZoneId zi = ZoneId.of(id);
                    return zi + " " + zi.getId() + " " + zi.hashCode() + " " + zi.equals(z) + " " + zi.getRules().isFixedOffset();
                });
                break;
            }
            case 44: {
                Instant in = instants[rng.nextInt(4)];
                r(z + ".getRules().getOffset(" + in + ")", () -> z.getRules().getOffset(in));
                break;
            }
            case 45: {
                Instant in = instants[rng.nextInt(4)];
                r("Clock.fixed(" + in + ", " + z + ")", () -> {
                    Clock c = Clock.fixed(in, z);
                    Clock w = c.withZone(newZone());
                    return c.getZone() + " " + c.instant() + " " + c.millis() + " " + w.getZone() + " " + w.instant();
                });
                break;
            }
            case 46: r("Clock.system(" + z + ") zone", () -> Clock.system(z).getZone() + " " + Clock.systemUTC().getZone() + " " + (Clock.systemUTC().millis() > 0)); break;
            default: r(d + ".minus(" + periods[rng.nextInt(4)] + ")", () -> d.minus(periods[rng.nextInt(4)])); break;
        }
    }

    static void opEnums() {
        long a = rng.chance(80) ? rng.between(-30, 30) : amount();
        int i = rng.between(-1, 14);
        switch (rng.nextInt(16)) {
            case 14: {
                ZoneOffset off = newOffset();
                ZoneId z = newZone();
                r("toString of " + off + ", " + z + ", clocks", () -> off.toString() + " " + z.toString() + " " + Clock.systemUTC().toString()
                    + " " + Clock.fixed(instants[rng.nextInt(4)], z).toString() + " " + ZoneId.systemDefault().toString()
                    + " " + Clock.systemDefaultZone().toString() + " " + Clock.systemDefaultZone().getZone());
                break;
            }
            case 15: r("now() in the default zone", () -> LocalDate.now().isAfter(LocalDate.of(2026, 1, 1)) + " " + LocalDateTime.now().isAfter(LocalDateTime.of(2026, 1, 1, 0, 0))
                + " " + OffsetDateTime.now().getOffset() + " " + ZonedDateTime.now().getZone() + " " + Instant.now().isAfter(Instant.parse("2026-01-01T00:00:00Z"))
                + " " + ZoneId.systemDefault()); break;
            case 0: {
                DayOfWeek d = DayOfWeek.values()[rng.nextInt(7)];
                r(d + ".plus(" + a + ")/minus", () -> d.plus(a) + " " + d.minus(a) + " " + d.getValue());
                break;
            }
            case 1: r("DayOfWeek.of(" + i + ")", () -> DayOfWeek.of(i)); break;
            case 2: {
                String[] names = {"MONDAY", "TUESDAY", "WEDNESDAY", "THURSDAY", "FRIDAY", "SATURDAY", "SUNDAY", "monday", "Funday"};
                String n = names[rng.nextInt(names.length)];
                r("DayOfWeek.valueOf(" + n + ")", () -> DayOfWeek.valueOf(n));
                break;
            }
            case 3: {
                Object t = temporal();
                r("DayOfWeek.from(" + t + ")", () -> DayOfWeek.from((java.time.temporal.TemporalAccessor) t));
                break;
            }
            case 4: {
                Month m = Month.values()[rng.nextInt(12)];
                boolean leap = rng.chance(50);
                r(m + " ops", () -> m.plus(a) + " " + m.minus(a) + " " + m.getValue() + " " + m.length(leap) + " " + m.maxLength() + " " + m.firstMonthOfQuarter());
                break;
            }
            case 5: r("Month.of(" + i + ")", () -> Month.of(i)); break;
            case 6: {
                String[] names = {"JANUARY", "FEBRUARY", "MARCH", "APRIL", "MAY", "JUNE", "JULY", "AUGUST", "SEPTEMBER", "OCTOBER", "NOVEMBER", "DECEMBER", "Jan"};
                String n = names[rng.nextInt(names.length)];
                r("Month.valueOf(" + n + ")", () -> Month.valueOf(n));
                break;
            }
            case 7: r("constants", () -> DayOfWeek.MONDAY + " " + DayOfWeek.TUESDAY + " " + DayOfWeek.WEDNESDAY + " " + DayOfWeek.THURSDAY + " " + DayOfWeek.FRIDAY + " " + DayOfWeek.SATURDAY + " " + DayOfWeek.SUNDAY
                + " " + Month.JANUARY + " " + Month.FEBRUARY + " " + Month.MARCH + " " + Month.APRIL + " " + Month.MAY + " " + Month.JUNE + " " + Month.JULY + " " + Month.AUGUST + " " + Month.SEPTEMBER + " " + Month.OCTOBER + " " + Month.NOVEMBER + " " + Month.DECEMBER); break;
            case 8: {
                String n = ChronoUnit.values()[rng.nextInt(ChronoUnit.values().length)].name();
                String x = rng.chance(90) ? n : n.toLowerCase();
                r("ChronoUnit.valueOf(" + x + ")", () -> {
                    ChronoUnit u = ChronoUnit.valueOf(x);
                    return u + " " + u.toString();
                });
                break;
            }
            case 9: {
                String n = ChronoField.values()[rng.nextInt(ChronoField.values().length)].name();
                String x = rng.chance(90) ? n : n.toLowerCase();
                r("ChronoField.valueOf(" + x + ")", () -> {
                    ChronoField f = ChronoField.valueOf(x);
                    return f + " " + f.toString();
                });
                break;
            }
            case 10: r("ChronoUnit constants", () -> ChronoUnit.NANOS + " " + ChronoUnit.MICROS + " " + ChronoUnit.MILLIS + " " + ChronoUnit.SECONDS + " " + ChronoUnit.MINUTES + " " + ChronoUnit.HOURS + " " + ChronoUnit.HALF_DAYS + " " + ChronoUnit.DAYS + " " + ChronoUnit.WEEKS + " " + ChronoUnit.MONTHS + " " + ChronoUnit.YEARS + " " + ChronoUnit.DECADES); break;
            case 11: r("ChronoField constants", () -> ChronoField.ALIGNED_DAY_OF_WEEK_IN_MONTH + " " + ChronoField.ALIGNED_DAY_OF_WEEK_IN_YEAR + " " + ChronoField.ALIGNED_WEEK_OF_MONTH + " " + ChronoField.ALIGNED_WEEK_OF_YEAR + " " + ChronoField.INSTANT_SECONDS + " " + ChronoField.EPOCH_DAY + " " + ChronoField.ERA + " " + ChronoField.PROLEPTIC_MONTH); break;
            case 12: {
                String msg = "m" + rng.nextInt(9);
                r("exceptions(" + msg + ")", () -> new DateTimeException(msg) + " | " + new DateTimeException(msg, new IllegalStateException("c")).getCause()
                    + " | " + new UnsupportedTemporalTypeException(msg) + " | " + new UnsupportedTemporalTypeException(msg, new IllegalStateException("c")).getCause()
                    + " | " + new ZoneRulesException(msg) + " | " + new ZoneRulesException(msg, new IllegalStateException("c")).getCause());
                break;
            }
            default: {
                String p = pattern();
                r("DateTimeFormatter.ofPattern(\"" + p + "\")", () -> DateTimeFormatter.ofPattern(p).toString());
            }
        }
    }

    public static void main(String[] args) {
        long seed = Long.parseLong(args[0]);
        int ops = Integer.parseInt(args[1]);
        rng = new Rng(seed);
        for (int i = 0; i < 4; i++) {
            dates[i] = newDate();
            times[i] = newTime();
            ldts[i] = newLdt();
            instants[i] = newInstant();
            durations[i] = newDuration();
            periods[i] = newPeriod();
            odts[i] = OffsetDateTime.of(LocalDateTime.of(LocalDate.of(rng.between(1900, 2100), rng.between(1, 12), rng.between(1, 28)), newTime()), newOffset());
            zdts[i] = ZonedDateTime.of(LocalDateTime.of(LocalDate.of(rng.between(1950, 2050), rng.between(1, 12), rng.between(1, 28)), newTime()), newZone());
        }
        for (int n = 0; n < ops; n++) {
            int k = rng.nextInt(100);
            if (k < 20) {
                opDate();
            } else if (k < 30) {
                opTime();
            } else if (k < 45) {
                opLdt();
            } else if (k < 55) {
                opInstant();
            } else if (k < 65) {
                opDuration();
            } else if (k < 72) {
                opPeriod();
            } else if (k < 82) {
                opOffset();
            } else if (k < 95) {
                opZoned();
            } else {
                opEnums();
            }
        }
        Out.flush();
    }
}
