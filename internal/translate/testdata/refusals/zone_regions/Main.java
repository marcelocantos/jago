package cases.zone_regions;

import java.time.Instant;
import java.time.LocalDateTime;
import java.time.OffsetDateTime;
import java.time.ZoneId;

/**
 * Region time zones are accepted (their rules were compared with the JDK's);
 * the ones the JDK has and the runtime does not are refused where they are
 * written as constants.
 */
public class Main {
    static ZoneId paris() { return ZoneId.of("Europe/Paris"); }

    static ZoneId newYork() { return ZoneId.of("America/New_York"); }

    static ZoneId upperCase() { return ZoneId.of("EST5EDT"); }

    static ZoneId legacy() { return ZoneId.of("SystemV/EST5"); }

    // Fixed offsets and the UTC family are fine.
    static ZoneId[] fine() {
        return new ZoneId[]{ZoneId.of("Z"), ZoneId.of("UTC"), ZoneId.of("GMT"), ZoneId.of("UT"), ZoneId.of("+05:30"), ZoneId.of("-08:00"), ZoneId.of("UTC+2"), ZoneId.of("GMT-03:30"), ZoneId.of("UT+01:00"), ZoneId.systemDefault()};
    }

    // Not a constant: loud at run time.
    static ZoneId fromName(String id) { return ZoneId.of(id); }

    static LocalDateTime at(Instant i) { return LocalDateTime.ofInstant(i, ZoneId.of("+02:00")); }

    public static void main(String[] args) {
        System.out.println(fine().length + " " + at(Instant.ofEpochSecond(0)) + " " + OffsetDateTime.ofInstant(Instant.ofEpochSecond(86400), ZoneId.of("UTC")));
    }
}
