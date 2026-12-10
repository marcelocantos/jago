// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

import java.io.PrintWriter;
import java.time.Instant;
import java.time.LocalDateTime;
import java.time.ZoneId;
import java.time.ZoneOffset;
import java.time.zone.ZoneOffsetTransition;
import java.time.zone.ZoneRules;
import java.time.zone.ZoneRulesProvider;
import java.util.ArrayList;
import java.util.List;
import java.util.TreeSet;

/**
 * Writes the offset function of time zones as the JDK's own tz database
 * has it, for the Go test TestZoneRulesAgainstJDK and for the tool
 * gen/zones/verify, which decides which zones the runtime accepts.
 *
 * For each zone, one block:
 *
 *   Z <id> <offset before the first transition, seconds>
 *   T <epoch second> <offset from then on>      every transition up to
 *                                               2100-01-01, in order
 *   W <epoch second> <offset>                   the offset at the start of
 *                                               each window below, then the
 *                                               transitions inside it
 *
 * The windows are years far past the last rule change, where the JDK
 * computes the offset from the zone's recurring rules: 2100-2104,
 * 2200-2203, 2500-2503, 2999-3002, 9996-9999, 99998-100001 and
 * 999999-1000002.
 *
 *   java rt/java/gen/zones/Gen.java sample rt/java/testdata/zones/sample.txt
 *   java rt/java/gen/zones/Gen.java all /path/to/all-zones.txt
 *
 * "sample" is the committed data (the zones in SAMPLE, chosen to cover
 * every kind of rule: negative daylight saving, half-hour and
 * quarter-hour offsets, a day skipped and a day repeated, changes in
 * 2007, 2011, 2015 and 2016, double summer time, rules that end).
 * The first line of the file says which JDK and which tz database
 * version wrote it.
 */
public class Gen {
    static final String[] SAMPLE = {
        "UTC", "GMT", "Etc/GMT+5", "Etc/GMT-14", "Etc/UTC",
        "Europe/Paris", "Europe/London", "Europe/Dublin", "Europe/Lisbon", "Europe/Moscow", "Europe/Istanbul",
        "Europe/Athens", "Europe/Berlin", "Europe/Kyiv", "Europe/Volgograd", "Europe/Amsterdam", "Europe/Madrid",
        "America/New_York", "America/Chicago", "America/Denver", "America/Los_Angeles", "America/Anchorage",
        "America/Phoenix", "America/Sao_Paulo", "America/Argentina/Buenos_Aires", "America/Santiago",
        "America/Mexico_City", "America/St_Johns", "America/Havana", "America/Caracas", "America/Toronto",
        "Pacific/Honolulu", "Pacific/Auckland", "Pacific/Chatham", "Pacific/Apia", "Pacific/Kiritimati",
        "Pacific/Tongatapu", "Pacific/Fiji",
        "Asia/Tokyo", "Asia/Seoul", "Asia/Shanghai", "Asia/Kolkata", "Asia/Kathmandu", "Asia/Tehran",
        "Asia/Dubai", "Asia/Karachi", "Asia/Singapore", "Asia/Jakarta", "Asia/Manila", "Asia/Jerusalem",
        "Asia/Baghdad", "Asia/Pyongyang", "Asia/Hong_Kong", "Asia/Colombo",
        "Australia/Sydney", "Australia/Adelaide", "Australia/Lord_Howe", "Australia/Perth", "Australia/Eucla",
        "Africa/Cairo", "Africa/Casablanca", "Africa/Johannesburg", "Africa/Lagos", "Africa/Nairobi",
        "Antarctica/Troll", "Atlantic/Azores",
    };
    static final int[][] WINDOWS = {{2100, 2104}, {2200, 2203}, {2500, 2503}, {2999, 3002}, {9996, 9999}, {99998, 100001}, {999999, 1000002}};

    static void zone(PrintWriter out, String id) {
        ZoneRules rules = ZoneId.of(id).getRules();
        out.println("Z " + id + " " + rules.getOffset(Instant.MIN).getTotalSeconds());
        long limit = LocalDateTime.of(2100, 1, 1, 0, 0).toEpochSecond(ZoneOffset.UTC);
        ZoneOffsetTransition t = rules.nextTransition(Instant.MIN);
        while (t != null && t.toEpochSecond() < limit) {
            out.println("T " + t.toEpochSecond() + " " + t.getOffsetAfter().getTotalSeconds());
            t = rules.nextTransition(t.getInstant());
        }
        for (int[] w : WINDOWS) {
            long from = LocalDateTime.of(w[0], 1, 1, 0, 0).toEpochSecond(ZoneOffset.UTC);
            long to = LocalDateTime.of(w[1], 12, 31, 23, 59, 59).toEpochSecond(ZoneOffset.UTC);
            out.println("W " + from + " " + rules.getOffset(Instant.ofEpochSecond(from)).getTotalSeconds());
            ZoneOffsetTransition n = rules.nextTransition(Instant.ofEpochSecond(from));
            while (n != null && n.toEpochSecond() <= to) {
                out.println("W " + n.toEpochSecond() + " " + n.getOffsetAfter().getTotalSeconds());
                n = rules.nextTransition(n.getInstant());
            }
        }
    }

    public static void main(String[] args) throws Exception {
        List<String> ids = new ArrayList<>();
        if (args[0].equals("sample")) {
            ids.addAll(List.of(SAMPLE));
        } else {
            ids.addAll(new TreeSet<>(ZoneId.getAvailableZoneIds()));
        }
        try (PrintWriter out = new PrintWriter(args[1], "UTF-8")) {
            out.println("# JDK " + System.getProperty("java.version") + ", tz database " + ZoneRulesProvider.getVersions("Europe/Paris").keySet());
            for (String id : ids) {
                zone(out, id);
            }
        }
    }
}
